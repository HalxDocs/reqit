package mcp

import (
	"encoding/json"
	"fmt"

	"flux/internal/trust"
)

// Run-receipt tools: expose the hash-chained, redacted execution history
// (`reqit runs list|show|verify`) over MCP so an agent can prove what ran,
// inspect a past execution, and verify the chain — using the same
// internal/trust store the CLI and GUI use. Receipts are redacted and
// body-free by construction, so returning them verbatim is safe.

func handleListRuns(wsDir string) ToolHandler {
	return func(args json.RawMessage) (string, error) {
		var p struct {
			Limit int `json:"limit"`
		}
		_ = json.Unmarshal(args, &p)
		limit := p.Limit
		if limit <= 0 {
			limit = 20
		}
		if limit > 100 {
			limit = 100
		}
		receipts, err := trust.NewStore(wsDir).List(limit)
		if err != nil {
			return "", err
		}
		if receipts == nil {
			receipts = []trust.Receipt{}
		}
		b, err := json.MarshalIndent(receipts, "", "  ")
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
}

func handleGetRun(wsDir string) ToolHandler {
	return func(args json.RawMessage) (string, error) {
		var p struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(args, &p); err != nil {
			return "", err
		}
		if p.ID == "" {
			return "", fmt.Errorf("id is required (full receipt id or unique prefix)")
		}
		r, err := trust.NewStore(wsDir).Get(p.ID)
		if err != nil {
			return "", err
		}
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
}

func handleVerifyReceipts(wsDir string) ToolHandler {
	return func(args json.RawMessage) (string, error) {
		report, err := trust.NewStore(wsDir).VerifyChainReport()
		out := map[string]any{
			"checked":  report.Checked,
			"signed":   report.Signed,
			"unsigned": report.Unsigned,
			"ok":       err == nil,
		}
		if err != nil {
			out["error"] = err.Error()
			b, _ := json.MarshalIndent(out, "", "  ")
			return string(b), fmt.Errorf("receipt chain verification failed: %w", err)
		}
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
}
