package mcp

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"telebrain/domain/mcpclient"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// recordedNameRunes is the longest tool name kept of a call: the name comes from the client.
const recordedNameRunes = 100

// auditCalls records every tools/call of client: the tool name and the outcome, never arguments or results. A record
// that cannot be stored does not change the answer.
func auditCalls(clients mcpclient.Repository, client mcpclient.Client, offered func(string) bool, now func() time.Time) sdkmcp.Middleware {
	return func(next sdkmcp.MethodHandler) sdkmcp.MethodHandler {
		return func(ctx context.Context, method string, request sdkmcp.Request) (sdkmcp.Result, error) {
			if method != "tools/call" {
				return next(ctx, method, request)
			}
			name := ""
			if params, ok := request.GetParams().(*sdkmcp.CallToolParamsRaw); ok && params != nil {
				name = params.Name
			}
			started := now()
			result, err := next(ctx, method, request)

			outcome := mcpclient.OutcomeOK
			answer, _ := result.(*sdkmcp.CallToolResult)
			switch {
			case !offered(name):
				outcome = mcpclient.OutcomeDenied
			case err != nil:
				outcome = mcpclient.OutcomeProtocolError
			case answer != nil && answer.IsError:
				outcome = mcpclient.OutcomeToolError
			}
			runes := []rune(cmp.Or(name, "(unnamed)"))
			recorded := string(runes[:min(len(runes), recordedNameRunes)])
			call := mcpclient.Call{ClientID: client.ID, Tool: recorded, Outcome: outcome, Duration: now().Sub(started), At: started}
			if recordErr := clients.RecordCall(context.WithoutCancel(ctx), call); recordErr != nil {
				slog.WarnContext(ctx, "could not record an external mcp call", "client", client.Name, "error", recordErr)
			}
			slog.InfoContext(ctx, "external mcp tool call", "client", client.Name, "tool", recorded, "outcome", outcome)
			return result, err
		}
	}
}
