package jwt

import "testing"

// Canonical jwt.io example token. Its payload segment is 74 chars (not
// divisible by 4), which is exactly the shape the old padded-RawURLEncoding
// path rejected.
const classicToken = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"

func TestDecodeClassicToken(t *testing.T) {
	got := Decode(classicToken)
	if got.Error != "" {
		t.Fatalf("Decode error: %s", got.Error)
	}
	if got.Header.Alg != "HS256" || got.Header.Typ != "JWT" {
		t.Errorf("header = %+v, want HS256/JWT", got.Header)
	}
	if got.Claims["name"] != "John Doe" || got.Claims["sub"] != "1234567890" {
		t.Errorf("claims = %v, want John Doe / 1234567890", got.Claims)
	}
}

func TestDecodePaddedToken(t *testing.T) {
	// Same token with padding restored on the segments that need it.
	padded := pad("eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9") + "." +
		pad("eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ") + ".sig"
	got := Decode(padded)
	if got.Error != "" {
		t.Fatalf("Decode padded: %s", got.Error)
	}
	if got.Claims["name"] != "John Doe" {
		t.Errorf("claims = %v", got.Claims)
	}
}

func TestDecodeRejectsGarbage(t *testing.T) {
	for _, tok := range []string{"", "abc", "a.b", "!!!.@@@.###", "a.b.c.d"} {
		got := Decode(tok)
		if got.Error == "" {
			t.Errorf("Decode(%q) succeeded, want error", tok)
		}
	}
}
