package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

type part struct {
	Kind   string `json:"kind"`
	Amount *int   `json:"amount,omitempty"`
}

type Place struct { // embedded
	X int `json:"x,omitempty" jsonschema:"where"`
}

type order struct {
	Place
	Count int             `json:"count" jsonschema:"how many"`
	Sure  bool            `json:"sure,omitempty"`
	Parts []part          `json:"parts,omitempty"`
	More  map[string]part `json:"more,omitempty"`
	Last  *part           `json:"last,omitempty"`
}

func testServer() *Server {
	s := NewServer("test", "7", "play")
	AddTool(s, Tool{Name: "echo", Description: "says it again"}, func(_ context.Context, in order) (order, error) {
		if in.Count == 13 {
			return in, errors.New("no 13")
		}
		return in, nil
	})
	AddTool(s, Tool{Name: "bad"}, func(context.Context, struct{}) (any, error) { return func() {}, nil })
	return s
}

const (
	meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	ping = `{"jsonrpc":"2.0","id":1,"method":"ping"}`
)

func serve(t *testing.T, in string) (out string, err error) {
	t.Helper()
	var b bytes.Buffer
	err = testServer().Serve(context.Background(), strings.NewReader(in), &b)
	return strings.TrimSuffix(b.String(), "\n"), err
}

func same(t *testing.T, name, have, want string) {
	t.Helper()
	var a, b any
	if json.Unmarshal([]byte(have), &a) != nil || json.Unmarshal([]byte(want), &b) != nil || !reflect.DeepEqual(a, b) {
		t.Errorf("%s:\n%s\ninstead of\n%s", name, have, want)
	}
}

func TestMethods(t *testing.T) {
	const about = `"capabilities":{"tools":{}},"instructions":"play"`
	const old = `"serverInfo":{"name":"test","version":"7"}`
	const new = `"resultType":"complete","_meta":{"io.modelcontextprotocol/serverInfo":{"name":"test","version":"7"}}`
	const all = `"supported":["2026-07-28","2025-11-25","2025-06-18","2025-03-26","2024-11-05"]`
	for _, x := range []struct{ method, params, want string }{
		{"ping", `{}`, `"result":{}`},
		{"ping", `{` + meta + `}`, `"error":{"code":-32601,"message":"method not found: \"ping\""}`},
		{"nope", `{}`, `"error":{"code":-32601,"message":"method not found: \"nope\""}`},
		{"initialize", `{"protocolVersion":"2025-06-18"}`, `"result":{"protocolVersion":"2025-06-18",` + about + `,` + old + `}`},
		{"initialize", `{"protocolVersion":"2026-07-28"}`, `"result":{"protocolVersion":"2025-11-25",` + about + `,` + old + `}`},
		{"initialize", `{}`, `"result":{"protocolVersion":"2025-11-25",` + about + `,` + old + `}`},
		{"initialize", `{` + meta + `}`, `"error":{"code":-32601,"message":"method not found: \"initialize\""}`},
		{"server/discover", `{}`, `"error":{"code":-32601,"message":"method not found: \"server/discover\""}`},
		{"server/discover", `{` + meta + `}`, `"result":{"supportedVersions":["2026-07-28","2025-11-25","2025-06-18","2025-03-26","2024-11-05"],"ttlMs":0,"cacheScope":"public",` + about + `,` + new + `}`},
		{"tools/list", `{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01"}}`, `"error":{"code":-32022,"message":"unsupported protocol version","data":{` + all + `,"requested":"2099-01-01"}}`},
		{"tools/list", `{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}`, `"error":{"code":-32602,"message":"missing or invalid _meta field \"io.modelcontextprotocol/clientCapabilities\""}`},
		{"tools/list", `{"cursor":"x"}`, `"error":{"code":-32602,"message":"there is only one page of tools"}`},
		{"tools/call", `{"name":"nope"}`, `"error":{"code":-32602,"message":"unknown tool \"nope\""}`},
		{"tools/call", `{"NAME":"echo"}`, `"error":{"code":-32602,"message":"unknown tool \"\""}`},
		{"tools/call", `{"name":"echo","arguments":{"count":2}}`, `"result":{"content":[{"type":"text","text":"{\"count\":2}"}],"structuredContent":{"count":2}}`},
		{"tools/call", `{"name":"echo","arguments":{"count":2},` + meta + `}`, `"result":{"content":[{"type":"text","text":"{\"count\":2}"}],"structuredContent":{"count":2},` + new + `}`},
		{"tools/call", `{"name":"echo","arguments":{"count":13}}`, `"result":{"content":[{"type":"text","text":"no 13"}],"isError":true}`},
		{"tools/call", `{"name":"bad"}`, `"result":{"content":[{"type":"text","text":"json: unsupported type: func()"}],"isError":true}`},
	} {
		have, err := serve(t, `{"jsonrpc":"2.0","id":"a","method":"`+x.method+`","params":`+x.params+"}\n")
		if err != nil {
			t.Error(x, err)
		}
		same(t, x.method+x.params, have, `{"jsonrpc":"2.0","id":"a",`+x.want+`}`)
	}
}

