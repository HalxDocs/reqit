package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"flux/internal/models"
)

// Regression: data-driven mode fed extraction an always-empty body (and no
// headers anywhere), so extract-token-reuse chains silently produced "".
func TestDataDrivenExtractionChainsIntoNextRequest(t *testing.T) {
	var sawAuth, sawSess string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Session", "sess9")
		switch r.URL.Path {
		case "/login":
			_, _ = w.Write([]byte(`{"token":"abc123"}`))
		case "/who":
			sawAuth = r.Header.Get("Authorization")
			sawSess = r.Header.Get("X-Sess")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	reqs := []models.RunnerRequest{
		{
			ID: "1", Name: "login",
			Payload: models.RequestPayload{Method: "GET", URL: srv.URL + "/login"},
			ExtractRules: []models.ExtractRule{
				{Type: "body_json", Source: "token", Target: "token"},
				{Type: "header", Source: "X-Session", Target: "sess"},
			},
		},
		{
			ID: "2", Name: "who",
			Payload: models.RequestPayload{
				Method: "GET", URL: srv.URL + "/who",
				Headers: []models.Header{
					{Key: "Authorization", Value: "Bearer {{token}}", Enabled: true},
					{Key: "X-Sess", Value: "{{sess}}", Enabled: true},
				},
			},
		},
	}

	res := RunCollectionDataDriven(context.Background(), reqs, nil,
		[]map[string]string{{}}, map[string]string{})
	if res.Failed != 0 || len(res.Results) != 2 {
		t.Fatalf("results = %+v", res)
	}
	if sawAuth != "Bearer abc123" {
		t.Errorf("second request Authorization = %q, want Bearer abc123", sawAuth)
	}
	if sawSess != "sess9" {
		t.Errorf("second request X-Sess = %q, want sess9 (header extraction)", sawSess)
	}
}
