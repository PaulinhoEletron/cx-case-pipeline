package cases

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 6_000_000, time.UTC)

func fixedClock(t time.Time) Clock { return func() time.Time { return t } }

func valid() NewInput {
	return NewInput{Source: SourceForm, Subject: "Refund", Body: "Please refund order 1", CustomerEmail: "a@example.com", ExternalRef: "T-1"}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*NewInput)
		wantErr bool
	}{
		{name: "valid"},
		{name: "no optional fields", mutate: func(i *NewInput) { i.CustomerEmail, i.ExternalRef = "", "" }},
		{name: "bad source", mutate: func(i *NewInput) { i.Source = "fax" }, wantErr: true},
		{name: "empty source", mutate: func(i *NewInput) { i.Source = "" }, wantErr: true},
		{name: "empty subject", mutate: func(i *NewInput) { i.Subject = "  " }, wantErr: true},
		{name: "long subject", mutate: func(i *NewInput) { i.Subject = strings.Repeat("a", MaxSubjectLen+1) }, wantErr: true},
		{name: "max subject", mutate: func(i *NewInput) { i.Subject = strings.Repeat("a", MaxSubjectLen) }},
		{name: "empty body", mutate: func(i *NewInput) { i.Body = "" }, wantErr: true},
		{name: "long body", mutate: func(i *NewInput) { i.Body = strings.Repeat("é", MaxBodyRunes+1) }, wantErr: true},
		{name: "max body runes", mutate: func(i *NewInput) { i.Body = strings.Repeat("é", MaxBodyRunes) }},
		{name: "bad email", mutate: func(i *NewInput) { i.CustomerEmail = "nope" }, wantErr: true},
		{name: "email with display name", mutate: func(i *NewInput) { i.CustomerEmail = "A <a@example.com>" }, wantErr: true},
		{name: "long external ref", mutate: func(i *NewInput) { i.ExternalRef = strings.Repeat("x", MaxExternalRefLen+1) }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := valid()
			if tt.mutate != nil {
				tt.mutate(&in)
			}
			c, err := New(in, fixedClock(t0), rand.Reader)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if c.Status != StatusReceived || c.Version != 1 || !c.CreatedAt.Equal(t0.Truncate(time.Millisecond)) ||
				!c.UpdatedAt.Equal(c.CreatedAt) || !c.ExpiresAt.Equal(c.CreatedAt.Add(24*time.Hour)) {
				t.Fatalf("unexpected case %+v", c)
			}
		})
	}
}

func TestNewRandomFailure(t *testing.T) {
	if _, err := New(valid(), fixedClock(t0), bytes.NewReader([]byte{1, 2})); err == nil {
		t.Fatal("want error on short random source")
	}
}

