package mcp

// Tests for MCP revision 2026-07-28 ("modern": version and capabilities on
// every request, no initialize) served next to the legacy revisions.
//
// The files in testdata/mcp-2026-07-28/ are the official examples of that
// revision, copied unchanged from
// github.com/modelcontextprotocol/modelcontextprotocol, schema/2026-07-28/examples
// (commit 2bbace5, Apache-2.0 / MIT). They are synthetic: no real data.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/emersonjoe/trilha-spec/spec"
	"github.com/emersonjoe/trilha-spec/task"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "mcp-2026-07-28", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// compact turns a pretty-printed fixture into one stdio line.
func compact(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, b); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("not a JSON object: %s", b)
	}
	return m
}

// weatherServer publishes the tool the official examples call.
func weatherServer() *Server {
	return NewServer("trilha-spec", "test", &Tool{
		Name:        "get_weather",
		Description: "Get current weather information for a location",
		Schema:      json.RawMessage(`{"type":"object","properties":{"location":{"type":"string","description":"City name or zip code"}},"required":["location"]}`),
		Func: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct{ Location string }
			json.Unmarshal(args, &in)
			return "Current weather in " + in.Location + ":\nTemperature: 72°F\nConditions: Partly cloudy", nil
		},
	})
}

const modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

func modernReq(id, method, params string) []byte {
	if params != "" {
		params = "," + params
	}
	return []byte(`{"jsonrpc":"2.0","id":` + id + `,"method":"` + method + `","params":{` + modernMeta + params + `}}`)
}

