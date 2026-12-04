package config

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeGetter struct {
	val   string
	err   error
	calls int
}

func (f *fakeGetter) GetSecret(context.Context, string) (string, error) {
	f.calls++
	return f.val, f.err
}

func TestResolveSecret(t *testing.T) {
	long := strings.Repeat("s", MinWebhookSecretLen)
	tests := []struct {
		name      string
		cfg       Config
		g         *fakeGetter
		want      string
		wantCalls int
		wantErr   error
		anyErr    bool
	}{
		{name: "local secret untouched", cfg: Config{WebhookSecret: long, WebhookSecretParam: "/p"}, g: &fakeGetter{}, want: long},
		{name: "no param", cfg: Config{}, g: &fakeGetter{}, want: ""},
		{name: "found", cfg: Config{WebhookSecretParam: "/p"}, g: &fakeGetter{val: long}, want: long, wantCalls: 1},
		{name: "not found", cfg: Config{WebhookSecretParam: "/p"}, g: &fakeGetter{err: ErrSecretNotFound}, wantCalls: 1, wantErr: ErrSecretNotFound},
		{name: "error", cfg: Config{WebhookSecretParam: "/p"}, g: &fakeGetter{err: errors.New("boom")}, wantCalls: 1, anyErr: true},
		{name: "origin found", cfg: Config{WebhookSecret: long, OriginAuthParam: "/o"}, g: &fakeGetter{val: long}, want: long, wantCalls: 1},
		{name: "origin not found", cfg: Config{WebhookSecret: long, OriginAuthParam: "/o"}, g: &fakeGetter{err: ErrSecretNotFound}, wantCalls: 1, wantErr: ErrSecretNotFound},
		{name: "origin too short", cfg: Config{WebhookSecret: long, OriginAuthParam: "/o"}, g: &fakeGetter{val: "short"}, wantCalls: 1, anyErr: true},
		{name: "too short", cfg: Config{WebhookSecretParam: "/p"}, g: &fakeGetter{val: "short"}, wantCalls: 1, anyErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveSecret(context.Background(), tt.cfg, tt.g)
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
			case tt.anyErr:
				if err == nil {
					t.Fatal("expected error")
				}
			case err != nil:
				t.Fatalf("unexpected error: %v", err)
			case got.WebhookSecret != tt.want:
				t.Fatalf("secret mismatch")
			}
			if tt.g.calls != tt.wantCalls {
				t.Fatalf("calls = %d, want %d", tt.g.calls, tt.wantCalls)
			}
		})
	}
}
