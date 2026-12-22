package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReqitInitGitignoresMCPTrafficAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	if err := ReqitInit(dir); err != nil {
		t.Fatal(err)
	}
	// Second run must not duplicate lines.
	if err := ReqitInit(dir); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), ".reqit/mcp_traffic.json"); n != 1 {
		t.Errorf("mcp_traffic.json listed %d times, want 1:\n%s", n, b)
	}
}

func TestReqitInitMigratesOlderGitignore(t *testing.T) {
	dir := t.TempDir()
	old := "# reqit — never commit secret environments or local overrides\n" +
		".reqit/environments.json\n" +
		".reqit/runs/\n"
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ReqitInit(dir); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{".reqit/mcp_traffic.json", ".reqit/cookies.json", ".reqit/environments.json"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("gitignore missing %q after migration:\n%s", want, b)
		}
	}
	if n := strings.Count(string(b), ".reqit/environments.json"); n != 1 {
		t.Errorf("existing line duplicated (%d):\n%s", n, b)
	}
}
