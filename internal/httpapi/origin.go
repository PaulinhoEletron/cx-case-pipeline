package httpapi

import (
	"crypto/subtle"
	"net/http"
)

// HeaderOriginAuth carries the shared secret Cloudflare adds to every request.
const HeaderOriginAuth = "X-Origin-Auth"

// RequireOrigin rejects every request whose X-Origin-Auth header does not
// equal secret. It gives no detail about why, and never logs the value.
func RequireOrigin(secret []byte, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get(HeaderOriginAuth))
		if len(secret) == 0 || subtle.ConstantTimeCompare(got, secret) != 1 {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
