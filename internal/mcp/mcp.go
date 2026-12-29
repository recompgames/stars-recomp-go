// Package mcp is a server of the Model Context Protocol that offers tools and nothing else, over lines of text or over
// HTTP. It knows the versions that begin with a handshake and that of 2026-07-28, where each request stands alone.
//
// Left out, because the game does not need it: batches (only the version 2025-03-26 has them), streams of events,
// notifications of the server, and stopping a tool that a client over standard input has cancelled. Requests of that
// connection are answered one after the other.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"
)

const (
	newest   = "2026-07-28" // without a handshake
	fallback = "2025-11-25" // for a handshake that asks for a version which is not here

	maxMessage = 4 << 20

	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServer       = "io.modelcontextprotocol/serverInfo"
)

var versions = []string{newest, fallback, "2025-06-18", "2025-03-26", "2024-11-05"}

// Codes of errors.
const (
	badRequest     = -32600
	noMethod       = -32601
	badParams      = -32602
	headerMismatch = -32020
	badVersion     = -32022
)

type object = map[string]any

// Annotations tell a client how careful it has to be with a tool. A nil means yes.
type Annotations struct {
	ReadOnly    bool  `json:"readOnlyHint"`
	Destructive *bool `json:"destructiveHint,omitempty"`
	Idempotent  bool  `json:"idempotentHint"`
	OpenWorld   *bool `json:"openWorldHint,omitempty"`
}

// Tool is what a client is told about a tool. AddTool makes the schemas.
type Tool struct {
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Annotations  Annotations `json:"annotations"`
	InputSchema  *schema     `json:"inputSchema"`
	OutputSchema *schema     `json:"outputSchema,omitempty"`

	call func(ctx context.Context, arguments json.RawMessage) (any, error)
}

// Server has the tools. Add all of them before it is used.
type Server struct {
	name, version, instructions string
	tools                       []*Tool // by name
}

func NewServer(name, version, instructions string) *Server {
	return &Server{name: name, version: version, instructions: instructions}
}

// AddTool registers a tool. In is a struct whose JSON fields are the arguments; the tag jsonschema describes a field, and
// one without omitempty is required. The tool runs only with arguments that fit. Out is described too, unless it is an
// interface. An error of do is an answer for the model, marked as an error.
func AddTool[In, Out any](s *Server, tool Tool, do func(context.Context, In) (Out, error)) {
	tool.InputSchema = schemaOf(reflect.TypeFor[In]())
	if out := reflect.TypeFor[Out](); out.Kind() != reflect.Interface {
		tool.OutputSchema = schemaOf(out)
	}
	tool.call = func(ctx context.Context, arguments json.RawMessage) (any, error) {
		var in In
		if err := tool.InputSchema.read(arguments, &in); err != nil {
			return nil, fmt.Errorf("wrong arguments: %w", err)
		}
		return do(ctx, in)
	}
	at, _ := slices.BinarySearchFunc(s.tools, tool.Name, byName)
	s.tools = slices.Insert(s.tools, at, &tool)
}

func byName(t *Tool, name string) int { return strings.Compare(t.Name, name) }

// failure is an error of the protocol, not of a tool.
type failure struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func fail(code int, format string, a ...any) *failure {
	return &failure{Code: code, Message: fmt.Sprintf(format, a...)}
}

type answer struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  object          `json:"result,omitzero"`
	Error   *failure        `json:"error,omitempty"`
}

// json cannot fail: what is raw in an answer has been read or written as JSON before.
func (a answer) json() []byte {
	data, _ := json.Marshal(a)
	return data
}

// message is a request, or without id a notification. An answer of a client has no method.
type message struct {
	id     json.RawMessage
	method string
	params map[string]json.RawMessage
	meta   map[string]json.RawMessage
}

// parse takes the names exactly as they are written, unlike the fields of a struct: a message must not mean something
// else here than for a program that has looked at it before.
func parse(data []byte) (m message, err error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return m, err
	}
	if text(fields["jsonrpc"]) != "2.0" {
		return m, errors.New("this is not a message of JSON-RPC 2.0")
	}
	if id := fields["id"]; len(id) > 0 && string(id) != "null" {
		if !strings.ContainsRune(`"-0123456789`, rune(id[0])) {
			return m, errors.New("the id is neither a text nor a number")
		}
		m.id = id
	}
	m.method = text(fields["method"])
	if p := fields["params"]; p != nil {
		if err := json.Unmarshal(p, &m.params); err != nil {
			return m, fmt.Errorf("params: %w", err)
		}
	}
	if p := m.params["_meta"]; p != nil {
		if err := json.Unmarshal(p, &m.meta); err != nil {
			return m, fmt.Errorf("_meta: %w", err)
		}
	}
	return m, nil
}

// text is empty for everything else.
func text(raw json.RawMessage) (s string) {
	json.Unmarshal(raw, &s)
	return s
}

// modern tells whether a request stands alone, as since 2026-07-28.
func (m *message) modern() bool { return m.meta[metaVersion] != nil }

