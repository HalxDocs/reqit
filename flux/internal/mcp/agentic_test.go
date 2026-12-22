package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"flux/internal/collections"
	"flux/internal/models"
	"flux/internal/trust"
)

func toolsList(t *testing.T, srv *Server) []map[string]any {
	t.Helper()
	resp := srv.handleRequest(Request{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "tools/list"})
	if resp.Error != nil {
		t.Fatalf("tools/list error: %+v", resp.Error)
	}
	b, _ := json.Marshal(resp.Result)
	var out struct {
		Tools []map[string]any `json:"tools"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out.Tools
}

func TestToolsListAnnotationsAndDeterminism(t *testing.T) {
	srv := NewServer(t.TempDir())
	RegisterAll(srv)

	first := toolsList(t, srv)
	second := toolsList(t, srv)
	fb, _ := json.Marshal(first)
	sb, _ := json.Marshal(second)
	if string(fb) != string(sb) {
		t.Error("tools/list is not deterministic across calls")
	}
	if len(first) != 27 {
		t.Errorf("tool count = %d, want 27", len(first))
	}

	byName := map[string]map[string]any{}
	for _, tool := range first {
		byName[tool["name"].(string)] = tool
	}
	ann := func(name string) map[string]any {
		a, _ := byName[name]["annotations"].(map[string]any)
		return a
	}
	if ann("delete_request")["destructiveHint"] != true {
		t.Errorf("delete_request must be destructiveHint=true, got %v", ann("delete_request"))
	}
	if ann("list_collections")["readOnlyHint"] != true {
		t.Errorf("list_collections must be readOnlyHint=true, got %v", ann("list_collections"))
	}
	if ann("send_request")["openWorldHint"] != true {
		t.Errorf("send_request must be openWorldHint=true, got %v", ann("send_request"))
	}
	if ann("get_run")["readOnlyHint"] != true {
		t.Errorf("get_run must be readOnlyHint=true, got %v", ann("get_run"))
	}
}

func TestPing(t *testing.T) {
	srv := NewServer(t.TempDir())
	resp := srv.handleRequest(Request{JSONRPC: "2.0", ID: json.RawMessage("9"), Method: "ping"})
	if resp.Error != nil {
		t.Fatalf("ping error: %+v", resp.Error)
	}
}

func seedReceipt(t *testing.T, ws string) string {
	t.Helper()
	store := trust.NewStore(ws)
	r := &trust.Receipt{Kind: "run", Source: "mcp"}
	r.Request.Method = "GET"
	r.Request.URL = "https://api.example.com/x"
	r.Response.StatusCode = 200
	if err := store.Write(r); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func TestReceiptToolsAndStructuredContent(t *testing.T) {
	ws := newWorkspace(t)
	id := seedReceipt(t, ws)

	listOut := call(t, handleListRuns(ws), map[string]any{"limit": 5})
	if !strings.Contains(listOut, id) {
		t.Errorf("list_runs output missing receipt id:\n%s", listOut)
	}

	srv := NewServer(ws)
	RegisterAll(srv)
	params, _ := json.Marshal(map[string]any{
		"name":      "get_run",
		"arguments": map[string]any{"id": id},
	})
	resp := srv.handleRequest(Request{JSONRPC: "2.0", ID: json.RawMessage("2"), Method: "tools/call", Params: params})
	tr, ok := resp.Result.(ToolResult)
	if !ok {
		t.Fatalf("expected ToolResult, got %T (%+v)", resp.Result, resp.Result)
	}
	if tr.IsError {
		t.Fatalf("get_run errored: %+v", tr.Content)
	}
	if tr.StructuredContent == nil {
		t.Error("get_run must populate structuredContent (outputSchema declared)")
	}
	if m, ok := tr.StructuredContent.(map[string]any); !ok || m["id"] != id {
		t.Errorf("structuredContent id = %v, want %s", tr.StructuredContent, id)
	}

	verifyOut := call(t, handleVerifyReceipts(ws), map[string]any{})
	if !strings.Contains(verifyOut, `"ok": true`) {
		t.Errorf("verify_receipts = %s, want ok:true", verifyOut)
	}
}

func TestUpdateRequestAppliesHeaders(t *testing.T) {
	ws := newWorkspace(t)
	coll := seedCollection(t, ws, "hdr")
	store := collections.NewStore(ws)
	if _, err := store.AddRequest(coll.ID, "R", models.RequestPayload{Method: "GET", URL: "https://example.com"}); err != nil {
		t.Fatal(err)
	}
	call(t, handleUpdateRequest(ws), map[string]any{
		"collection": "hdr",
		"request":    "R",
		"headers":    `[{"key":"X-Test","value":"yes","enabled":true}]`,
	})
	// The collections store debounces writes (~200ms), so poll a fresh
	// store until the update lands on disk.
	var got []models.Header
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		all, err := collections.NewStore(ws).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range all {
			for _, r := range c.Requests {
				if r.Name == "R" {
					got = r.Payload.Headers
				}
			}
		}
		if len(got) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(got) != 1 || got[0].Key != "X-Test" || got[0].Value != "yes" {
		t.Errorf("headers after update = %+v, want X-Test: yes (arg was previously dropped)", got)
	}
}
