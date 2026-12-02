package config

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrSecretNotFound is returned by a SecretGetter when the parameter is missing.
var ErrSecretNotFound = errors.New("secret parameter not found")

// SecretGetter fetches a decrypted secret by parameter name.
type SecretGetter interface {
	GetSecret(ctx context.Context, name string) (string, error)
}

// secretFetchTimeout bounds the cold-start SSM call.
const secretFetchTimeout = 3 * time.Second

// ResolveSecret returns cfg with WebhookSecret filled in from the SSM
// parameter when it was not provided directly. The value is never logged.
func ResolveSecret(ctx context.Context, cfg Config, g SecretGetter) (Config, error) {
	if cfg.WebhookSecret != "" || cfg.WebhookSecretParam == "" {
		return cfg, nil
	}
	ctx, cancel := context.WithTimeout(ctx, secretFetchTimeout)
	defer cancel()
	v, err := g.GetSecret(ctx, cfg.WebhookSecretParam)
	if err != nil {
		return cfg, fmt.Errorf("fetch webhook secret %q: %w", cfg.WebhookSecretParam, err)
	}
	if len(v) < MinWebhookSecretLen {
		return cfg, fmt.Errorf("webhook secret %q must be at least %d bytes", cfg.WebhookSecretParam, MinWebhookSecretLen)
	}
	cfg.WebhookSecret = v
	return cfg, nil
}
