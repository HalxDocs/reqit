package loadtest

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"flux/internal/models"
)

// Regression: with the old drain-after-Wait design this hung forever once
// samples exceeded the 10k channel buffer. A tiny buffer + no jitter
// reproduces the condition quickly.
func TestRunLoadTestBeyondBufferDoesNotHang(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	oldBuf, oldJitter := sampleBufferSize, nextJitter
	sampleBufferSize = 16
	nextJitter = func() time.Duration { return 0 }
	defer func() { sampleBufferSize, nextJitter = oldBuf, oldJitter }()

	done := make(chan models.LoadTestResult, 1)
	go func() {
		done <- RunLoadTest(models.LoadTestConfig{
			Request:    models.RequestPayload{Method: "GET", URL: srv.URL},
			VUs:        4,
			Iterations: 200,
		}, nil)
	}()

	select {
	case res := <-done:
		if res.TotalReqs != 200 {
			t.Errorf("TotalReqs = %d, want 200", res.TotalReqs)
		}
		if res.Passed != 200 {
			t.Errorf("Passed = %d, want 200", res.Passed)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("load test hung past the sample buffer (deadlock)")
	}
}
