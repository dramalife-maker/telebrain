// Package mcpclient is a minimal MCP Streamable HTTP client.
package mcpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync/atomic"

	"telebrain/contract-tests/internal/sse"
)

const maxErrorBodyBytes = 4096

// Client talks to one MCP endpoint; Headers carry the bearer token.
type Client struct {
	URL     string
	Headers map[string]string
	HTTP    *http.Client

	sessionID string
	nextID    atomic.Int64
}

// Result is the outcome of a tools/call.
type Result struct {
	Text    string
	IsError bool
}

func (client *Client) httpClient() *http.Client {
	if client.HTTP != nil {
		return client.HTTP
	}
	return http.DefaultClient
}

// Initialize performs the initialize handshake and sends the initialized notification.
func (client *Client) Initialize(ctx context.Context) error {
	_, err := client.call(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "contract-tests", "version": "0"},
	})
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	return client.notify(ctx, "notifications/initialized")
}

// CallTool invokes a tool; the session must be initialized.
func (client *Client) CallTool(ctx context.Context, name string, arguments map[string]any) (Result, error) {
	raw, err := client.call(ctx, "tools/call", map[string]any{"name": name, "arguments": arguments})
	if err != nil {
		return Result{}, fmt.Errorf("call tool %q: %w", name, err)
	}
	var decoded struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Result{}, fmt.Errorf("decode tools/call result: %w", err)
	}
	var texts []string
	for _, block := range decoded.Content {
		if block.Type == "text" {
			texts = append(texts, block.Text)
		}
	}
	return Result{Text: strings.Join(texts, "\n"), IsError: decoded.IsError}, nil
}

// ListTools returns the names of the tools the server exposes.
func (client *Client) ListTools(ctx context.Context) ([]string, error) {
	raw, err := client.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, fmt.Errorf("list tools: %w", err)
	}
	var decoded struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("decode tools/list result: %w", err)
	}
	names := make([]string, 0, len(decoded.Tools))
	for _, tool := range decoded.Tools {
		names = append(names, tool.Name)
	}
	return names, nil
}

func (client *Client) newRequest(ctx context.Context, payload any) (*http.Request, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.URL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	for name, value := range client.Headers {
		request.Header.Set(name, value)
	}
	if client.sessionID != "" {
		request.Header.Set("Mcp-Session-Id", client.sessionID)
	}
	return request, nil
}

func (client *Client) notify(ctx context.Context, method string) error {
	request, err := client.newRequest(ctx, map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	response, err := client.httpClient().Do(request)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("%s: HTTP %d", method, response.StatusCode)
	}
	return nil
}

// call 送出一個 JSON-RPC 請求，從 JSON 或 SSE 回應取出對應 id 的 result。
func (client *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	// 1. 組請求並送出
	requestID := client.nextID.Add(1)
	request, err := client.newRequest(ctx, map[string]any{
		"jsonrpc": "2.0", "id": requestID, "method": method, "params": params,
	})
	if err != nil {
		return nil, err
	}
	response, err := client.httpClient().Do(request)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBodyBytes))
		return nil, fmt.Errorf("%s: HTTP %d: %s", method, response.StatusCode, strings.TrimSpace(string(body)))
	}

	// 2. 記下伺服器配發的 session id
	if sessionID := response.Header.Get("Mcp-Session-Id"); sessionID != "" {
		client.sessionID = sessionID
	}

	// 3. 依 Content-Type 讀 JSON 或 SSE，取出對應 id 的訊息
	var result json.RawMessage
	var rpcError error
	pickMessage := func(data []byte) bool {
		var message struct {
			ID     *int64          `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &message) != nil || message.ID == nil || *message.ID != requestID {
			return true
		}
		if message.Error != nil {
			rpcError = fmt.Errorf("%s: rpc error %d: %s", method, message.Error.Code, message.Error.Message)
		} else {
			result = message.Result
		}
		return false
	}
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if mediaType == "text/event-stream" {
		if err := sse.Read(response.Body, func(event sse.Event) bool { return pickMessage([]byte(event.Data)) }); err != nil {
			return nil, fmt.Errorf("%s: %w", method, err)
		}
	} else {
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return nil, fmt.Errorf("%s: read body: %w", method, err)
		}
		pickMessage(body)
	}

	// 4. 回傳 result 或 RPC 錯誤
	if rpcError != nil {
		return nil, rpcError
	}
	if result == nil {
		return nil, fmt.Errorf("%s: no response for request %d", method, requestID)
	}
	return result, nil
}
