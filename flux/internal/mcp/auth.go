package mcp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// MCPTokenEnv overrides the HTTP transport token. Useful for containers and
// remote agents where a shared secret is provisioned out of band.
const MCPTokenEnv = "REQIT_MCP_TOKEN"

// MCPToken returns the bearer token required by the HTTP transport. It comes
// from REQIT_MCP_TOKEN when set, otherwise from a per-install file at
// <UserConfigDir>/flux/mcp-token (0600), generated on first use. An empty
// return means no token could be loaded or created; callers must fail closed.
func MCPToken() string {
	if v := strings.TrimSpace(os.Getenv(MCPTokenEnv)); v != "" {
		return v
	}
	path, err := mcpTokenPath()
	if err != nil {
		return ""
	}
	if b, err := os.ReadFile(path); err == nil {
		if v := strings.TrimSpace(string(b)); v != "" {
			return v
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	token := hex.EncodeToString(raw)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return ""
	}
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return ""
	}
	return token
}

func mcpTokenPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "flux", "mcp-token"), nil
}

// authorized reports whether r carries the expected bearer token.
func authorized(r *http.Request, token string) bool {
	if token == "" {
		return false
	}
	got := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	// TrimPrefix is a no-op without the scheme; require the Bearer form.
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

func isLoopbackHost(host string) bool {
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loopbackOrigin reports whether the request Origin (when present) is a
// local page. Non-browser clients send no Origin and pass; browsers from
// other sites are rejected — the Streamable HTTP DNS-rebinding defence.
func loopbackOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return isLoopbackHost(u.Hostname())
}
