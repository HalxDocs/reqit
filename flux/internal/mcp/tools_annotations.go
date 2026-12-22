package mcp

import "encoding/json"

// Per-tool behavior hints (MCP 2025-06-18 annotations). Clients use these to
// auto-approve safe calls and prompt on destructive/open-world ones — the
// same distinction Agent Lens R5 checks in users' collections, applied to
// reqit's own surface. Keyed by tool name; applied in RegisterAll.
var toolAnnotations = map[string]*ToolAnnotations{
	// Read-only, workspace-local.
	"list_collections":       {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"get_collection":         {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"get_request":            {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"list_environments":      {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"get_environment":        {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"diff_collection":        {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"get_collection_history": {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"blame_request":          {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"get_project_root":       {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"list_workspaces":        {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"opencode_ping":          {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"event_inspector_list":   {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"event_inspector_get":    {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"list_runs":              {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"get_run":                {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"verify_receipts":        {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},

	// Read-only but reaches the outside world (network/provider).
	"oauth_discover":          {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(true)},
	"oauth_diagnose_loopback": {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"diagnose_response":       {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(true)},
	"generate_assertions":     {ReadOnlyHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(true)},

	// Mutations of the local workspace.
	"create_request":     {ReadOnlyHint: boolp(false), DestructiveHint: boolp(false), IdempotentHint: boolp(false), OpenWorldHint: boolp(false)},
	"update_request":     {ReadOnlyHint: boolp(false), DestructiveHint: boolp(false), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"delete_request":     {ReadOnlyHint: boolp(false), DestructiveHint: boolp(true), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"set_variable":       {ReadOnlyHint: boolp(false), DestructiveHint: boolp(false), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},
	"switch_environment": {ReadOnlyHint: boolp(false), DestructiveHint: boolp(false), IdempotentHint: boolp(true), OpenWorldHint: boolp(false)},

	// Executes requests against arbitrary (remote) systems.
	"send_request":   {ReadOnlyHint: boolp(false), DestructiveHint: boolp(false), IdempotentHint: boolp(false), OpenWorldHint: boolp(true)},
	"run_collection": {ReadOnlyHint: boolp(false), DestructiveHint: boolp(false), IdempotentHint: boolp(false), OpenWorldHint: boolp(true)},
}

const (
	outputSchemaObject = `{"type":"object","additionalProperties":true}`
	outputSchemaArray  = `{"type":"array","items":{}}`
)

// Tools whose handlers return a JSON document; these declare an
// outputSchema so handleToolsCall can also populate structuredContent.
var toolOutputSchemas = map[string]json.RawMessage{
	"get_collection":  json.RawMessage(outputSchemaObject),
	"get_environment": json.RawMessage(outputSchemaObject),
	"get_request":     json.RawMessage(outputSchemaObject),
	"oauth_discover":  json.RawMessage(outputSchemaObject),
	"list_runs":       json.RawMessage(outputSchemaArray),
	"get_run":         json.RawMessage(outputSchemaObject),
	"verify_receipts": json.RawMessage(outputSchemaObject),
}
