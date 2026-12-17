package mcp

// The 2026-07-28 ("modern") path. Sections cited are those of
// https://modelcontextprotocol.io/specification/2026-07-28.

import (
	"bytes"
	"context"
	"encoding/json"
)

const (
	metaVersion = "io.modelcontextprotocol/protocolVersion"
	metaCaps    = "io.modelcontextprotocol/clientCapabilities"
	metaServer  = "io.modelcontextprotocol/serverInfo"

	// cacheTTLms is the caching hint on server/discover and tools/list
	// (server/utilities/caching: MUST, >= 0). The tool set is fixed for the
	// life of the process, so an hour is safe; nothing user-specific is in
	// it, hence cacheScope "public".
	cacheTTLms = 3600000
)

// allVersions is what server/discover and UnsupportedProtocolVersionError
// advertise: the modern revisions, then the legacy ones reached with
// initialize, newest first.
func allVersions() []string {
	return append(append([]string{}, ModernVersions...), SupportedVersions...)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// isModern tells a request of the new era: server/discover (which only
// exists there) or any request whose _meta carries one of the per-request
// protocol fields (basic/versioning, "A dual-era server selects its behavior
// from how the client opens").
func isModern(req request) bool {
	if req.Method == "server/discover" {
		return true
	}
	var p struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if json.Unmarshal(req.Params, &p) != nil {
		return false
	}
	_, v := p.Meta[metaVersion]
	_, c := p.Meta[metaCaps]
	return v || c
}

// handleModern answers one request of the new era; notifications (such as
// notifications/cancelled) never reach it, handle drops them first, and
// requests run to completion in arrival order.
func (s *Server) handleModern(ctx context.Context, req request, batched bool) []byte {
	fail := func(code int, msg string, data any) []byte {
		return mustJSON(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: code, Message: msg, Data: data}})
	}
	if batched {
		// stdio: "Each message is a single JSON-RPC request, notification,
		// or response"; batches belong to 2025-03-26 only.
		return fail(codeInvalidRequest, "invalid request: a 2026-07-28 request must not be part of a batch", nil)
	}
	var p struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if json.Unmarshal(req.Params, &p) != nil || p.Meta[metaVersion] == nil {
		return fail(codeInvalidParams, "invalid params: _meta must carry "+metaVersion, nil)
	}
	var version string
	if json.Unmarshal(p.Meta[metaVersion], &version) != nil || version == "" {
		return fail(codeInvalidParams, "invalid params: "+metaVersion+" must be a string", nil)
	}
	if !contains(ModernVersions, version) {
		if contains(SupportedVersions, version) {
			return fail(codeInvalidParams, "invalid params: protocol version "+version+" is negotiated with initialize, not per request", nil)
		}
		return fail(codeUnsupportedVersion, "Unsupported protocol version", map[string]any{
			"supported": allVersions(),
			"requested": version,
		})
	}
	if caps := bytes.TrimSpace(p.Meta[metaCaps]); len(caps) == 0 || caps[0] != '{' {
		return fail(codeInvalidParams, "invalid params: _meta must carry "+metaCaps+" (an object)", nil)
	}
	reply := func(result map[string]any) []byte {
		result["resultType"] = "complete"
		result["_meta"] = map[string]any{metaServer: map[string]string{"name": s.name, "version": s.version}}
		b, err := json.Marshal(result)
		if err != nil {
			return fail(codeInternal, err.Error(), nil)
		}
		return mustJSON(response{JSONRPC: "2.0", ID: req.ID, Result: b})
	}
	switch req.Method {
	case "server/discover":
		return reply(map[string]any{
			"supportedVersions": allVersions(),
			"capabilities":      map[string]any{"tools": map[string]any{}},
			"ttlMs":             cacheTTLms,
			"cacheScope":        "public",
		})
	case "tools/list":
		return reply(map[string]any{"tools": s.toolInfos(), "ttlMs": cacheTTLms, "cacheScope": "public"})
	case "tools/call":
		var c struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(req.Params, &c) != nil {
			return fail(codeInvalidParams, "Invalid params for tools/call", nil)
		}
		if c.Name == "" {
			return fail(codeInvalidParams, "Invalid params for tools/call: 'name' is required", nil)
		}
		args := bytes.TrimSpace(c.Arguments)
		if len(args) == 0 || string(args) == "null" {
			args = []byte("{}")
		}
		if args[0] != '{' {
			return fail(codeInvalidParams, "Invalid params for tools/call: 'arguments' must be an object", nil)
		}
		t, ok := s.byName[c.Name]
		if !ok {
			return fail(codeInvalidParams, "Unknown tool: "+c.Name, nil)
		}
		out, err := safeCall(ctx, t, args)
		if err != nil {
			return reply(map[string]any{"content": []Content{{Type: "text", Text: err.Error()}}, "isError": true})
		}
		return reply(map[string]any{"content": []Content{{Type: "text", Text: out}}, "isError": false})
	default:
		// ping and logging/setLevel are removed in 2026-07-28 (changelog,
		// major 5); resources, prompts and subscriptions are not offered.
		return fail(codeMethodNotFound, "method not found: "+req.Method, nil)
	}
}
