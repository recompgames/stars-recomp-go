// Package mcptest is a client of the Model Context Protocol for tests.
package mcptest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
)

// Client is connected to a server. Its methods can be used at the same time.
type Client struct {
	Version, Instructions string // of the server

	send  func([]byte) ([]byte, error)
	close func() error
}

// Tool is what the server tells about a tool.
type Tool struct {
	Name, Description string
	Annotations       struct {
		ReadOnlyHint                   bool
		DestructiveHint, OpenWorldHint *bool
	}
	InputSchema, OutputSchema map[string]any
}

// Result is the answer of a tool.
type Result struct {
	Content           []struct{ Text string } `json:"content"`
	IsError           bool                    `json:"isError,omitempty"`
	StructuredContent json.RawMessage         `json:"structuredContent,omitempty"`
}

// Stream connects to a server that reads what is written to w. Close closes w.
func Stream(r io.Reader, w io.WriteCloser) (*Client, error) {
	var mu sync.Mutex
	from := bufio.NewReader(r)
	return start(&Client{close: w.Close, send: func(data []byte) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		if _, err := w.Write(append(data, '\n')); err != nil {
			return nil, err
		}
		return from.ReadBytes('\n')
	}})
}

// HTTP connects to a server that wants a token.
func HTTP(url, token string) (*Client, error) {
	return start(&Client{close: func() error { return nil }, send: func(data []byte) ([]byte, error) {
		r, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer "+token)
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			return nil, err
		}
		defer a.Body.Close()
		if a.StatusCode != http.StatusOK {
			return nil, errors.New(a.Status)
		}
		return io.ReadAll(a.Body)
	}})
}

func start(c *Client) (*Client, error) {
	var have struct {
		ServerInfo   struct{ Version string }
		Instructions string
	}
	err := c.ask("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "1"}}, &have)
	c.Version, c.Instructions = have.ServerInfo.Version, have.Instructions
	return c, err
}

func (c *Client) ask(method string, params, into any) error {
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	if data, err = c.send(data); err != nil {
		return err
	}
	var a struct {
		Result json.RawMessage
		Error  *struct{ Message string }
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return fmt.Errorf("%q: %w", data, err)
	}
	if a.Error != nil {
		return errors.New(a.Error.Message)
	}
	return json.Unmarshal(a.Result, into)
}

// Text is the answer as the model sees it.
func (r *Result) Text() string { return r.Content[0].Text }

// Tools asks what tools there are.
func (c *Client) Tools() ([]Tool, error) {
	var have struct{ Tools []Tool }
	err := c.ask("tools/list", map[string]any{}, &have)
	return have.Tools, err
}

// Call uses a tool. That the tool refuses is not an error here.
func (c *Client) Call(tool string, arguments map[string]any) (*Result, error) {
	var have Result
	err := c.ask("tools/call", map[string]any{"name": tool, "arguments": arguments}, &have)
	return &have, err
}

// Close ends the connection.
func (c *Client) Close() error { return c.close() }
