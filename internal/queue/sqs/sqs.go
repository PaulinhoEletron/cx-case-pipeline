// Package sqs is the SQS adapter of the case queue.
package sqs

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
)

// API is the subset of the SQS client used here.
type API interface {
	GetQueueUrl(ctx context.Context, in *awssqs.GetQueueUrlInput, opts ...func(*awssqs.Options)) (*awssqs.GetQueueUrlOutput, error)
	SendMessage(ctx context.Context, in *awssqs.SendMessageInput, opts ...func(*awssqs.Options)) (*awssqs.SendMessageOutput, error)
}

// Queue sends case IDs to one queue. The queue URL is resolved once.
type Queue struct {
	api  API
	name string

	mu  sync.Mutex
	url string
}

// New returns a Queue for the named queue.
func New(api API, queueName string) *Queue { return &Queue{api: api, name: queueName} }

func (q *Queue) queueURL(ctx context.Context) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.url != "" {
		return q.url, nil
	}
	out, err := q.api.GetQueueUrl(ctx, &awssqs.GetQueueUrlInput{QueueName: aws.String(q.name)})
	if err != nil {
		return "", fmt.Errorf("resolve queue url: %w", err)
	}
	q.url = aws.ToString(out.QueueUrl)
	return q.url, nil
}

// Enqueue sends {"case_id": caseID}.
func (q *Queue) Enqueue(ctx context.Context, caseID string) error {
	url, err := q.queueURL(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]string{"case_id": caseID})
	if err != nil {
		return fmt.Errorf("encode message: %w", err)
	}
	if _, err := q.api.SendMessage(ctx, &awssqs.SendMessageInput{
		QueueUrl:    aws.String(url),
		MessageBody: aws.String(string(body)),
	}); err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	return nil
}
