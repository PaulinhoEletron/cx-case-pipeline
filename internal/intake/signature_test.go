package intake

import (
	"strconv"
	"testing"
	"time"
)

func TestVerify(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	now := time.Unix(1_800_000_000, 0)
	body := []byte(`{"a":1}`)
	ts := func(d time.Duration) string { return strconv.FormatInt(now.Add(d).Unix(), 10) }
	good := ts(0)

	tests := []struct {
		name    string
		secret  []byte
		ts, sig string
		body    []byte
		wantErr bool
	}{
		{name: "valid", secret: secret, ts: good, sig: Sign(secret, good, body), body: body},
		{name: "valid 4m old", secret: secret, ts: ts(-4 * time.Minute), sig: Sign(secret, ts(-4*time.Minute), body), body: body},
		{name: "wrong secret", secret: []byte("another-secret-another-secret-00"), ts: good, sig: Sign(secret, good, body), body: body, wantErr: true},
		{name: "tampered body", secret: secret, ts: good, sig: Sign(secret, good, body), body: []byte(`{"a":2}`), wantErr: true},
		{name: "missing timestamp", secret: secret, ts: "", sig: Sign(secret, good, body), body: body, wantErr: true},
		{name: "missing signature", secret: secret, ts: good, sig: "", body: body, wantErr: true},
		{name: "no sha256 prefix", secret: secret, ts: good, sig: Sign(secret, good, body)[len("sha256="):], body: body, wantErr: true},
		{name: "non-hex signature", secret: secret, ts: good, sig: "sha256=zzzz", body: body, wantErr: true},
		{name: "non-numeric timestamp", secret: secret, ts: "yesterday", sig: Sign(secret, "yesterday", body), body: body, wantErr: true},
		{name: "stale timestamp", secret: secret, ts: ts(-6 * time.Minute), sig: Sign(secret, ts(-6*time.Minute), body), body: body, wantErr: true},
		{name: "future timestamp", secret: secret, ts: ts(6 * time.Minute), sig: Sign(secret, ts(6*time.Minute), body), body: body, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Verify(tt.secret, tt.ts, tt.sig, tt.body, now)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