func (s *Server) answer(ctx context.Context, m *message) answer {
	a := answer{Version: "2.0", ID: m.id}
	if m.modern() {
		if v := text(m.meta[metaVersion]); v != newest {
			a.Error = fail(badVersion, "unsupported protocol version")
			a.Error.Data = object{"supported": versions, "requested": v}
			return a
		}
		var capabilities map[string]json.RawMessage
		if json.Unmarshal(m.meta[metaCapabilities], &capabilities); capabilities == nil {
			a.Error = fail(badParams, "missing or invalid _meta field %q", metaCapabilities)
			return a
		}
	}
	if a.Result, a.Error = s.do(ctx, m); a.Result != nil && m.modern() {
		a.Result["resultType"] = "complete"
		a.Result["_meta"] = object{metaServer: s.info()}
		if m.method != "tools/call" {
			a.Result["ttlMs"], a.Result["cacheScope"] = 0, "public"
		}
	}
	return a
}

func (s *Server) info() object { return object{"name": s.name, "version": s.version} }

func (s *Server) do(ctx context.Context, m *message) (object, *failure) {
	about := object{"capabilities": object{"tools": object{}}, "instructions": s.instructions}
	switch {
	case m.method == "server/discover" && m.modern():
		about["supportedVersions"] = versions
		return about, nil
	case m.method == "initialize" && !m.modern():
		about["serverInfo"] = s.info()
		about["protocolVersion"] = fallback
		if v := text(m.params["protocolVersion"]); v != newest && slices.Contains(versions, v) {
			about["protocolVersion"] = v
		}
		return about, nil
	case m.method == "ping" && !m.modern():
		return object{}, nil
	case m.method == "tools/list":
		if m.params["cursor"] != nil {
			return nil, fail(badParams, "there is only one page of tools")
		}
		return object{"tools": s.tools}, nil
	case m.method == "tools/call":
		name := text(m.params["name"])
		at, found := slices.BinarySearchFunc(s.tools, name, byName)
		if !found {
			return nil, fail(badParams, "unknown tool %q", name)
		}
		return run(ctx, s.tools[at], m.params["arguments"]), nil
	}
	return nil, fail(noMethod, "method not found: %q", m.method)
}

func run(ctx context.Context, t *Tool, arguments json.RawMessage) object {
	content := func(s string) []object { return []object{{"type": "text", "text": s}} }
	out, err := t.call(ctx, arguments)
	var data []byte
	if err == nil {
		data, err = json.Marshal(out)
	}
	if err != nil {
		return object{"content": content(err.Error()), "isError": true}
	}
	return object{"content": content(string(data)), "structuredContent": json.RawMessage(data)}
}

// Serve answers the messages of one client, each of which is a line, until r ends. A line that is no message ends it with
// an error.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, maxMessage)
	for lines.Scan() {
		if len(bytes.TrimSpace(lines.Bytes())) == 0 {
			continue
		}
		m, err := parse(lines.Bytes())
		if err != nil {
			return err
		}
		if m.id == nil || m.method == "" {
			continue
		}
		if _, err := w.Write(append(s.answer(ctx, &m).json(), '\n')); err != nil {
			return err
		}
	}
	return lines.Err()
}

// ServeHTTP answers one message. Who may send one has to be checked before.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "only POST", http.StatusMethodNotAllowed)
		return
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		http.Error(w, "the Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMessage))
	if err != nil {
		status := http.StatusBadRequest
		if tooLong := (*http.MaxBytesError)(nil); errors.As(err, &tooLong) {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, "the request cannot be read", status)
		return
	}
	m, err := parse(data)
	if err != nil {
		http.Error(w, "this is not a message: "+err.Error(), http.StatusBadRequest)
		return
	}
	if m.id == nil || m.method == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	a := answer{Version: "2.0", ID: m.id}
	if a.Error = headers(r.Header, &m); a.Error == nil {
		a = s.answer(r.Context(), &m)
	}
	status := http.StatusOK
	switch version := r.Header.Get("Mcp-Protocol-Version"); {
	case a.Error == nil:
	case a.Error.Code == headerMismatch, a.Error.Code == badVersion:
		status = http.StatusBadRequest
	case !m.modern() && version != newest: // where an error is an answer like any other
	case a.Error.Code == noMethod:
		status = http.StatusNotFound
	default:
		status = http.StatusBadRequest
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(a.json())
}

// headers compares what the headers repeat with the message. Before 2026-07-28 there was only the version, and before
// 2025-06-18 not even that.
func headers(h http.Header, m *message) *failure {
	version := h.Get("Mcp-Protocol-Version")
	if version != "" && !slices.Contains(versions, version) {
		f := fail(badVersion, "unsupported protocol version")
		f.Data = object{"supported": versions, "requested": version}
		return f
	}
	if !m.modern() {
		if version == newest {
			return fail(badParams, "missing or invalid _meta field %q", metaVersion)
		}
		return nil
	}
	pairs := [][2]string{{"Mcp-Protocol-Version", text(m.meta[metaVersion])}, {"Mcp-Method", m.method}}
	if m.method == "tools/call" {
		pairs = append(pairs, [2]string{"Mcp-Name", text(m.params["name"])})
	}
	for _, p := range pairs {
		have := h.Get(p[0])
		if code, ok := strings.CutPrefix(have, "=?base64?"); ok && strings.HasSuffix(code, "?=") {
			plain, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(code, "?="))
			if err != nil {
				return fail(headerMismatch, "the header %s is not base64", p[0])
			}
			have = string(plain)
		}
		if have == "" || have != p[1] {
			return fail(headerMismatch, "the header %s is missing or differs from the message", p[0])
		}
	}
	return nil
}
