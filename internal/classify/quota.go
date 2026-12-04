package classify

import (
	"context"
	"fmt"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/ratelimit"
)

// Quota enforces daily caps on LLM calls (denial-of-wallet protection): one
// global and one per case source. Limiters must use a 24 h window, which is
// aligned to UTC days. Per-visitor limiting already happens at intake (the
// form rate limit) and one case causes at most one LLM call, so no per-visitor
// quota is needed here.
type Quota struct {
	Next      Classifier
	Global    ratelimit.Limiter // key "llm:global"
	PerSource ratelimit.Limiter // key "llm:source:<source>"
}

var _ Classifier = (*Quota)(nil)

// Classify counts the call against the caps BEFORE calling Next. A store
// failure returns a plain (transient) error and the call is not made.
func (q *Quota) Classify(ctx context.Context, in Input) (Result, error) {
	// Source first: a flooding source cannot burn the global budget once denied.
	for _, c := range []struct {
		name string
		l    ratelimit.Limiter
	}{{"source:" + string(in.Source), q.PerSource}, {"global", q.Global}} {
		if c.l == nil {
			continue
		}
		allowed, _, err := c.l.Allow(ctx, "llm:"+c.name)
		if err != nil {
			return Result{}, fmt.Errorf("llm quota check: %w", err)
		}
		if !allowed {
			return Result{}, fmt.Errorf("%w: daily %s limit reached", ErrQuotaExceeded, c.name)
		}
	}
	return q.Next.Classify(ctx, in)
}
