// Package worker holds the SQS consumer logic of the worker Lambda.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/cases"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/classify"
)

// DefaultClassifyTimeout bounds one classifier call.
const DefaultClassifyTimeout = 10 * time.Second

// DefaultMaxReceiveCount matches maxReceiveCount of the queue's redrive policy.
const DefaultMaxReceiveCount = 3

// Handler classifies cases from SQS batches and reports per-message failures.
type Handler struct {
	Repo       cases.Repository
	Classifier classify.Classifier
	Now        cases.Clock   // defaults to time.Now
	Timeout    time.Duration // per classifier call; defaults to DefaultClassifyTimeout
	// MaxReceiveCount is the queue's maxReceiveCount; on the last delivery a
	// transient classifier error sends the case to the human queue instead of
	// leaving it in `received` once the message reaches the DLQ.
	MaxReceiveCount int // defaults to DefaultMaxReceiveCount
	Logger          *slog.Logger
}

type messageBody struct {
	CaseID string `json:"case_id"`
}

// Handle processes every record. Per-message problems never return an error:
// transient ones go in BatchItemFailures so SQS redelivers them (and moves
// them to the DLQ after maxReceiveCount); permanent ones are logged and dropped.
func (h *Handler) Handle(ctx context.Context, ev events.SQSEvent) (events.SQSEventResponse, error) {
	logger := h.Logger
	if logger == nil {
		logger = slog.Default()
	}
	failures := []events.SQSBatchItemFailure{}
	for _, m := range ev.Records {
		if err := h.processMessage(ctx, logger, m); err != nil {
			logger.WarnContext(ctx, "message failed, will be retried", "message_id", m.MessageId, "error", err.Error())
			failures = append(failures, events.SQSBatchItemFailure{ItemIdentifier: m.MessageId})
		}
	}
	return events.SQSEventResponse{BatchItemFailures: failures}, nil
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// processMessage returns nil when the message is done (including dropped)
// and an error when it must be retried.
func (h *Handler) processMessage(ctx context.Context, logger *slog.Logger, m events.SQSMessage) error {
	var body messageBody
	if err := json.Unmarshal([]byte(m.Body), &body); err != nil || body.CaseID == "" {
		logger.ErrorContext(ctx, "dropping message with bad body", "message_id", m.MessageId)
		return nil
	}
	logger = logger.With("message_id", m.MessageId, "case_id", body.CaseID)

	c, err := h.Repo.Get(ctx, body.CaseID)
	switch {
	case errors.Is(err, cases.ErrNotFound):
		logger.ErrorContext(ctx, "dropping message for unknown case")
		return nil
	case err != nil:
		return fmt.Errorf("load case: %w", err)
	}
	if c.Status != cases.StatusReceived {
		logger.InfoContext(ctx, "case already processed, skipping", "status", string(c.Status))
		return nil
	}

	timeout := h.Timeout
	if timeout <= 0 {
		timeout = DefaultClassifyTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := h.Classifier.Classify(cctx, classify.Input{CaseID: c.ID, Subject: c.Subject, Body: c.Body, Source: c.Source})
	switch {
	case errors.Is(err, classify.ErrInvalidOutput):
		logger.WarnContext(ctx, "classifier output invalid, moving case to human queue", "error", err.Error())
		return h.toHumanQueue(ctx, logger, c, "classifier_invalid_output")
	case errors.Is(err, classify.ErrQuotaExceeded):
		logger.WarnContext(ctx, "classifier quota exceeded, moving case to human queue")
		return h.toHumanQueue(ctx, logger, c, "classifier_quota_exceeded")
	case errors.Is(err, classify.ErrUnavailable):
		logger.ErrorContext(ctx, "classifier unavailable, moving case to human queue", "error", err.Error())
		return h.toHumanQueue(ctx, logger, c, "classifier_unavailable")
	case err != nil:
		if h.lastAttempt(m) {
			logger.ErrorContext(ctx, "classifier failed on the last attempt, moving case to human queue", "error", err.Error())
			return h.toHumanQueue(ctx, logger, c, "classifier_retries_exhausted")
		}
		return fmt.Errorf("classify: %w", err)
	}

	data := map[string]string{
		"category":   string(res.Category),
		"urgency":    string(res.Urgency),
		"confidence": strconv.FormatFloat(res.Confidence, 'f', 2, 64),
	}
	if res.AccountID != "" {
		data["account_id"] = res.AccountID
	}
	if res.OrderID != "" {
		data["order_id"] = res.OrderID
	}
	return h.finish(ctx, logger, c, cases.KindClassified, cases.ActorAI, data,
		func(version int) (cases.Case, error) {
			return h.Repo.Classify(ctx, c.ID, version, string(res.Category), h.now())
		})
}

func (h *Handler) lastAttempt(m events.SQSMessage) bool {
	limit := h.MaxReceiveCount
	if limit <= 0 {
		limit = DefaultMaxReceiveCount
	}
	n, err := strconv.Atoi(m.Attributes["ApproximateReceiveCount"])
	return err == nil && n >= limit
}

func (h *Handler) toHumanQueue(ctx context.Context, logger *slog.Logger, c cases.Case, reason string) error {
	return h.finish(ctx, logger, c, cases.KindStatusChanged, cases.ActorSystem,
		map[string]string{"reason": reason, "to": string(cases.StatusHumanQueue)},
		func(version int) (cases.Case, error) {
			return h.Repo.UpdateStatus(ctx, c.ID, version, cases.StatusHumanQueue, h.now())
		})
}

// finish appends the history entry (its ID is derived from the case, so a
// retry finds it already there) and then applies the state change. A version
// conflict or invalid transition means another delivery got there first.
func (h *Handler) finish(ctx context.Context, logger *slog.Logger, c cases.Case, kind, actor string,
	data map[string]string, update func(version int) (cases.Case, error)) error {
	now := h.now()
	err := h.Repo.AppendHistory(ctx, cases.HistoryEntry{
		CaseID: c.ID,
		ID:     cases.DeterministicEntryID(c.UpdatedAt, c.ID, kind),
		At:     now, Kind: kind, Actor: actor, Data: data,
	})
	if err != nil && !errors.Is(err, cases.ErrAlreadyExists) {
		return fmt.Errorf("append history: %w", err)
	}
	updated, err := update(c.Version)
	switch {
	case err == nil:
		logger.InfoContext(ctx, "case processed", "status", string(updated.Status), "category", updated.Category)
		return nil
	case errors.Is(err, cases.ErrConflict), errors.Is(err, cases.ErrInvalidTransition):
		cur, gerr := h.Repo.Get(ctx, c.ID)
		if gerr != nil {
			return fmt.Errorf("reload case after %w: %w", err, gerr)
		}
		if cur.Status != cases.StatusReceived {
			logger.InfoContext(ctx, "case moved concurrently, skipping", "status", string(cur.Status))
			return nil
		}
		return fmt.Errorf("update case: %w", err)
	default:
		return fmt.Errorf("update case: %w", err)
	}
}
