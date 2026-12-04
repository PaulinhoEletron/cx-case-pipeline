package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireOrigin(t *testing.T) {
	secret := strings.Repeat("s", 32)
	tests := []struct {
		name   string
		path   string
		header *string
		want   int
	}{
		{name: "missing", path: "/v1/cases", want: http.StatusForbidden},
		{name: "wrong same length", path: "/v1/cases", header: ptr(strings.Repeat("t", 32)), want: http.StatusForbidden},
		{name: "wrong length", path: "/v1/cases", header: ptr("short"), want: http.StatusForbidden},
		{name: "prefix of secret", path: "/v1/cases", header: ptr(secret[:31]), want: http.StatusForbidden},
		{name: "empty header", path: "/v1/cases", header: ptr(""), want: http.StatusForbidden},
		{name: "right", path: "/v1/cases", header: ptr(secret), want: http.StatusNoContent},
		{name: "healthz without header", path: "/healthz", want: http.StatusForbidden},
		{name: "readyz without header", path: "/readyz", want: http.StatusForbidden},
		{name: "healthz with header", path: "/healthz", header: ptr(secret), want: http.StatusNoContent},
	}
	h := RequireOrigin([]byte(secret), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)
			if tt.header != nil {
				req.Header.Set(HeaderOriginAuth, *tt.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("code = %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusForbidden && strings.TrimSpace(rec.Body.String()) != `{"error":"forbidden"}` {
				t.Fatalf("body = %q", rec.Body.String())
			}
		})
	}
}

func TestRequireOriginEmptySecretDeniesAll(t *testing.T) {
	h := RequireOrigin(nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d", rec.Code)
	}
}

func ptr(s string) *string { return &s }
