package scripting

import (
	"testing"

	"flux/internal/models"
)

// A global set by one script must not be visible to the next — runtimes are
// no longer pooled.
func TestScriptGlobalsDoNotLeakBetweenRuns(t *testing.T) {
	payload := &models.RequestPayload{Method: "GET", URL: "https://example.com"}
	if _, _, _, _, err := RunPreScript(`globalThis.leaked = "yes"; pm.variables.set("a", "1");`, payload); err != nil {
		t.Fatal(err)
	}
	vars, _, _, _, err := RunPreScript(`pm.variables.set("saw", typeof leaked);`, payload)
	if err != nil {
		t.Fatal(err)
	}
	if vars["saw"] != "undefined" {
		t.Errorf("second script saw leaked global: typeof leaked = %q, want undefined", vars["saw"])
	}
}