func TestToolList(t *testing.T) {
	const amount = `{"type":"object","properties":{"kind":{"type":"string"},"amount":{"type":["null","integer"]}},"required":["kind"],"additionalProperties":false}`
	echo := `{"type":"object","properties":{"x":{"type":"integer","description":"where"},"count":{"type":"integer","description":"how many"},"sure":{"type":"boolean"},` +
		`"parts":{"type":["null","array"],"items":` + amount + `},"more":{"type":"object","additionalProperties":` + amount + `},"last":` +
		strings.Replace(amount, `"object"`, `["null","object"]`, 1) + `},"required":["count"],"additionalProperties":false}`
	const hints = `"annotations":{"readOnlyHint":false,"idempotentHint":false}`
	have, err := serve(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "tools", have, `{"jsonrpc":"2.0","id":1,"result":{"tools":[`+
		`{"name":"bad","description":"",`+hints+`,"inputSchema":{"type":"object","additionalProperties":false}},`+
		`{"name":"echo","description":"says it again",`+hints+`,"inputSchema":`+echo+`,"outputSchema":`+echo+`}]}}`)
}

func TestSchemaRefusesType(t *testing.T) {
	for _, v := range []any{1.5, make(chan int), struct{ NoName int }{}, struct{ hidden int }{}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%T has a schema", v)
				}
			}()
			schemaOf(reflect.TypeOf(v))
		}()
	}
	if s := schemaOf(reflect.TypeFor[*[]int]()); !reflect.DeepEqual(s.Type, []string{"null", "array"}) {
		t.Error(s.Type)
	}
}

// Each rule that the arguments of a tool are held to.
func TestArguments(t *testing.T) {
	long := strings.Repeat("ü", 100)
	for in, want := range map[string]string{
		``:                                      `count is missing`,
		`null`:                                  `count is missing`,
		`[]`:                                    `the arguments: array instead of object`,
		`{"count":1,"no":2}`:                    `there is no "no"`,
		`{"COUNT":1}`:                           `count is missing`,
		`{"count":1,"Count":2}`:                 `there is no "Count"`,
		`{"count":"1"}`:                         `count: string instead of integer`,
		`{"count":true}`:                        `count: boolean instead of integer`,
		`{"count":null}`:                        `count: null instead of integer`,
		`{"count":{}}`:                          `count: object instead of integer`,
		`{"count":1.5}`:                         `count: the number 1.5 instead of integer`,
		`{"count":1e30}`:                        `count: the number 1e30 instead of integer`,
		`{"count":1e999999999}`:                 `count: the number 1e999999999 instead of integer`,
		`{"count":9223372036854775808}`:         `count: the number 9223372036854775808 instead of integer`,
		`{"count":1,"sure":0}`:                  `sure: number instead of boolean`,
		`{"count":1,"parts":[{"kind":"a"},{}]}`: `parts[1].kind is missing`,
		`{"count":1,"parts":[{"kind":1}]}`:      `parts[0].kind: number instead of string`,
		`{"count":1,"more":null}`:               `more: null instead of object`,
		`{"count":1,"more":{"a":{"kind":"b","c":1}}}`:   `there is no "more.a.c"`,
		`{"count":1,"` + long + `":1}`:                  `there is no "` + long[:60] + `..."`,
		`{"count":1` + strings.Repeat("0", 100) + `}`:   `count: the number 1` + strings.Repeat("0", 59) + `... instead of integer`,
		`{"count":9223372036854775807}`:                 `{"count":9223372036854775807}`,
		`{"count":1.0,"x":-2e3}`:                        `{"x":-2000,"count":1}`,
		`{"count":1,"parts":null,"last":null}`:          `{"count":1}`,
		`{"count":1,"last":{"kind":"a","amount":null}}`: `{"count":1,"last":{"kind":"a"}}`,
		// the last one counts, and nothing of the first is left in it
		`{"count":1,"last":{"kind":"a","amount":5},"count":2,"last":{"kind":"b"}}`: `{"count":2,"last":{"kind":"b"}}`,
	} {
		s := testServer()
		out := run(context.Background(), s.tools[1], json.RawMessage(in))
		have := out["content"].([]object)[0]["text"].(string)
		if refused := want[0] != '{'; refused {
			want = "wrong arguments: " + want
			if out["isError"] != true || out["structuredContent"] != nil {
				t.Error(in, "is not refused")
			}
		}
		if have != want {
			t.Errorf("%.80s: %q instead of %q", in, have, want)
		}
	}
	if err := testServer().tools[1].InputSchema.read(json.RawMessage(`{`), &order{}); err == nil {
		t.Error("half an object")
	}
}

