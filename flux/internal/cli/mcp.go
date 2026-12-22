package cli

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"

	"flux/internal/mcp"
)

func mcpRun(wsDir string, args []string) int {
	// Parse optional flags: --http [--port PORT] [--host HOST]  (default stdio)
	// The HTTP listener binds loopback unless --host says otherwise; every
	// endpoint except /health requires the bearer token from MCPToken().
	httpMode := false
	port := "7247"
	host := "127.0.0.1"
	for i := 0; i < len(args); i++ {
		if args[i] == "--http" {
			httpMode = true
		}
		if (args[i] == "--port" || args[i] == "-p") && i+1 < len(args) {
			port = args[i+1]
		}
		if strings.HasPrefix(args[i], "--port=") {
			port = strings.TrimPrefix(args[i], "--port=")
		}
		if args[i] == "--host" && i+1 < len(args) {
			host = args[i+1]
		}
		if strings.HasPrefix(args[i], "--host=") {
			host = strings.TrimPrefix(args[i], "--host=")
		}
	}

	s := mcp.NewServer(wsDir)
	mcp.RegisterAll(s)

	if httpMode {
		hs := mcp.NewHTTPServer(s)
		addr := net.JoinHostPort(host, port)
		fmt.Fprintf(os.Stderr, "reqit MCP HTTP server listening on http://%s/mcp\n", addr)
		fmt.Fprintf(os.Stderr, "  health: http://%s/health   tools: http://%s/tools\n", addr, addr)
		fmt.Fprintf(os.Stderr, "  auth: Authorization: Bearer %s  (or REQIT_MCP_TOKEN)\n", mcp.MCPToken())
		fmt.Fprintf(os.Stderr, "OpenCode → add to opencode.json: {\"mcp\": {\"reqit\": {\"type\": \"http\", \"url\": \"http://%s/mcp\", \"headers\": {\"Authorization\": \"Bearer <token>\"}}}}\n", addr)
		if err := http.ListenAndServe(addr, hs.Handler()); err != nil {
			fmt.Fprintf(os.Stderr, "MCP HTTP server error: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Fprintln(os.Stderr, "reqit MCP server started (stdio). Waiting for messages...")
	fmt.Fprintln(os.Stderr, "  tip: run with --http to expose HTTP endpoints for OpenCode remote")

	if err := s.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
		return 1
	}
	return 0
}