func errCode(t *testing.T, out []byte) (int, map[string]any) {
	t.Helper()
	var r struct {
		Error *struct {
			Code    int            `json:"code"`
			Message string         `json:"message"`
			Data    map[string]any `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out, &r); err != nil || r.Error == nil {
		t.Fatalf("expected an error response, got %s", out)
	}
	return r.Error.Code, r.Error.Data
}

// server/discover (server/discover.mdx): a fresh server, no initialize, answers
// the shape of the official response.
func TestModernDiscoverFixture(t *testing.T) {
	out := weatherServer().Handle(context.Background(), compact(t, fixture(t, "server-discover-request")))
	got, want := decode(t, out), decode(t, fixture(t, "discover-result-response"))
	if got["id"] != want["id"] || got["jsonrpc"] != "2.0" {
		t.Fatalf("envelope: %s", out)
	}
	res := got["result"].(map[string]any)
	for k := range want["result"].(map[string]any) {
		if _, ok := res[k]; !ok {
			t.Errorf("result lacks %q: %s", k, out)
		}
	}
	if res["resultType"] != "complete" || res["cacheScope"] != "public" {
		t.Errorf("resultType/cacheScope: %s", out)
	}
	if ttl, ok := res["ttlMs"].(float64); !ok || ttl < 0 {
		t.Errorf("ttlMs must be a number >= 0: %s", out)
	}
	vs, _ := json.Marshal(res["supportedVersions"])
	if string(vs) != `["2026-07-28","2025-11-25","2025-06-18","2025-03-26"]` {
		t.Errorf("supportedVersions = %s", vs)
	}
	caps := res["capabilities"].(map[string]any)
	if _, ok := caps["tools"]; !ok || len(caps) != 1 {
		t.Errorf("capabilities = %v, want tools only", caps)
	}
	info := res["_meta"].(map[string]any)["io.modelcontextprotocol/serverInfo"].(map[string]any)
	if info["name"] != "trilha-spec" || info["version"] != "test" {
		t.Errorf("serverInfo = %v", info)
	}
}

// tools/list without initialize: the official request, an answer with the
// fields of the official response (resultType, tools, ttlMs, cacheScope).
func TestModernListToolsFixture(t *testing.T) {
	out := weatherServer().Handle(context.Background(), compact(t, fixture(t, "list-tools-request")))
	got := decode(t, out)
	if got["id"] != "list-tools-example" {
		t.Fatalf("id: %s", out)
	}
	res := got["result"].(map[string]any)
	if res["resultType"] != "complete" || res["cacheScope"] != "public" || res["ttlMs"] == nil {
		t.Fatalf("result: %s", out)
	}
	if _, ok := res["nextCursor"]; ok {
		t.Errorf("one page only, nextCursor must be absent: %s", out)
	}
	tools := res["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "get_weather" {
		t.Fatalf("tools: %s", out)
	}
	want := decode(t, fixture(t, "list-tools-result-response"))["result"].(map[string]any)["tools"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(tools[0].(map[string]any)["inputSchema"], want["inputSchema"]) {
		t.Errorf("inputSchema = %v, want %v", tools[0].(map[string]any)["inputSchema"], want["inputSchema"])
	}
}

// tools/call without initialize: equal to the official response, apart from
// the serverInfo the server SHOULD add in _meta (basic/index, _meta).
func TestModernCallToolFixture(t *testing.T) {
	out := weatherServer().Handle(context.Background(), compact(t, fixture(t, "call-tool-request")))
	got, want := decode(t, out), decode(t, fixture(t, "call-tool-result-response"))
	res := got["result"].(map[string]any)
	meta, _ := res["_meta"].(map[string]any)
	if meta["io.modelcontextprotocol/serverInfo"] == nil {
		t.Errorf("serverInfo missing: %s", out)
	}
	delete(res, "_meta")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %s\nwant %s", out, compact(t, fixture(t, "call-tool-result-response")))
	}
}

// An unknown version answers UnsupportedProtocolVersionError (-32022) with the
// requested version and the supported list (basic/versioning).
func TestModernUnsupportedVersion(t *testing.T) {
	s := weatherServer()
	for _, method := range []string{"server/discover", "tools/list", "tools/call"} {
		req := []byte(`{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01","io.modelcontextprotocol/clientCapabilities":{}},"name":"get_weather"}}`)
		out := s.Handle(context.Background(), req)
		got, want := decode(t, out), decode(t, fixture(t, "unsupported-version"))
		ge, we := got["error"].(map[string]any), want["error"].(map[string]any)
		if got["id"] != want["id"] || ge["code"] != we["code"] || ge["message"] != we["message"] {
			t.Fatalf("%s: got %s", method, out)
		}
		data := ge["data"].(map[string]any)
		if data["requested"] != "1900-01-01" {
			t.Errorf("%s: requested = %v", method, data["requested"])
		}
		sup, _ := json.Marshal(data["supported"])
		if !strings.Contains(string(sup), `"2026-07-28"`) {
			t.Errorf("%s: supported = %s", method, sup)
		}
	}
}

// A request in the new form that lacks a required _meta field, or carries a
// malformed one, is rejected with -32602 (basic/index, per-request fields);
// so is a tools/call outside the CallToolRequest schema (server/tools, Error
// Handling; the official malformed-tool-call example).
func TestModernMalformed(t *testing.T) {
	s := weatherServer()
	cases := map[string]string{
		"discover without _meta":        `{"jsonrpc":"2.0","id":1,"method":"server/discover"}`,
		"discover with empty _meta":     `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{}}}`,
		"version without capabilities":  `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`,
		"capabilities without version":  `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/clientCapabilities":{}}}}`,
		"capabilities not an object":    `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":[]}}}`,
		"version not a string":          `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":20260728,"io.modelcontextprotocol/clientCapabilities":{}}}}`,
		"_meta not an object":           `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":"2026-07-28"}}`,
		"legacy version per request":    `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2025-11-25","io.modelcontextprotocol/clientCapabilities":{}}}}`,
		"call arguments not an object":  string(modernReq("1", "tools/call", `"name":"get_weather","arguments":5`)),
		"call without name":             string(modernReq("1", "tools/call", `"arguments":{}`)),
		"call with an unknown tool":     string(modernReq("1", "tools/call", `"name":"invalid_tool_name"`)),
		"call with params not decoding": `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + modernMeta + `,"name":7}}`,
	}
	for name, req := range cases {
		code, _ := errCode(t, s.Handle(context.Background(), []byte(req)))
		if code != codeInvalidParams {
			t.Errorf("%s: code %d, want -32602", name, code)
		}
	}
	out := s.Handle(context.Background(), modernReq("1", "tools/call", `"name":"get_weather","arguments":5`))
	want := decode(t, fixture(t, "malformed-tool-call"))
	if got := decode(t, out)["error"].(map[string]any); got["message"] != want["message"] {
		t.Errorf("message = %v, want %v", got["message"], want["message"])
	}
}

// 2026-07-28 removes ping (changelog, major 5); the modern path does not know
// it, nor initialize-era methods it never had. Notifications get no answer.
func TestModernRemovedAndUnknownMethods(t *testing.T) {
	s := weatherServer()
	for _, m := range []string{"ping", "logging/setLevel", "prompts/list", "subscriptions/listen"} {
		if code, _ := errCode(t, s.Handle(context.Background(), modernReq("1", m, ""))); code != codeMethodNotFound {
			t.Errorf("%s: code %d, want -32601", m, code)
		}
	}
	if out := s.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{`+modernMeta+`,"requestId":1}}`)); out != nil {
		t.Errorf("notification answered: %s", out)
	}
}