func TestStream(t *testing.T) {
	const pong = `{"jsonrpc":"2.0","id":1,"result":{}}`
	for in, want := range map[string]string{
		"":                                  "",
		"\n \r\n" + ping + "\r\n" + ping:    pong + "\n" + pong,
		`{"jsonrpc":"2.0","method":"ping"}`: "",
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`: "",
		`{"jsonrpc":"2.0","id":1,"result":{}}`:        "",
		// names count as they are written
		`{"jsonrpc":"2.0","id":1,"method":"ping","Method":"tools/list"}`:                 pong,
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"echo"}}` + "\n" + ping: pong,
	} {
		if have, err := serve(t, in); have != want || err != nil {
			t.Errorf("%q: %q, %v", in, have, err)
		}
	}
	for _, in := range []string{"x", "[" + ping + "]", `{"id":1,"method":"ping"}`, `{"jsonrpc":"1.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":true,"method":"ping"}`, `{"jsonrpc":"2.0","id":{},"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"ping","params":[]}`, `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"_meta":1}}`,
		strings.Repeat("a", maxMessage+1)} {
		if have, err := serve(t, in+"\n"+ping); have != "" || err == nil {
			t.Errorf("%.80q: %q, %v", in, have, err)
		}
	}
	s := testServer()
	r, w := io.Pipe()
	r.Close()
	if err := s.Serve(context.Background(), strings.NewReader(ping), w); !errors.Is(err, io.ErrClosedPipe) {
		t.Error("an answer that cannot be written:", err)
	}
	if err := s.Serve(context.Background(), iotest.ErrReader(io.ErrNoProgress), io.Discard); !errors.Is(err, io.ErrNoProgress) {
		t.Error("a connection that breaks:", err)
	}
}

