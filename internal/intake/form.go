package intake

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/cases"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/ratelimit"
)

// MaxFormBodyBytes caps the web form request body.
const MaxFormBodyBytes = 16 << 10

// HeaderIdempotencyKey is the optional idempotency header of the form.
const HeaderIdempotencyKey = "Idempotency-Key"

var idemKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)

// FormHandler serves POST /v1/cases (the public web form).
type FormHandler struct {
	Repo    cases.Repository
	Queue   Enqueuer
	Limiter ratelimit.Limiter
	Now     cases.Clock   // default time.Now
	Timeout time.Duration // per outbound call, default 3s
	Logger  *slog.Logger  // default slog.Default
}

type formPayload struct {
	CustomerEmail string `json:"customer_email"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
}

// ClientIP returns the visitor's address. In production Cloudflare is the only
// way in and sets CF-Connecting-IP, so it is trusted when it parses as an IP.
// Locally there is no Cloudflare, so it falls back to the RemoteAddr host.
func ClientIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		if a, err := netip.ParseAddr(v); err == nil {
			return a.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ServeHTTP implements http.Handler.
func (h *FormHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	now, timeout, log := h.Now, h.Timeout, h.Logger
	if now == nil {
		now = time.Now
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	ip := ClientIP(r)
	allowed, retry, err := h.Limiter.Allow(ctx, ip)
	if err != nil {
		log.Error("rate limiter failed", "error", err.Error())
		fail(w, http.StatusServiceUnavailable, "unavailable", "Temporarily unavailable, retry")
		return
	}
	if !allowed {
		secs := int(retry.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		fail(w, http.StatusTooManyRequests, "rate_limited", "Too many submissions, try again later")
		return
	}

	key := r.Header.Get(HeaderIdempotencyKey)
	if key != "" && !idemKeyRe.MatchString(key) {
		fail(w, http.StatusBadRequest, "validation_failed", "Invalid Idempotency-Key", "must be 8-128 characters of A-Z a-z 0-9 _ -")
		return
	}

	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxFormBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large")
			return
		}
		fail(w, http.StatusBadRequest, "invalid_request", "Could not read request body")
		return
	}
	var p formPayload
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil || dec.More() {
		fail(w, http.StatusBadRequest, "invalid_json", "Body must be one JSON object with known fields only")
		return
	}
	if strings.TrimSpace(p.CustomerEmail) == "" {
		fail(w, http.StatusBadRequest, "validation_failed", "Invalid case", "customer_email is required")
		return
	}
	in := cases.NewInput{
		Source: cases.SourceForm, Subject: p.Subject, Body: p.Body, CustomerEmail: p.CustomerEmail,
	}
	if key != "" {
		// Scoped to the visitor so one visitor cannot collide with another's key.
		in.ID = cases.DeterministicID(cases.SourceForm, ip+"|"+key)
	}
	c, err := cases.New(in, now, rand.Reader)
	if err != nil {
		fail(w, http.StatusBadRequest, "validation_failed", "Invalid case", strings.Split(err.Error(), "\n")...)
		return
	}

	res, ok := store(ctx, w, h.Repo, h.Queue, log, c)
	if !ok {
		return
	}
	status := http.StatusCreated
	if res.Duplicate {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"id": c.ID, "status": res.Status})
}
