//go:build integration

package dynamo

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimiterConcurrent(t *testing.T) {
	db := client(t)
	table := tempTable(t, db)
	l := NewLimiter(db, table, 5, time.Hour)
	ctx := context.Background()

	var allowed, denied atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, retry, err := l.Allow(ctx, "203.0.113.1")
			switch {
			case err != nil:
				t.Error(err)
			case ok:
				allowed.Add(1)
			default:
				denied.Add(1)
				if retry <= 0 || retry > time.Hour {
					t.Errorf("retry-after %v", retry)
				}
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != 5 || denied.Load() != 15 {
		t.Fatalf("allowed %d denied %d, want 5/15", allowed.Load(), denied.Load())
	}
	if ok, _, err := l.Allow(ctx, "203.0.113.2"); err != nil || !ok {
		t.Fatalf("other key: ok=%v err=%v", ok, err)
	}
}

func TestLimiterNewWindow(t *testing.T) {
	db := client(t)
	table := tempTable(t, db)
	l := NewLimiter(db, table, 1, time.Minute)
	now := time.Unix(1_800_000_000, 0)
	l.now = func() time.Time { return now }
	ctx := context.Background()
	if ok, _, _ := l.Allow(ctx, "k"); !ok {
		t.Fatal("first denied")
	}
	if ok, _, _ := l.Allow(ctx, "k"); ok {
		t.Fatal("second allowed")
	}
	now = now.Add(time.Minute)
	if ok, _, _ := l.Allow(ctx, "k"); !ok {
		t.Fatal("next window denied")
	}
}

// A 24 h window is the daily LLM quota used by the worker.
func TestDailyQuotaConcurrent(t *testing.T) {
	db := client(t)
	table := tempTable(t, db)
	l := NewLimiter(db, table, 3, 24*time.Hour)
	ctx := context.Background()
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _, err := l.Allow(ctx, "llm:global"); err != nil {
				t.Error(err)
			} else if ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != 3 {
		t.Fatalf("allowed %d, want 3", allowed.Load())
	}
}
