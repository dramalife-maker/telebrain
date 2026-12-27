package brain

import (
	"context"
	"log/slog"
	"sync"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/inbox"
	"telebrain/domain/relay"
	"telebrain/domain/session"
)

// AdviceDiscussion connects the brain to the discussion of inbox advice.
type AdviceDiscussion interface {
	// Resolve finds the advice a message replies to and records the message in its discussion once; found is false when
	// the message replies to no advice, or to one that is resolved.
	Resolve(ctx context.Context, message chat.IncomingMessage) (advice inbox.AdviceBatch, found bool)
	// RecordReply keeps a reply of the brain in the discussion; messageID is nil when the brain knows no Telegram message
	// of the reply.
	RecordReply(ctx context.Context, adviceID int64, text, chatID string, threadID *string, messageID *int64)
	// Find reads the advice with the id; found is false when there is none.
	Find(ctx context.Context, adviceID int64) (advice inbox.AdviceBatch, found bool, err error)
	// RecordFollowup keeps the result of a followup in the discussion of the advice.
	RecordFollowup(ctx context.Context, advice inbox.AdviceBatch, text string)
	// AdviceSessionStore keeps the agent session each advice resumes.
	inbox.AdviceSessionStore
}

// adviceTurn is a turn that discusses an advice: the placeholder replies to the message that started it, the reply the
// agent queues with send_message is found under replyThread, and the reply is recorded in the discussion.
type adviceTurn struct {
	adviceID    int64
	replyTo     string
	replyThread *string
}

// adviceRun is what the brain knows of the messages of one advice that are being answered or wait for it.
type adviceRun struct {
	// turn keeps the messages of the advice in order.
	turn sync.Mutex
	// pending counts the messages accepted and not answered yet.
	pending int
}

// joinAdvice counts a message of the advice as pending until the returned function is called.
func (brain *Brain) joinAdvice(adviceID int64) (*adviceRun, func()) {
	brain.advicesMutex.Lock()
	defer brain.advicesMutex.Unlock()
	run, known := brain.advices[adviceID]
	if !known {
		run = &adviceRun{}
		brain.advices[adviceID] = run
	}
	run.pending++
	return run, func() {
		brain.advicesMutex.Lock()
		defer brain.advicesMutex.Unlock()
		run.pending--
		if run.pending == 0 {
			delete(brain.advices, adviceID)
		}
	}
}

// AdviceBusy reports whether the session of the advice is answering a message, or has one waiting.
func (brain *Brain) AdviceBusy(adviceID int64) bool {
	brain.advicesMutex.Lock()
	defer brain.advicesMutex.Unlock()
	return brain.advices[adviceID] != nil
}

// WhileAdviceIdle runs act while no message of the advice is being answered or waits; idle is false, and act does not
// run, when there is one. No message of any advice starts until act returns, and act must not call the brain.
func (brain *Brain) WhileAdviceIdle(adviceID int64, act func() error) (idle bool, err error) {
	brain.advicesMutex.Lock()
	defer brain.advicesMutex.Unlock()
	if brain.advices[adviceID] != nil {
		return false, nil
	}
	return true, act()
}

// adviceOf finds the advice a message replies to; found is false for an ordinary message.
func (brain *Brain) adviceOf(ctx context.Context, message chat.IncomingMessage) (inbox.AdviceBatch, bool) {
	if brain.options.Advice == nil || message.ReplyToMessageID == nil {
		return inbox.AdviceBatch{}, false
	}
	return brain.options.Advice.Resolve(ctx, message)
}

// discuss answers a message that discusses an advice in the session of that advice, after the messages of the advice
// that came before it. It does not touch the session of the conversation.
func (brain *Brain) discuss(ctx context.Context, message chat.IncomingMessage, advice inbox.AdviceBatch) error {
	run, leave := brain.joinAdvice(advice.ID)
	defer leave()
	// runs after the turn is released: it gives the results of the followups that finished during the turn
	defer brain.deliverToDiscussion(ctx, advice.ID)
	run.turn.Lock()
	defer run.turn.Unlock()

	agentName, err := brain.runAdviceTurn(ctx, message, advice)
	if err != nil {
		brain.recordFailure(agentName, failureText(err))
	}
	return err
}

