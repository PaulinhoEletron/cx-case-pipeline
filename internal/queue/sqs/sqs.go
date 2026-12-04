// Package sqs is the SQS adapter of the case queue.
package sqs

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	awssqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// API is the subset of the SQS client used here.
type API interface {
	GetQueueUrl(ctx context.Context, in *awssqs.GetQueueUrlInput, opts ...func(*awssqs.Options)) (*awssqs.GetQueueUrlOutput, error)
	SendMessage(ctx context.Context, in *awssqs.SendMessageInput, opts ...func(*awssqs.Options)) (*awssqs.SendMessageOutput, error)
	ReceiveMessage(ctx context.Context, in *awssqs.ReceiveMessageInput, opts ...func(*awssqs.Options)) (*awssqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, in *awssqs.DeleteMessageInput, opts ...func(*awssqs.Options)) (*awssqs.DeleteMessageOutput, error)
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

// Receive long-polls for up to 10 messages and returns them in the shape
// Lambda delivers them, so local runs can feed the same handler. It returns
// an empty slice when the wait time passes with no messages.
func (q *Queue) Receive(ctx context.Context, waitSeconds int32) ([]events.SQSMessage, error) {
	url, err := q.queueURL(ctx)
	if err != nil {
		return nil, err
	}
	out, err := q.api.ReceiveMessage(ctx, &awssqs.ReceiveMessageInput{
		QueueUrl:            aws.String(url),
		MaxNumberOfMessages: 10,
		WaitTimeSeconds:     waitSeconds,
		MessageSystemAttributeNames: []awssqstypes.MessageSystemAttributeName{
			awssqstypes.MessageSystemAttributeNameApproximateReceiveCount,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("receive messages: %w", err)
	}
	msgs := make([]events.SQSMessage, 0, len(out.Messages))
	for _, m := range out.Messages {
		msgs = append(msgs, events.SQSMessage{
			MessageId:     aws.ToString(m.MessageId),
			ReceiptHandle: aws.ToString(m.ReceiptHandle),
			Body:          aws.ToString(m.Body),
			Attributes:    m.Attributes,
		})
	}
	return msgs, nil
}

// Delete removes a received message from the queue.
func (q *Queue) Delete(ctx context.Context, receiptHandle string) error {
	url, err := q.queueURL(ctx)
	if err != nil {
		return err
	}
	if _, err := q.api.DeleteMessage(ctx, &awssqs.DeleteMessageInput{
		QueueUrl: aws.String(url), ReceiptHandle: aws.String(receiptHandle),
	}); err != nil {
		return fmt.Errorf("delete message: %w", err)
	}
	return nil
}
