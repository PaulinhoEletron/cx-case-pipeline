// Command webhooksign sends a signed sample webhook to the local API.
// It reads WEBHOOK_SECRET and ORIGIN_AUTH from the environment and is for local use only.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/PaulinhoEletron/cx-case-pipeline/internal/httpapi"
	"github.com/PaulinhoEletron/cx-case-pipeline/internal/intake"
)

func main() {
	secret := os.Getenv("WEBHOOK_SECRET")
	if secret == "" {
		fmt.Fprintln(os.Stderr, "webhooksign: WEBHOOK_SECRET is empty")
		os.Exit(1)
	}
	origin := os.Getenv("ORIGIN_AUTH")
	if origin == "" {
		fmt.Fprintln(os.Stderr, "webhooksign: ORIGIN_AUTH is empty")
		os.Exit(1)
	}
	url, ref := "http://localhost:8080/v1/webhooks/cases", "sample-1"
	if len(os.Args) > 1 {
		ref = os.Args[1]
	}
	body := []byte(fmt.Sprintf(`{"external_ref":%q,"subject":"Where is my order?","body":"My order has not arrived yet.","customer_email":"customer@example.com"}`, ref))
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		fmt.Fprintln(os.Stderr, "webhooksign:", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(httpapi.HeaderOriginAuth, origin)
	req.Header.Set(intake.HeaderTimestamp, ts)
	req.Header.Set(intake.HeaderSignature, intake.Sign([]byte(secret), ts, body))
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req) //nolint:gosec // fixed localhost URL, local dev tool
	if err != nil {
		fmt.Fprintln(os.Stderr, "webhooksign:", err)
		os.Exit(1)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	fmt.Printf("%d %s", resp.StatusCode, out)
}
