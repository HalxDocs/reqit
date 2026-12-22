package curl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustParse(t *testing.T, cmd string) *ParseResult {
	t.Helper()
	r, err := New().Parse(cmd)
	if err != nil {
		t.Fatalf("Parse(%q): %v", cmd, err)
	}
	return r
}

func TestDataURLEncodeIsNotDropped(t *testing.T) {
	r := mustParse(t, `curl https://api.example.com/x --data-urlencode 'q=hello world' --data-urlencode 'page=2'`)
	if r.Method != "POST" {
		t.Errorf("method = %s, want POST", r.Method)
	}
	if r.BodyType != "urlencoded" {
		t.Errorf("bodyType = %s, want urlencoded", r.BodyType)
	}
	if !strings.Contains(r.Body, "q=hello+world") || !strings.Contains(r.Body, "page=2") {
		t.Errorf("body = %q, want encoded pairs", r.Body)
	}
	if len(r.BodyForm) != 2 || r.BodyForm[0].Value != "hello world" {
		t.Errorf("bodyForm = %+v", r.BodyForm)
	}
}

func TestFormFieldsAreNotDropped(t *testing.T) {
	r := mustParse(t, `curl https://api.example.com/up -F name=reqit -F file=@photo.png -F note=hi\;type=text/plain`)
	if r.BodyType != "form" {
		t.Fatalf("bodyType = %s, want form", r.BodyType)
	}
	if len(r.BodyForm) != 3 {
		t.Fatalf("bodyForm = %+v", r.BodyForm)
	}
	if r.BodyForm[0].Key != "name" || r.BodyForm[0].Value != "reqit" {
		t.Errorf("field0 = %+v", r.BodyForm[0])
	}
	if r.BodyForm[1].Value != "photo.png" || r.BodyForm[1].ValueType != "file" {
		t.Errorf("field1 = %+v, want file field photo.png", r.BodyForm[1])
	}
	if r.BodyForm[2].Value != "hi" {
		t.Errorf("field2 = %+v, want type param stripped", r.BodyForm[2])
	}
	// And the conversion to a request payload carries the fields.
	pl := ToRequestPayload(r)
	if len(pl.BodyForm) != 3 {
		t.Errorf("payload BodyForm = %+v", pl.BodyForm)
	}
}

func TestQuotedWhitespaceAndEscapedQuotesSurvive(t *testing.T) {
	// Single quotes are literal in POSIX shells: \" inside must NOT be
	// unescaped, and runs of spaces inside the JSON string must survive.
	r := mustParse(t, `curl 'https://api.example.com/messages' -H 'Content-Type: application/json' --data-raw '{"text":"he  said \"hi\""}'`)
	want := `{"text":"he  said \"hi\""}`
	if r.Body != want {
		t.Errorf("body = %q, want %q", r.Body, want)
	}
}

func TestLineContinuations(t *testing.T) {
	cmd := "curl 'https://api.example.com/x' \\\n  -H 'X-Test: a  b' \\\n  -d '{\"k\": 1}'"
	r := mustParse(t, cmd)
	if r.URL != "https://api.example.com/x" {
		t.Errorf("url = %q", r.URL)
	}
	if r.Body != `{"k": 1}` {
		t.Errorf("body = %q", r.Body)
	}
	found := false
	for _, h := range r.Headers {
		if h.Key == "X-Test" && h.Value == "a  b" {
			found = true
		}
	}
	if !found {
		t.Errorf("headers = %+v, want X-Test preserved verbatim", r.Headers)
	}
}

func TestDataURLEncodeFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "payload.txt")
	if err := os.WriteFile(path, []byte("a & b"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := New()
	p.BaseDir = dir
	r, err := p.Parse(`curl https://api.example.com/x --data-urlencode 'blob@payload.txt'`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Body, "blob=a+%26+b") {
		t.Errorf("body = %q, want encoded file content", r.Body)
	}
}
