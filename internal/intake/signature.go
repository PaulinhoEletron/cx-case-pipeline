// Package intake receives signed webhooks, creates cases idempotently and
// enqueues them for processing.
package intake

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Header names of a signed webhook.
const (
	HeaderTimestamp = "X-Webhook-Timestamp"
	HeaderSignature = "X-Webhook-Signature"
)

// MaxClockSkew is how far a timestamp may be from now, in either direction.
const MaxClockSkew = 5 * time.Minute

// ErrUnauthorized is returned for every signature failure; it deliberately
// does not say which part was wrong.
var ErrUnauthorized = errors.New("intake: invalid signature")

// Sign returns the signature header value for a timestamp and raw body.
func Sign(secret []byte, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Verify checks the timestamp window and the HMAC in constant time.
func Verify(secret []byte, timestamp, signature string, body []byte, now time.Time) error {
	sec, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrUnauthorized
	}
	skew := now.Sub(time.Unix(sec, 0))
	if skew > MaxClockSkew || skew < -MaxClockSkew {
		return ErrUnauthorized
	}
	hexSig, ok := strings.CutPrefix(signature, "sha256=")
	if !ok {
		return ErrUnauthorized
	}
	got, err := hex.DecodeString(hexSig)
	if err != nil {
		return ErrUnauthorized
	}
	want, _ := hex.DecodeString(strings.TrimPrefix(Sign(secret, timestamp, body), "sha256="))
	if !hmac.Equal(got, want) {
		return ErrUnauthorized
	}
	return nil
}
