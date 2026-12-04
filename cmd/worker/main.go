// Command worker classifies cases from SQS: a Lambda behind an event source
// mapping in AWS, a long-polling loop against ElasticMQ locally.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-lambda-go/lambda"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/awsx"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/classify"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/classify/bedrock"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/config"
	sqsqueue "github.com/PaulinhoEletron/cx-case-pipeline/internal/queue/sqs"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/store/dynamo"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/version"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/worker"
)

// newClassifier is the single place that picks the classifier. The quota
// decorator wraps both providers so local runs exercise the same path.
func newClassifier(ctx context.Context, cfg config.Config, clients *awsx.Clients) (classify.Classifier, error) {
	var next classify.Classifier = classify.Fake{}
	if cfg.LLMProvider == "bedrock" {
		br, err := awsx.NewBedrock(ctx, cfg)
		if err != nil {
			return nil, err
		}
		next = bedrock.New(br, cfg.BedrockModelID)
	}
	const day = 24 * time.Hour
	return &classify.Quota{
		Next:      next,
		Global:    dynamo.NewLimiter(clients.DynamoDB, cfg.CasesTable, cfg.LLMDailyLimit, day),
		PerSource: dynamo.NewLimiter(clients.DynamoDB, cfg.CasesTable, cfg.LLMSourceDailyLimit, day),
	}, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if err := run(logger); err != nil {
		logger.Error("fatal", "error", err.Error())
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.LoadWorker(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	clients, err := awsx.NewClients(ctx, cfg)
	if err != nil {
		return err
	}
	clf, err := newClassifier(ctx, cfg, clients)
	if err != nil {
		return err
	}
	h := &worker.Handler{
		Repo:       dynamo.New(clients.DynamoDB, cfg.CasesTable),
		Classifier: clf,
		Logger:     logger,
	}

	if os.Getenv("AWS_LAMBDA_RUNTIME_API") != "" {
		logger.Info("starting lambda", "version", version.Version)
		lambda.StartWithOptions(h.Handle, lambda.WithContext(ctx))
		return nil
	}

	logger.Info("polling queue", "queue", cfg.SQSQueueName, "version", version.Version)
	worker.Poll(ctx, sqsqueue.New(clients.SQS, cfg.SQSQueueName), h, logger)
	logger.Info("stopped")
	return nil
}
