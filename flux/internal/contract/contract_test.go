package contract

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const specJSON = `{
  "openapi": "3.0.3",
  "info": {"title": "t", "version": "1"},
  "paths": {
    "/users": {
      "get": {
        "responses": {
          "200": {
            "description": "ok",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object",
                  "required": ["id"],
                  "properties": {"id": {"type": "integer"}}
                }
              }
            }
          }
        }
      }
    }
  }
}`

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData([]byte(specJSON))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestValidateRejectsMalformedJSONBody(t *testing.T) {
	res := Validate(loadSpec(t), "GET", "https://api.example.com/users", 200, []byte("<html>oops</html>"))
	if res.Valid {
		t.Fatalf("malformed JSON passed validation: %+v", res)
	}
	found := false
	for _, e := range res.Errors {
		if e.Layer == "body" && strings.Contains(e.Message, "not valid JSON") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a body 'not valid JSON' error, got %+v", res.Errors)
	}
}

func TestValidateAcceptsConformingJSON(t *testing.T) {
	res := Validate(loadSpec(t), "GET", "https://api.example.com/users", 200, []byte(`{"id": 7}`))
	if !res.Valid {
		t.Errorf("conforming body rejected: %+v", res.Errors)
	}
}

func TestValidateStillRejectsSchemaViolations(t *testing.T) {
	res := Validate(loadSpec(t), "GET", "https://api.example.com/users", 200, []byte(`{"id": "seven"}`))
	if res.Valid {
		t.Fatal("schema-violating body passed")
	}
}
