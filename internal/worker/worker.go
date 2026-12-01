// Package worker holds the SQS consumer logic of the worker Lambda.
package worker

import (
	"context"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"
)

// Handler processes SQS batches and reports per-message failures.
type Handler struct {
	Logger *slog.Logger
}

// Handle logs each message and returns the partial batch failure response.
// Later PRs add the processing logic; failed messages go in BatchItemFailures.
func (h *Handler) Handle(ctx context.Context, ev events.SQSEvent) (events.SQSEventResponse, error) {
	logger := h.Logger
	if logger == nil {
		logger = slog.Default()
	}
	failures := []events.SQSBatchItemFailure{}
	for _, m := range ev.Records {
		logger.InfoContext(ctx, "message received", "message_id", m.MessageId)
	}
	return events.SQSEventResponse{BatchItemFailures: failures}, nil
}
