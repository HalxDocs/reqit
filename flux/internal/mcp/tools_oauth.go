package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flux/internal/security"
)

func handleOAuthDiscover() ToolHandler {
	return func(args json.RawMessage) (string, error) {
		var p struct {
			Issuer string `json:"issuer"`
		}
		if err := json.Unmarshal(args, &p); err != nil {
			return "", err
		}
		if p.Issuer == "" {
			return "", fmt.Errorf("issuer is required, e.g. https://accounts.google.com")
		}
		// Use internal oauth2 discovery directly
		// Lazy import to avoid cycle — we import here via a helper that shells out to the engine
		// Instead, do a raw well-known fetch so this tool works even without the full engine wired.
		meta, err := discoverGeneric(p.Issuer)
		if err != nil {
			return "", err
		}
		b, _ := json.MarshalIndent(meta, "", "  ")
		return string(b), nil
	}
}

// validateIssuerURL gates discovery fetches: http/https only, and the host
// must pass the SSRF guard — except loopback, where local dev IdPs
// (Keycloak in Docker, etc.) legitimately live.
func validateIssuerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid issuer URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("issuer URL must be http or https")
	}
	if u.Hostname() == "" {
		return fmt.Errorf("issuer URL has no host")
	}
	if isLoopbackHost(u.Hostname()) {
		return nil
	}
	return security.ValidateURL(raw)
}

func discoverGeneric(issuer string) (map[string]any, error) {
	if err := validateIssuerURL(issuer); err != nil {
		return nil, err
	}
	// Try both OIDC and RFC 8414 well-known paths.
	issuer = strings.TrimRight(issuer, "/")
	paths := []string{
		issuer + "/.well-known/openid-configuration",
		issuer + "/.well-known/oauth-authorization-server",
	}
	var lastErr error
	for _, u := range paths {
		resp, err := httpGetJSON(u)
		if err != nil {
			lastErr = err
			continue
		}
		if resp["authorization_endpoint"] != nil && resp["token_endpoint"] != nil {
			resp["issuer"] = issuer
			return resp, nil
		}
		lastErr = fmt.Errorf("discovery at %s missing endpoints", u)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("discovery failed for %s", issuer)
	}
	return nil, lastErr
}

func httpGetJSON(u string) (map[string]any, error) {
	if err := validateIssuerURL(u); err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		// Re-validate every redirect hop so a public URL cannot bounce the
		// fetch onto a private address.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			return validateIssuerURL(req.URL.String())
		},
	}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s returned %d", u, resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

func handleOAuthDiagnoseLoopback() ToolHandler {
	return func(args json.RawMessage) (string, error) {
		// We can't run the full Go diagnose (needs browser) in a headless MCP call,
		// so we do the part OpenCode can verify: can we bind a loopback listener?
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", fmt.Errorf("loopback bind failed: %w — another process may hold the loopback port. Try a fixed port like 127.0.0.1:7317", err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		return fmt.Sprintf("loopback OK — 127.0.0.1:%d is free. The OS browser should be able to reach http://127.0.0.1:%d/callback . If the browser shows 'This site can't be reached', check firewall/proxy or try --http mode.", port, port), nil
	}
}
