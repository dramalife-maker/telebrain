package inbox

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	todocommand "telebrain/application/todo/command"
	tododto "telebrain/application/todo/dto"
	"telebrain/domain/agent"
	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
)

// MytodoSink adds a candidate to the built-in todos; the reference it returns is the number of the todo. A message that
// already has a todo gets that todo again, so a retry after an add that did not finish creates no second one.
type MytodoSink struct {
	create *todocommand.CreateTodo
	finder domain.TodoFinder
}

var _ domain.TodoSink = (*MytodoSink)(nil)

// NewMytodoSink creates the sink on the todo creation use case and the finder of the todos made from inbox messages.
func NewMytodoSink(create *todocommand.CreateTodo, finder domain.TodoFinder) *MytodoSink {
	return &MytodoSink{create: create, finder: finder}
}

// Add implements inbox.TodoSink: the content is the title source, and the source of the todo is the message.
func (sink *MytodoSink) Add(ctx context.Context, record domain.Record, content string) (string, error) {
	existing, found, err := sink.finder.FindInboxTodo(ctx, record.ChatID, record.ThreadID, record.MessageID)
	if err != nil {
		return "", err
	}
	if found {
		return strconv.FormatInt(existing, 10), nil
	}
	id, err := sink.create.Handle(ctx, tododto.CreateTodoInput{
		Title: domain.TodoTitle(content), Content: content,
		Source: tododto.Source{InboxCandidate: &tododto.InboxCandidateSource{ChatID: record.ChatID, ThreadID: record.ThreadID, MessageID: record.MessageID}},
	})
	if err != nil {
		return "", fmt.Errorf("create todo: %w", err)
	}
	return strconv.FormatInt(id, 10), nil
}

// DestinationSink is the todo sink of the inbox: the destination in the settings decides, for every add, whether the
// candidate goes to the built-in todos or to the external MCP server through an agent.
type DestinationSink struct {
	settings settingsdomain.Repository
	mytodo   *MytodoSink
	resolver agent.Resolver
}

var _ domain.TodoSink = (*DestinationSink)(nil)

// NewDestinationSink creates the sink.
func NewDestinationSink(settings settingsdomain.Repository, mytodo *MytodoSink, resolver agent.Resolver) *DestinationSink {
	return &DestinationSink{settings: settings, mytodo: mytodo, resolver: resolver}
}

// Add implements inbox.TodoSink.
func (sink *DestinationSink) Add(ctx context.Context, record domain.Record, content string) (string, error) {
	result, err := sink.settings.Load(ctx)
	if err != nil {
		return "", fmt.Errorf("load settings: %w", err)
	}
	inbox := result.Config.Inbox
	if result.State != settingsdomain.LoadStateLoaded || inbox.TodoDestination != settingsdomain.TodoDestinationMCPAgent {
		return sink.mytodo.Add(ctx, record, content)
	}
	external := &McpAgentSink{
		Resolver: sink.resolver, AgentName: result.Config.Brain.Agent, Instruction: inbox.TodoInstruction,
		Destination: agent.MCPServer{Name: strings.TrimSpace(inbox.TodoMCPName), URL: strings.TrimSpace(inbox.TodoMCPURL), Token: inbox.TodoMCPToken},
	}
	return external.Add(ctx, record, content)
}
