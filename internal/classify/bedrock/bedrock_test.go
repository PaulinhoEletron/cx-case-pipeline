package bedrock

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
	"github.com/aws/smithy-go"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/cases"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/classify"
)

type stubAPI struct {
	out *bedrockruntime.ConverseOutput
	err error
	got *bedrockruntime.ConverseInput
}

func (s *stubAPI) Converse(_ context.Context, in *bedrockruntime.ConverseInput, _ ...func(*bedrockruntime.Options)) (*bedrockruntime.ConverseOutput, error) {
	s.got = in
	return s.out, s.err
}

func reply(text string) *bedrockruntime.ConverseOutput {
	return &bedrockruntime.ConverseOutput{Output: &types.ConverseOutputMemberMessage{Value: types.Message{
		Role: types.ConversationRoleAssistant, Content: []types.ContentBlock{&types.ContentBlockMemberText{Value: text}},
	}}}
}

const goodJSON = `{"category":"billing","urgency":"high","confidence":0.9,"order_id":"ORD-1"}`

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

var _ net.Error = timeoutErr{}

func TestClassifyParsing(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    classify.Category
		wantErr error
	}{
		{"valid", goodJSON, classify.CategoryBilling, nil},
		{"fenced", "```json\n" + goodJSON + "\n```", classify.CategoryBilling, nil},
		{"invalid json", "I think it is billing", "", classify.ErrInvalidOutput},
		{"wrong enum", `{"category":"spam","urgency":"low","confidence":0.5}`, "", classify.ErrInvalidOutput},
		{"unknown field", `{"category":"other","urgency":"low","confidence":0.5,"x":1}`, "", classify.ErrInvalidOutput},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := New(&stubAPI{out: reply(tc.text)}, "m")
			res, err := c.Classify(t.Context(), classify.Input{Subject: "s", Body: "b"})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if err == nil && res.Category != tc.want {
				t.Fatalf("category = %s", res.Category)
			}
		})
	}
}

func TestClassifyNoMessage(t *testing.T) {
	c := New(&stubAPI{out: &bedrockruntime.ConverseOutput{}}, "m")
	if _, err := c.Classify(t.Context(), classify.Input{}); !errors.Is(err, classify.ErrInvalidOutput) {
		t.Fatalf("err = %v", err)
	}
}

func TestRequest(t *testing.T) {
	api := &stubAPI{out: reply(goodJSON)}
	c := New(api, "model-x")
	in := classify.Input{Subject: strings.Repeat("s", 1000), Body: strings.Repeat("é", 9000), Source: cases.SourceForm}
	if _, err := c.Classify(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	g := api.got
	if *g.ModelId != "model-x" || *g.InferenceConfig.MaxTokens != MaxTokens || *g.InferenceConfig.Temperature != 0 {
		t.Fatalf("bad request config: %+v", g)
	}
	text := g.Messages[0].Content[0].(*types.ContentBlockMemberText).Value
	if n := strings.Count(text, "é"); n != MaxBodyChars {
		t.Fatalf("body chars = %d, want %d", n, MaxBodyChars)
	}
	if n := strings.Count(text, "s"); n > MaxSubjectChars+10 {
		t.Fatalf("subject not truncated: %d", n)
	}
}

func TestErrorClassification(t *testing.T) {
	api := func(code string) error { return &smithy.GenericAPIError{Code: code, Message: "x"} }
	tests := []struct {
		name        string
		err         error
		unavailable bool
	}{
		{"throttling", api("ThrottlingException"), false},
		{"service unavailable", api("ServiceUnavailableException"), false},
		{"internal", api("InternalServerException"), false},
		{"model timeout", api("ModelTimeoutException"), false},
		{"deadline", context.DeadlineExceeded, false},
		{"network timeout", timeoutErr{}, false},
		{"access denied", api("AccessDeniedException"), true},
		{"validation", api("ValidationException"), true},
		{"unknown model", api("ResourceNotFoundException"), true},
		{"unknown error", errors.New("boom"), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(&stubAPI{err: tc.err}, "m").Classify(t.Context(), classify.Input{})
			if err == nil || errors.Is(err, classify.ErrUnavailable) != tc.unavailable {
				t.Fatalf("err = %v, unavailable want %v", err, tc.unavailable)
			}
			if errors.Is(err, classify.ErrInvalidOutput) {
				t.Fatalf("must not be invalid output: %v", err)
			}
		})
	}
}
