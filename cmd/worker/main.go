// Command worker consumes SQS batches as a Lambda function.
package main

import (
	"log/slog"
	"os"

	"github.com/aws/aws-lambda-go/lambda"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/version"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if os.Getenv("AWS_LAMBDA_RUNTIME_API") == "" {
		logger.Info("worker runs only as a Lambda for now; local queue polling arrives in a later change",
			"version", version.Version)
		return
	}
	h := &worker.Handler{Logger: logger}
	lambda.Start(h.Handle)
}
