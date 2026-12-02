// Package config loads service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

var tableNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,255}$`)

// Config holds the runtime settings of the API.
type Config struct {
	HTTPAddr         string
	Region           string
	DynamoDBEndpoint string // empty means the real AWS endpoint
	SQSEndpoint      string // empty means the real AWS endpoint
	SQSQueueName     string
	CasesTable       string
	// WebhookSecret signs inbound webhooks. When empty, WebhookSecretParam
	// names the SSM parameter that holds it (see ResolveSecret).
	WebhookSecret      string
	WebhookSecretParam string
}

// MinWebhookSecretLen is the minimum length of WEBHOOK_SECRET in bytes.
const MinWebhookSecretLen = 32

// Load reads the configuration using getenv (usually os.Getenv), applies
// defaults and validates the result.
func Load(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		HTTPAddr:         get("HTTP_ADDR", ":8080"),
		Region:           get("AWS_REGION", "us-east-1"),
		DynamoDBEndpoint: get("DYNAMODB_ENDPOINT", ""),
		SQSEndpoint:      get("SQS_ENDPOINT", ""),
		SQSQueueName:     get("SQS_QUEUE_NAME", "cases"),
		CasesTable:       get("CASES_TABLE", "cx-cases"),
		WebhookSecret:    get("WEBHOOK_SECRET", ""),

		WebhookSecretParam: get("WEBHOOK_SECRET_PARAM", ""),
	}
	return c, c.validate()
}

func (c Config) validate() error {
	var errs []error
	if _, port, err := net.SplitHostPort(c.HTTPAddr); err != nil || port == "" {
		errs = append(errs, fmt.Errorf("HTTP_ADDR %q must be host:port", c.HTTPAddr))
	}
	if !strings.Contains(c.Region, "-") {
		errs = append(errs, fmt.Errorf("AWS_REGION %q is not a valid region", c.Region))
	}
	for name, ep := range map[string]string{"DYNAMODB_ENDPOINT": c.DynamoDBEndpoint, "SQS_ENDPOINT": c.SQSEndpoint} {
		if ep == "" {
			continue
		}
		u, err := url.Parse(ep)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, fmt.Errorf("%s %q must be an http(s) URL", name, ep))
		}
	}
	if strings.ContainsAny(c.SQSQueueName, " /") {
		errs = append(errs, fmt.Errorf("SQS_QUEUE_NAME %q is invalid", c.SQSQueueName))
	}
	if !tableNameRe.MatchString(c.CasesTable) {
		errs = append(errs, fmt.Errorf("CASES_TABLE %q is invalid", c.CasesTable))
	}
	switch {
	case c.WebhookSecret == "" && c.WebhookSecretParam != "":
		// fetched from SSM at start-up; length is checked after the fetch
	case len(c.WebhookSecret) < MinWebhookSecretLen:
		errs = append(errs, fmt.Errorf("WEBHOOK_SECRET (or WEBHOOK_SECRET_PARAM) is required and the secret must be at least %d bytes", MinWebhookSecretLen))
	}
	return errors.Join(errs...)
}
