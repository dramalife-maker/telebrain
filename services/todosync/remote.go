// Package todosync runs todo sync: the client of the external MCP servers, the sync engine and its background loop.
package todosync

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"telebrain/domain/todosync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// DefaultCallTimeout is how long a call to an external server may take.
const DefaultCallTimeout = 30 * time.Second

const timeoutMessage = "外部 MCP 逾時"

// Remote calls external MCP servers over Streamable HTTP with a Bearer token.
type Remote struct {
	timeout time.Duration
}

var _ todosync.Remote = (*Remote)(nil)

// NewRemote creates the client; a zero timeout is DefaultCallTimeout.
func NewRemote(timeout time.Duration) *Remote {
	if timeout <= 0 {
		timeout = DefaultCallTimeout
	}
	return &Remote{timeout: timeout}
}

// bearerTransport adds the Authorization header of the connector.
type bearerTransport struct {
	token string
	next  http.RoundTripper
}

func (transport bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if transport.token != "" {
		request = request.Clone(request.Context())
		request.Header.Set("Authorization", "Bearer "+transport.token)
	}
	return transport.next.RoundTrip(request)
}

// connect opens a session on the server; the caller closes it.
func (remote *Remote) connect(ctx context.Context, url, token string) (*mcp.ClientSession, error) {
	transport := &mcp.StreamableClientTransport{
		Endpoint:             url,
		HTTPClient:           &http.Client{Transport: bearerTransport{token: token, next: http.DefaultTransport}},
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "telebrain", Version: "1"}, nil)
	return client.Connect(ctx, transport, nil)
}

// failure turns an error into the message shown to the user: no token, and a fixed text for a timeout.
func (remote *Remote) failure(ctx context.Context, err error, token string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return errors.New(timeoutMessage)
	}
	return errors.New(todosync.ScrubSecret(err.Error(), token))
}

// ListTools implements todosync.Remote.
func (remote *Remote) ListTools(ctx context.Context, url, token string) ([]todosync.RemoteTool, error) {
	ctx, cancel := context.WithTimeout(ctx, remote.timeout)
	defer cancel()
	session, err := remote.connect(ctx, url, token)
	if err != nil {
		return nil, remote.failure(ctx, err, token)
	}
	defer func() { _ = session.Close() }()

	var tools []todosync.RemoteTool
	cursor := ""
	for {
		page, err := session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			return nil, remote.failure(ctx, err, token)
		}
		for _, tool := range page.Tools {
			listed := todosync.RemoteTool{Name: tool.Name, InputSchema: tool.InputSchema}
			if tool.Annotations != nil {
				listed.ReadOnlyHint = tool.Annotations.ReadOnlyHint
				listed.DestructiveHint = tool.Annotations.DestructiveHint
			}
			if tool.Description != "" {
				description := tool.Description
				listed.Description = &description
			}
			tools = append(tools, listed)
		}
		if page.NextCursor == "" {
			return tools, nil
		}
		cursor = page.NextCursor
	}
}

// CallTool implements todosync.Remote.
func (remote *Remote) CallTool(ctx context.Context, url, token, name string, arguments map[string]any) (todosync.ToolResult, error) {
	ctx, cancel := context.WithTimeout(ctx, remote.timeout)
	defer cancel()
	session, err := remote.connect(ctx, url, token)
	if err != nil {
		return todosync.ToolResult{}, remote.failure(ctx, err, token)
	}
	defer func() { _ = session.Close() }()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return todosync.ToolResult{}, remote.failure(ctx, err, token)
	}
	var text strings.Builder
	for _, block := range result.Content {
		if part, isText := block.(*mcp.TextContent); isText {
			text.WriteString(part.Text)
		}
	}
	return todosync.ToolResult{
		Text:       todosync.TruncateChars(text.String(), todosync.ResultTextLimit),
		Content:    todosync.TruncateChars(text.String(), todosync.ResultContentLimit),
		Structured: result.StructuredContent, IsError: result.IsError,
	}, nil
}
