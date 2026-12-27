package conversation

import (
	"context"
	"strconv"
	"sync"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	"telebrain/domain/inbox"
	"telebrain/services/brain"
	"telebrain/services/telegram"
)

// Discussion is the running brain as the advice discussion sees it: it answers for the brain only while the service is
// started, and refuses with inbox.ErrDiscussionUnavailable otherwise.
type Discussion struct {
	// Advice is where the brain finds the advice a reply belongs to; nil leaves every reply an ordinary message.
	Advice brain.AdviceDiscussion
	// Tokens issues the MCP token of each discussion turn; nil leaves the turns with the token of the brain.
	Tokens DiscussionTokens

	mutex   sync.Mutex
	running *runningBrain
}

var _ inbox.DiscussionPort = (*Discussion)(nil)

// DiscussionTokens issues the MCP credential of one discussion turn; *mcp.RunRegistry implements it.
type DiscussionTokens interface {
	BeginDiscussion(adviceID int64) (token string, end func())
}

// mcpServers are the servers of a discussion turn: server with a token of its own.
func (discussion *Discussion) mcpServers(server domain.MCPServer) func(adviceID int64) ([]domain.MCPServer, func()) {
	if discussion == nil || discussion.Tokens == nil {
		return nil
	}
	return func(adviceID int64) ([]domain.MCPServer, func()) {
		token, end := discussion.Tokens.BeginDiscussion(adviceID)
		turn := server
		turn.Token = token
		return []domain.MCPServer{turn}, end
	}
}

// runningBrain is what Start gives the discussion.
type runningBrain struct {
	brain   *brain.Brain
	client  *telegram.Client
	deliver func(message chat.IncomingMessage)
}

// attach is called by Start; the returned function ends it.
func (discussion *Discussion) attach(running runningBrain) (detach func()) {
	discussion.mutex.Lock()
	defer discussion.mutex.Unlock()
	discussion.running = &running
	return func() {
		discussion.mutex.Lock()
		defer discussion.mutex.Unlock()
		discussion.running = nil
	}
}

func (discussion *Discussion) current() *runningBrain {
	discussion.mutex.Lock()
	defer discussion.mutex.Unlock()
	return discussion.running
}

// Busy implements inbox.DiscussionPort.
func (discussion *Discussion) Busy(adviceID int64) bool {
	running := discussion.current()
	return running != nil && running.brain.AdviceBusy(adviceID)
}

// WhileIdle implements inbox.DiscussionPort. While the brain is not running nothing is answering, and act runs.
func (discussion *Discussion) WhileIdle(adviceID int64, act func() error) (bool, error) {
	running := discussion.current()
	if running == nil {
		return true, act()
	}
	return running.brain.WhileAdviceIdle(adviceID, act)
}

// SendReply implements inbox.DiscussionPort.
func (discussion *Discussion) SendReply(ctx context.Context, chatID int64, threadID *int64, replyTo int64, text string) (int64, error) {
	running := discussion.current()
	if running == nil {
		return 0, inbox.ErrDiscussionUnavailable
	}
	return running.client.SendReply(hometopic.To(ctx, hometopic.Inbox), chatID, threadID, replyTo, text)
}

// Enqueue implements inbox.DiscussionPort. The message goes to the brain as a reply to itself, which is how the brain finds
// the advice it belongs to, and it needs no mention.
func (discussion *Discussion) Enqueue(chatID int64, threadID *int64, messageID int64, text string) error {
	running := discussion.current()
	if running == nil {
		return inbox.ErrDiscussionUnavailable
	}
	id := strconv.FormatInt(messageID, 10)
	running.deliver(chat.IncomingMessage{
		ConversationID: strconv.FormatInt(chatID, 10), MessageID: id, SenderID: "admin", Text: text, ThreadID: threadOf(threadID),
		ReplyToMessageID: &id, IsGroup: chatID < 0,
	})
	return nil
}

func threadOf(threadID *int64) *string {
	if threadID == nil {
		return nil
	}
	text := strconv.FormatInt(*threadID, 10)
	return &text
}