// The stdio binding carries one message per line; a batch is a legacy
// 2025-03-26 feature, so a modern request inside one is refused while the
// legacy items of the same batch are still answered.
func TestModernRequestInBatchRefused(t *testing.T) {
	s := weatherServer()
	out := s.Handle(context.Background(), []byte(`[`+string(modernReq("1", "tools/list", ""))+`,{"jsonrpc":"2.0","id":2,"method":"ping"}]`))
	var rs []response
	if err := json.Unmarshal(out, &rs); err != nil || len(rs) != 2 {
		t.Fatalf("batch: %s", out)
	}
	if rs[0].Error == nil || rs[0].Error.Code != codeInvalidRequest || rs[1].Error != nil {
		t.Fatalf("batch: %s", out)
	}
}

// Dual-era on one process (basic/versioning, "A dual-era server MAY serve both
// eras concurrently"): modern requests before and after a legacy session, and
// the legacy answers keep their exact pre-2026 shape (no resultType, no
// caching hints) so the three older revisions see no change.
func TestDualEraOneProcess(t *testing.T) {
	l, _, err := spec.Init(t.TempDir(), spec.InitOptions{Name: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	st := &task.Store{Layout: l}
	tk, _ := st.Create("One", func(x *task.Task) { x.Acceptance = []string{"ok"} })
	st.Move(tk.ID, task.Ready)
	s := NewServer("trilha-spec", "test", Tools(l, false)...)
	in := strings.Join([]string{
		string(modernReq(`"d"`, "server/discover", "")),
		string(modernReq(`"l"`, "tools/list", "")),
		string(modernReq(`"c"`, "tools/call", `"name":"trilha_next"`)),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"trilha_next"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"ping"}`,
		string(modernReq(`"c2"`, "tools/call", `"name":"trilha_next"`)),
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := s.ServeStdio(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 8 {
		t.Fatalf("%d replies:\n%s", len(lines), out.String())
	}
	for _, i := range []int{1, 2, 7} {
		res := decode(t, []byte(lines[i]))["result"].(map[string]any)
		if res["resultType"] != "complete" {
			t.Errorf("modern reply %d: %s", i, lines[i])
		}
	}
	if !strings.Contains(lines[2], "TASK-001") || !strings.Contains(lines[7], "TASK-001") {
		t.Errorf("modern call: %s / %s", lines[2], lines[7])
	}
	if !strings.Contains(lines[3], `"protocolVersion":"2025-06-18"`) {
		t.Errorf("initialize: %s", lines[3])
	}
	for _, i := range []int{4, 5, 6} {
		for _, k := range []string{"resultType", "ttlMs", "cacheScope", "_meta"} {
			if strings.Contains(lines[i], `"`+k+`"`) {
				t.Errorf("legacy reply %d carries %s: %s", i, k, lines[i])
			}
		}
	}
	if lines[6] != `{"jsonrpc":"2.0","id":4,"result":{}}` {
		t.Errorf("legacy ping: %s", lines[6])
	}
}

// Golden answers recorded from 0.4.1 (before 2026-07-28 existed here): the
// legacy path must keep answering them byte for byte.
func TestLegacyGolden(t *testing.T) {
	s := weatherServer()
	golden := []struct{ req, want string }{
		{`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`,
			`{"jsonrpc":"2.0","id":1,"result":{"capabilities":{"tools":{"listChanged":false}},"protocolVersion":"2025-11-25","serverInfo":{"name":"trilha-spec","version":"test"}}}`},
		{`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
			`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"get_weather","description":"Get current weather information for a location","inputSchema":{"type":"object","properties":{"location":{"type":"string","description":"City name or zip code"}},"required":["location"]}}]}}`},
		{`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_weather","arguments":{"location":"Recife"}}}`,
			`{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"Current weather in Recife:\nTemperature: 72°F\nConditions: Partly cloudy"}]}}`},
		{`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope"}}`,
			`{"jsonrpc":"2.0","id":5,"error":{"code":-32602,"message":"unknown tool: nope"}}`},
		{`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`,
			`{"jsonrpc":"2.0","id":6,"error":{"code":-32601,"message":"method not found: resources/list"}}`},
	}
	for _, g := range golden {
		if got := string(s.Handle(context.Background(), []byte(g.req))); got != g.want {
			t.Errorf("%s\n got  %s\n want %s", g.req, got, g.want)
		}
	}
}
