package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestMemoryWindow(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	m := &Memory{Limit: 2, Window: time.Minute, Now: func() time.Time { return now }}
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if ok, _, _ := m.Allow(ctx, "a"); !ok {
			t.Fatalf("hit %d denied", i)
		}
	}
	ok, retry, _ := m.Allow(ctx, "a")
	if ok || retry <= 0 || retry > time.Minute {
		t.Fatalf("ok=%v retry=%v", ok, retry)
	}
	if ok, _, _ := m.Allow(ctx, "b"); !ok {
		t.Fatal("other key denied")
	}
	now = now.Add(time.Minute)
	if ok, _, _ := m.Allow(ctx, "a"); !ok {
		t.Fatal("new window denied")
	}
}