func TestIDFormatAndSortability(t *testing.T) {
	seen := map[string]bool{}
	prev := ""
	for i := 0; i < 200; i++ {
		id, err := NewID(t0.Add(time.Duration(i)*time.Millisecond), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if !validID(id) {
			t.Fatalf("invalid id %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = true
		if id <= prev {
			t.Fatalf("id %q not greater than previous %q", id, prev)
		}
		prev = id
	}
}

func TestIDDeterministic(t *testing.T) {
	zeros := bytes.NewReader(make([]byte, 10))
	id, err := NewID(time.UnixMilli(0), zeros)
	if err != nil {
		t.Fatal(err)
	}
	if id != strings.Repeat("0", IDLen) {
		t.Fatalf("id = %q", id)
	}
	ones := bytes.NewReader(bytes.Repeat([]byte{0xff}, 10))
	id, _ = NewID(time.UnixMilli(0), ones)
	if id != "0000000000"+"ZZZZZZZZZZZZZZZZ" { // 48 zero bits -> 10 chars (incl. 2 pad bits), 80 ones -> 16 chars
		t.Fatalf("id = %q", id)
	}
}

func TestTransitions(t *testing.T) {
	all := []Status{StatusReceived, StatusClassified, StatusAutoReplied, StatusRouted, StatusHumanQueue, StatusResolved}
	allowed := map[[2]Status]bool{
		{StatusReceived, StatusClassified}:    true,
		{StatusReceived, StatusHumanQueue}:    true,
		{StatusClassified, StatusAutoReplied}: true,
		{StatusClassified, StatusRouted}:      true,
		{StatusClassified, StatusHumanQueue}:  true,
		{StatusAutoReplied, StatusResolved}:   true,
		{StatusRouted, StatusResolved}:        true,
		{StatusHumanQueue, StatusResolved}:    true,
	}
	for _, from := range all {
		for _, to := range all {
			if got := CanTransition(from, to); got != allowed[[2]Status{from, to}] {
				t.Errorf("CanTransition(%s,%s) = %v", from, to, got)
			}
		}
	}
	if CanTransition("bogus", StatusResolved) || Status("bogus").Valid() {
		t.Error("unknown status must be invalid")
	}
}

func TestHistoryEntryValidate(t *testing.T) {
	id1, _ := NewID(t0, rand.Reader)
	id2, _ := NewID(t0, rand.Reader)
	good := HistoryEntry{CaseID: id1, ID: id2, At: t0, Kind: KindReceived, Actor: ActorSystem, Data: map[string]string{"k": "v"}}
	bigData := map[string]string{"k": strings.Repeat("x", MaxDataBytes)}
	manyKeys := map[string]string{}
	for i := 0; i <= MaxDataKeys; i++ {
		manyKeys[strings.Repeat("k", i+1)] = "v"
	}
	tests := []struct {
		name    string
		mutate  func(*HistoryEntry)
		wantErr bool
	}{
		{name: "valid"},
		{name: "agent actor", mutate: func(e *HistoryEntry) { e.Actor = "agent:maria" }},
		{name: "bad actor", mutate: func(e *HistoryEntry) { e.Actor = "root" }, wantErr: true},
		{name: "empty agent", mutate: func(e *HistoryEntry) { e.Actor = "agent:" }, wantErr: true},
		{name: "bad kind", mutate: func(e *HistoryEntry) { e.Kind = "Bad Kind" }, wantErr: true},
		{name: "zero time", mutate: func(e *HistoryEntry) { e.At = time.Time{} }, wantErr: true},
		{name: "bad case id", mutate: func(e *HistoryEntry) { e.CaseID = "x" }, wantErr: true},
		{name: "big data", mutate: func(e *HistoryEntry) { e.Data = bigData }, wantErr: true},
		{name: "many keys", mutate: func(e *HistoryEntry) { e.Data = manyKeys }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := good
			if tt.mutate != nil {
				tt.mutate(&e)
			}
			if err := e.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSentinelsDistinct(t *testing.T) {
	errs := []error{ErrNotFound, ErrAlreadyExists, ErrConflict, ErrInvalidTransition}
	for i, a := range errs {
		for j, b := range errs {
			if (i == j) != errors.Is(a, b) {
				t.Fatalf("errors %d and %d", i, j)
			}
		}
	}
}

func TestDeterministicID(t *testing.T) {
	a := DeterministicID(SourceWebhook, "T-1")
	if !validID(a) {
		t.Fatalf("invalid id %q", a)
	}
	if a != DeterministicID(SourceWebhook, "T-1") {
		t.Fatal("not stable")
	}
	if a == DeterministicID(SourceWebhook, "T-2") || a == DeterministicID(SourceEvent, "T-1") {
		t.Fatal("collision across inputs")
	}
}

func TestDeterministicEntryID(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	a := DeterministicEntryID(at, "case1", "classified")
	if a != DeterministicEntryID(at, "case1", "classified") {
		t.Fatal("not deterministic")
	}
	if len(a) != IDLen || !validID(a) {
		t.Fatalf("bad id %q", a)
	}
	if a == DeterministicEntryID(at, "case1", "status_changed") || a == DeterministicEntryID(at, "case2", "classified") {
		t.Fatal("collision across kind or case")
	}
	if later := DeterministicEntryID(at.Add(time.Second), "case1", "classified"); later <= a {
		t.Fatal("not time sortable")
	}
}
