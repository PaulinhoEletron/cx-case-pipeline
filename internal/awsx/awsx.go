// Package awsx holds AWS SDK adapters: client construction and readiness checkers.
package awsx

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/config"
)

// Clients bundles the AWS service clients used by the API.
type Clients struct {
	DynamoDB *dynamodb.Client
	SQS      *sqs.Client
}

// NewClients builds the clients, honouring local endpoint overrides.
func NewClients(ctx context.Context, cfg config.Config) (*Clients, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.Region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return &Clients{
		DynamoDB: dynamodb.NewFromConfig(awsCfg, func(o *dynamodb.Options) {
			if cfg.DynamoDBEndpoint != "" {
				o.BaseEndpoint = aws.String(cfg.DynamoDBEndpoint)
			}
		}),
		SQS: sqs.NewFromConfig(awsCfg, func(o *sqs.Options) {
			if cfg.SQSEndpoint != "" {
				o.BaseEndpoint = aws.String(cfg.SQSEndpoint)
			}
		}),
	}, nil
}

// DynamoDBChecker verifies DynamoDB is reachable.
type DynamoDBChecker struct{ Client *dynamodb.Client }

// Name implements httpapi.Checker.
func (DynamoDBChecker) Name() string { return "dynamodb" }

// Check lists at most one table.
func (c DynamoDBChecker) Check(ctx context.Context) error {
	_, err := c.Client.ListTables(ctx, &dynamodb.ListTablesInput{Limit: aws.Int32(1)})
	if err != nil {
		return fmt.Errorf("dynamodb list tables: %w", err)
	}
	return nil
}

// SQSChecker verifies the configured queue exists.
type SQSChecker struct {
	Client    *sqs.Client
	QueueName string
}

// Name implements httpapi.Checker.
func (SQSChecker) Name() string { return "sqs" }

// Check resolves the queue URL.
func (c SQSChecker) Check(ctx context.Context) error {
	_, err := c.Client.GetQueueUrl(ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(c.QueueName)})
	if err != nil {
		return fmt.Errorf("sqs get queue url: %w", err)
	}
	return nil
}
