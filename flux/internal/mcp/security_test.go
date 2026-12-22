package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"flux/internal/models"
)

func TestHTTPRequiresBearerToken(t *testing.T) {
	srv := NewServer(t.TempDir())
	RegisterAll(srv)
	hs := NewHTTPServerWithToken(srv, "s3cret-token")
	ts := httptest.NewServer(hs.Handler())
	defer ts.Close()

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	mkReq := func(token, origin string) *http.Response {
		req, _ := http.NewRequest("POST", ts.URL+"/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	if resp := mkReq("", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: got %d, want 401", resp.StatusCode)
	} else if resp.Header.Get("WWW-Authenticate") == "" {
		t.Error("401 must carry WWW-Authenticate")
	}
	if resp := mkReq("wrong", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("wrong token: got %d, want 401", resp.StatusCode)
	}
	if resp := mkReq("s3cret-token", ""); resp.StatusCode != http.StatusOK {
		t.Errorf("good token: got %d, want 200", resp.StatusCode)
	}
	// Browsers are only allowed from loopback origins (DNS-rebinding defence).
	if resp := mkReq("s3cret-token", "https://evil.example"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("foreign origin: got %d, want 403", resp.StatusCode)
	}
	resp := mkReq("s3cret-token", "http://127.0.0.1:5173")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("loopback origin: got %d, want 200", resp.StatusCode)
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" {
		t.Errorf("CORS must echo the loopback origin, got %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	// Health probes stay public.
	hresp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	if hresp.StatusCode != http.StatusOK {
		t.Errorf("health: got %d, want 200", hresp.StatusCode)
	}
}

func TestMCPTokenFromEnv(t *testing.T) {
	t.Setenv(MCPTokenEnv, "env-token")
	if got := MCPToken(); got != "env-token" {
		t.Errorf("MCPToken() = %q, want env-token", got)
	}
}

func TestRedactEnvironmentAndRequest(t *testing.T) {
	orig := models.Environment{
		Name: "prod",
		Vars: []models.EnvVar{{Key: "API_KEY", Value: "sk-live-1", Enabled: true}},
	}
	if env := redactEnvironment(orig, false); env.Vars[0].Value != redactedValue {
		t.Errorf("env value = %q, want redacted", env.Vars[0].Value)
	}
	if got := redactEnvironment(orig, true); got.Vars[0].Value != "sk-live-1" {
		t.Error("includeSecrets must keep values")
	}

	r := redactRequest(models.SavedRequest{Payload: models.RequestPayload{
		AuthValue: `{"accessToken":"tok"}`,
		ClientKey: "-----BEGIN PRIVATE KEY-----",
		Headers: []models.Header{
			{Key: "Authorization", Value: "Bearer abc", Enabled: true},
			{Key: "X-Trace-Id", Value: "keep-me", Enabled: true},
		},
	}}, false)
	if r.Payload.AuthValue != redactedValue || r.Payload.ClientKey != redactedValue {
		t.Errorf("credential fields not masked: %+v", r.Payload)
	}
	if r.Payload.Headers[0].Value != redactedValue {
		t.Errorf("Authorization header = %q, want redacted", r.Payload.Headers[0].Value)
	}
	if r.Payload.Headers[1].Value != "keep-me" {
		t.Errorf("safe header must survive, got %q", r.Payload.Headers[1].Value)
	}
}

func TestRedactTrafficParams(t *testing.T) {
	raw := []byte(`{"name":"set_variable","arguments":{"environment":"dev","key":"k","value":"sk-live-9"}}`)
	out := redactTrafficParams("set_variable", raw)
	if strings.Contains(string(out), "sk-live-9") {
		t.Errorf("traffic params leak the value: %s", out)
	}
	if !strings.Contains(string(out), redactedValue) {
		t.Errorf("expected redaction marker in %s", out)
	}
}

func TestParseHistoryLimitRejectsFlagInjection(t *testing.T) {
	cases := map[string]int{
		``:                 10,
		`5`:                5,
		`"7"`:              7,
		`"-output=/tmp/x"`: 10,
		`"999"`:            100,
		`"-3"`:             1,
		`{"$gt":""}`:       10,
	}
	for in, want := range cases {
		if got := parseHistoryLimit(json.RawMessage(in)); got != want {
			t.Errorf("parseHistoryLimit(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestOAuthDiscoverRejectsMetadataAndBadSchemes(t *testing.T) {
	for _, u := range []string{
		"http://169.254.169.254/latest/meta-data",
		"file:///etc/passwd",
		"https://10.0.0.5/issuer",
		"ftp://example.com/issuer",
	} {
		if err := validateIssuerURL(u); err == nil {
			t.Errorf("validateIssuerURL(%q) passed, want error", u)
		}
	}
}

func TestOAuthDiscoverLoopbackIssuer(t *testing.T) {
	// Local dev IdPs on loopback stay allowed and the response is bounded.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issuer":"x","authorization_endpoint":"https://idp.example/auth","token_endpoint":"https://idp.example/token"}`))
	}))
	defer ts.Close()
	meta, err := discoverGeneric(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	if meta["token_endpoint"] == nil {
		t.Errorf("expected discovery metadata, got %v", meta)
	}
}
