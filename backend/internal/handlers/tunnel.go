package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

// realSentryHost is the actual Sentry ingest endpoint for this project's org.
// Set via SENTRY_INGEST_HOST environment variable.
func realSentryHost() string { return os.Getenv("SENTRY_INGEST_HOST") }

// SentryIngestProxy serves POST /api/:projectId/envelope/ and forwards the
// envelope to the real Sentry ingest. This is used when the frontend DSN is
// pointed at the Go backend (http://key@10.0.2.2:8080/projectId) so that both
// the native Android transport (OkHttp) and the JS transport (fetch) deliver
// envelopes here instead of trying to reach Sentry directly — which the
// Android emulator cannot do without internet access.
//
// Unlike TunnelSentry, the destination is hardcoded (not extracted from the
// envelope) to avoid an infinite loop when the DSN host is our own server.
func SentryIngestProxy(c *gin.Context) {
	projectID := c.Param("projectId")
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	// Rewrite the DSN in the envelope's first-line header so Sentry sees its
	// real ingest host instead of 10.0.2.2:8080. Without this, Sentry returns
	// 401 because the DSN host doesn't match any known ingest endpoint.
	body = rewriteEnvelopeDSN(body, projectID)

	target := fmt.Sprintf("https://%s/api/%s/envelope/", realSentryHost(), projectID)
	log.Printf("[proxy] → forwarding %d bytes to %s", len(body), target)

	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/x-sentry-envelope")
	// Forward the Sentry auth header that the native SDK attaches.
	if auth := c.Request.Header.Get("X-Sentry-Auth"); auth != "" {
		req.Header.Set("X-Sentry-Auth", auth)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("[proxy] upstream error: %v", err)
		c.Status(http.StatusBadGateway)
		return
	}
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		log.Printf("[proxy] ← %d: %s", resp.StatusCode, string(respBody))
	} else {
		log.Printf("[proxy] ← %d", resp.StatusCode)
	}
	c.Status(resp.StatusCode)
}

// rewriteEnvelopeDSN replaces the local proxy DSN (http://key@10.0.2.2:8080/…)
// in the envelope's first-line header with the real Sentry ingest DSN so that
// Sentry can authenticate the envelope correctly.
func rewriteEnvelopeDSN(body []byte, projectID string) []byte {
	idx := bytes.IndexByte(body, '\n')
	if idx < 0 {
		return body
	}
	firstLine := body[:idx]

	var header map[string]json.RawMessage
	if err := json.Unmarshal(firstLine, &header); err != nil {
		return body
	}

	dsnRaw, ok := header["dsn"]
	if !ok {
		return body
	}
	var dsn string
	if err := json.Unmarshal(dsnRaw, &dsn); err != nil {
		return body
	}

	// Only rewrite if the DSN points at our local proxy.
	if !strings.Contains(dsn, "10.0.2.2") {
		return body
	}

	u, err := url.Parse(dsn)
	if err != nil {
		return body
	}
	realDSN := fmt.Sprintf("https://%s@%s/%s", u.User.String(), realSentryHost(), projectID)
	newDSNRaw, err := json.Marshal(realDSN)
	if err != nil {
		return body
	}
	header["dsn"] = newDSNRaw

	newHeader, err := json.Marshal(header)
	if err != nil {
		return body
	}

	// Reconstruct: new header line + newline + rest of envelope unchanged.
	return append(append(newHeader, '\n'), body[idx+1:]...)
}

// TunnelSentry receives Sentry envelopes from the mobile app (running inside
// the Android emulator) and forwards them to the real Sentry ingest endpoint.
//
// The emulator's network stack cannot reach the public internet directly, but
// it can reach the host machine via 10.0.2.2. This handler acts as a local
// proxy so the SDK's tunnel option can point at the backend instead of the
// unreachable ingest host.
func TunnelSentry(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	// Every Sentry envelope starts with a header JSON line that contains the
	// DSN.  Extract it so we know which project and ingest host to forward to.
	firstLine := body
	if idx := bytes.IndexByte(body, '\n'); idx >= 0 {
		firstLine = body[:idx]
	}

	var header struct {
		DSN string `json:"dsn"`
	}
	if err := json.Unmarshal(firstLine, &header); err != nil || header.DSN == "" {
		log.Printf("[tunnel] failed to parse envelope header: %v", err)
		c.Status(http.StatusBadRequest)
		return
	}

	u, err := url.Parse(header.DSN)
	if err != nil {
		log.Printf("[tunnel] invalid DSN: %v", err)
		c.Status(http.StatusBadRequest)
		return
	}

	host := u.Hostname()
	projectID := strings.TrimPrefix(u.Path, "/")
	target := fmt.Sprintf("https://%s/api/%s/envelope/", host, projectID)

	log.Printf("[tunnel] → forwarding %d bytes to %s", len(body), target)

	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/x-sentry-envelope")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("[tunnel] upstream error: %v", err)
		c.Status(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	log.Printf("[tunnel] ← %d", resp.StatusCode)
	c.Status(resp.StatusCode)
}
