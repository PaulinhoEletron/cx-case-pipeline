package classify

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	accountRe = regexp.MustCompile(`ACC-\d{1,20}`)
	orderRe   = regexp.MustCompile(`ORD-\d{1,20}`)
)

type rule struct {
	category   Category
	urgency    Urgency
	confidence float64
	keywords   []string
}

// Rules are checked in order; the first match wins.
var fakeRules = []rule{
	{CategoryOutage, UrgencyHigh, 0.9, []string{"outage", "is down", "are down", "went down"}},
	{CategoryBilling, UrgencyMedium, 0.85, []string{"refund", "invoice", "charge", "billing"}},
	{CategoryOrder, UrgencyMedium, 0.85, []string{"order", "delivery", "shipping", "package"}},
	{CategoryAccount, UrgencyMedium, 0.8, []string{"password", "login", "account"}},
	{CategoryTechnical, UrgencyMedium, 0.8, []string{"error", "bug", "crash", "not working"}},
}

// Fake is a deterministic keyword-based Classifier for local runs and tests.
// Its output goes through ParseResult, like a real model's would.
type Fake struct{}

var _ Classifier = Fake{}

// Classify implements Classifier.
func (Fake) Classify(ctx context.Context, in Input) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	text := in.Subject + "\n" + in.Body
	lower := strings.ToLower(text)

	res := Result{Category: CategoryOther, Urgency: UrgencyLow, Confidence: 0.3}
	for _, r := range fakeRules {
		if containsAny(lower, r.keywords) {
			res.Category, res.Urgency, res.Confidence = r.category, r.urgency, r.confidence
			break
		}
	}
	res.AccountID = accountRe.FindString(text)
	res.OrderID = orderRe.FindString(text)

	raw, err := json.Marshal(res)
	if err != nil {
		return Result{}, fmt.Errorf("marshal fake output: %w", err)
	}
	return ParseResult(raw)
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