// runAdviceTurn opens the session of the advice, runs one turn in it and closes it; the agent session id is stored for
// the next turn. The agent it ran on is returned.
func (brain *Brain) runAdviceTurn(ctx context.Context, message chat.IncomingMessage, advice inbox.AdviceBatch) (string, error) {
	active, agentName, done, err := brain.openAdviceTurn(ctx, advice.ID)
	if err != nil {
		brain.options.Advice.RecordReply(ctx, advice.ID, brain.errorText(err), message.ConversationID, message.ThreadID, nil)
		return agentName, err
	}
	defer done()
	brain.giveAdviceResults(ctx, active, advice)

	notice, images := brain.receiveAttachments(ctx, active.cwd, message)
	replyThread := relay.AdviceThread(advice.ID)
	turn := &adviceTurn{adviceID: advice.ID, replyTo: message.MessageID, replyThread: &replyThread}
	tagged := message
	tagged.ThreadID, tagged.HomeTopic = &replyThread, ""
	text := Tag(tagged) + notice + inbox.DiscussionNote(advice) + message.Text

	brain.runHeldTurn(ctx, active, message.ConversationID, message.ThreadID, text, images, turn, 0)
	brain.storeAdviceSession(ctx, advice.ID, agentName, active.session.ID())
	return agentName, nil
}

// openAdviceTurn opens the session of the advice for one turn, with MCP servers of its own; done closes the session and
// then revokes them. The agent it opened is returned.
func (brain *Brain) openAdviceTurn(ctx context.Context, adviceID int64) (active *slot, agentName string, done func(), err error) {
	active = &slot{openedAt: brain.options.Now()}
	servers, end := brain.options.MCPServers, func() {}
	if brain.options.AdviceMCPServers != nil {
		servers, end = brain.options.AdviceMCPServers(adviceID)
	}
	agentName, err = brain.openAdviceSession(ctx, adviceID, active, servers)
	if err != nil {
		end()
		return nil, agentName, nil, err
	}
	return active, agentName, func() {
		_ = active.session.Close(context.WithoutCancel(ctx))
		end()
	}, nil
}

// openAdviceSession opens the session of the advice into active: the recorded agent session when the recorded agent is
// still an enabled agent and resumes, else a new session of the configured brain agent. It returns the agent it opened.
func (brain *Brain) openAdviceSession(ctx context.Context, adviceID int64, active *slot, servers []domain.MCPServer) (string, error) {
	recorded, found, err := brain.options.Advice.LoadSession(ctx, adviceID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the session record of an advice", "advice", adviceID, "error", err)
	}
	if err == nil && found {
		if agent, isConfigured := brain.options.Agents[recorded.Agent]; isConfigured && agent.Enabled {
			resumeErr := brain.openAdviceAgent(ctx, active, recorded.Agent, recorded.SessionID, servers)
			if resumeErr == nil {
				return recorded.Agent, nil
			}
			slog.WarnContext(ctx, "resume failed, opening a new session for the advice", "advice", adviceID, "agent", recorded.Agent, "error", resumeErr)
		}
	}
	name := brain.options.Brain.Agent
	return name, brain.openAdviceAgent(ctx, active, name, "", servers)
}

// openAdviceAgent opens the session of agentName into active, resuming resumeID unless it is blank. The session is
// opened as a session of the conversation, with the home of the agent as working directory and the same gate, but with
// the MCP servers given.
func (brain *Brain) openAdviceAgent(ctx context.Context, active *slot, agentName, resumeID string, servers []domain.MCPServer) error {
	resolved, err := brain.options.Resolver.Resolve(ctx, agentName)
	if err != nil {
		return err
	}
	if active.cwd, err = brain.options.Home(agentName); err != nil {
		return err
	}
	openOptions := brain.sessionOptions(ctx, agentName, resolved, active)
	openOptions.MCPServers = servers
	var opened domain.Session
	if resumeID != "" {
		opened, err = resolved.Backend.Resume(ctx, resumeID, openOptions)
	} else {
		opened, err = resolved.Backend.Open(ctx, openOptions)
	}
	if err != nil {
		return err
	}
	active.session = opened
	active.record = session.Record{Agent: &agentName}
	if resumeID == "" {
		brain.tellAccess(ctx, active, agentName)
	}
	return nil
}

// storeAdviceSession records the agent session of the advice; a failure is logged, and the next turn opens a new one.
func (brain *Brain) storeAdviceSession(ctx context.Context, adviceID int64, agentName, sessionID string) {
	if sessionID == "" {
		return
	}
	if err := brain.options.Advice.SaveSession(ctx, adviceID, inbox.AdviceSession{Agent: agentName, SessionID: sessionID}); err != nil {
		slog.WarnContext(ctx, "could not record the session of an advice", "advice", adviceID, "error", err)
	}
}

// Busy reports whether the session of the conversation is answering a message now.
func (brain *Brain) Busy(chatID string, threadID *string) bool {
	active := brain.getSlot(chatID, threadID)
	if active == nil || !active.turn.TryLock() {
		return active != nil
	}
	active.turn.Unlock()
	return false
}