func TestHTTP(t *testing.T) {
	type head = map[string]string
	now := func(more head) head {
		h := head{"Mcp-Protocol-Version": newest, "Mcp-Method": "tools/call", "Mcp-Name": "echo"}
		for k, v := range more {
			h[k] = v
		}
		return h
	}
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"count":1},` + meta + `}}`
	request := func(method, params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{` + params + `}}`
	}
	for _, x := range []struct {
		name, method, body string
		head               head
		status             int
		want               string // a part of the answer
	}{
		{"ping", "POST", ping, nil, 200, `"result":{}`},
		{"get", "GET", "", nil, 405, ""},
		{"delete", "DELETE", "", nil, 405, ""},
		{"other type", "POST", ping, head{"Content-Type": "text/plain"}, 415, ""},
		{"no type", "POST", ping, head{"Content-Type": ""}, 415, ""},
		{"type with more", "POST", ping, head{"Content-Type": "application/json; charset=utf-8"}, 200, "result"},
		{"empty", "POST", "", nil, 400, ""},
		{"two", "POST", ping + ping, nil, 400, ""},
		{"batch", "POST", "[" + ping + "]", nil, 400, ""},
		{"too long", "POST", ping + strings.Repeat(" ", maxMessage), nil, 413, ""},
		{"notification", "POST", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil, 202, ""},
		{"answer", "POST", `{"jsonrpc":"2.0","id":1,"result":{}}`, nil, 202, ""},
		{"unknown method", "POST", request("nope", ""), nil, 200, "-32601"},
		{"old version", "POST", ping, head{"Mcp-Protocol-Version": "2025-06-18"}, 200, "result"},
		{"unknown version", "POST", ping, head{"Mcp-Protocol-Version": "1999-01-01"}, 400, "-32022"},

		{"new", "POST", call, now(nil), 200, `"structuredContent":{"count":1}`},
		{"name in base64", "POST", call, now(head{"Mcp-Name": "=?base64?ZWNobw==?="}), 200, "structuredContent"},
		{"other name in base64", "POST", call, now(head{"Mcp-Name": "=?base64?YmFk?="}), 400, "-32020"},
		{"no base64", "POST", call, now(head{"Mcp-Name": "=?base64?!?="}), 400, "-32020"},
		{"no version", "POST", call, now(head{"Mcp-Protocol-Version": ""}), 400, "-32020"},
		{"another version", "POST", call, now(head{"Mcp-Protocol-Version": "2025-11-25"}), 400, "-32020"},
		{"no method", "POST", call, now(head{"Mcp-Method": ""}), 400, "-32020"},
		{"another method", "POST", call, now(head{"Mcp-Method": "tools/list"}), 400, "-32020"},
		{"no name", "POST", call, now(head{"Mcp-Name": ""}), 400, "-32020"},
		{"another name", "POST", call, now(head{"Mcp-Name": "bad"}), 400, "-32020"},
		{"no meta", "POST", request("tools/list", ""), now(head{"Mcp-Method": "tools/list"}), 400, "-32602"},
		{"new unknown method", "POST", request("nope", meta), now(head{"Mcp-Method": "nope"}), 404, "-32601"},
		{"new unknown tool", "POST", request("tools/call", `"name":"nope",`+meta), now(head{"Mcp-Name": "nope"}), 400, "-32602"},
	} {
		r := httptest.NewRequest(x.method, "/mcp", strings.NewReader(x.body))
		r.Header.Set("Content-Type", "application/json")
		for k, v := range x.head {
			r.Header.Set(k, v)
			if v == "" {
				r.Header.Del(k)
			}
		}
		w := httptest.NewRecorder()
		testServer().ServeHTTP(w, r)
		if w.Code != x.status || !strings.Contains(w.Body.String(), x.want) || w.Code == 202 && w.Body.Len() != 0 {
			t.Errorf("%s: %d %s", x.name, w.Code, w.Body)
		}
		if x.want != "" && w.Header().Get("Content-Type") != "application/json" {
			t.Error(x.name, w.Header())
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/mcp", iotest.ErrReader(io.ErrUnexpectedEOF))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	if testServer().ServeHTTP(w, r); w.Code != 400 {
		t.Error("a request that breaks off:", w.Code)
	}
}

// Whatever comes, the answer is JSON on one line and the server does not panic.
func FuzzServe(f *testing.F) {
	for _, params := range []string{`{}`, `{` + meta + `}`, `{"name":"echo","arguments":{"count":1,"parts":[{"kind":"a"}],"more":{"a":{"kind":"b"}}}}`} {
		for _, method := range []string{"initialize", "tools/list", "tools/call", "server/discover"} {
			f.Add(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params))
		}
	}
	f.Fuzz(func(t *testing.T, in string) {
		var out bytes.Buffer
		testServer().Serve(context.Background(), strings.NewReader(in), &out)
		for line := range strings.Lines(out.String()) {
			if !json.Valid([]byte(line)) {
				t.Errorf("%q gives %q", in, line)
			}
		}
	})
}
