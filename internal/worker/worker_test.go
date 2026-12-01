package worker

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestHandle(t *testing.T) {
	tests := []struct {
		name string
		ids  []string
	}{
		{"empty batch", nil},
		{"two messages", []string{"m1", "m2"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			h := &Handler{Logger: slog.New(slog.NewJSONHandler(&buf, nil))}
			var ev events.SQSEvent
			for _, id := range tc.ids {
				ev.Records = append(ev.Records, events.SQSMessage{MessageId: id})
			}
			resp, err := h.Handle(t.Context(), ev)
			if err != nil {
				t.Fatal(err)
			}
			if resp.BatchItemFailures == nil || len(resp.BatchItemFailures) != 0 {
				t.Fatalf("failures: %#v", resp.BatchItemFailures)
			}
			for _, id := range tc.ids {
				if !strings.Contains(buf.String(), `"message_id":"`+id+`"`) {
					t.Fatalf("id %s not logged: %s", id, buf.String())
				}
			}
		})
	}
}
