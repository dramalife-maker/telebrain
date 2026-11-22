package inbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"telebrain/domain/agent"
	domain "telebrain/domain/inbox"
)

// DefaultClassifierTimeout is how long one classification turn may run.
const DefaultClassifierTimeout = 120 * time.Second

// answerLimit is how many characters of an unreadable answer an error carries.
const answerLimit = 200

// errUnreadable is an answer that is neither yes nor no.
var errUnreadable = errors.New("classifier answer is unreadable")

// AgentClassifier asks an agent whether a message is a request or a task. Every question opens a new session in a
// temporary directory, with no MCP server and every permission refused, and closes it again.
type AgentClassifier struct {
	Resolver agent.Resolver
	// AgentName is the agent that answers; it is read for every question.
	AgentName func(ctx context.Context) (string, error)
	// Timeout bounds one turn; zero is DefaultClassifierTimeout.
	Timeout time.Duration
}

// IsRequestOrTask implements the digest's classifier: the answer must be exactly yes or no; an unreadable answer is
// asked once more, a failed session is not.
func (classifier *AgentClassifier) IsRequestOrTask(ctx context.Context, record domain.Record) (bool, error) {
	name, err := classifier.AgentName(ctx)
	if err != nil {
		return false, err
	}
	resolved, err := classifier.Resolver.Resolve(ctx, name)
	if err != nil {
		return false, err
	}
	answer, err := classifier.ask(ctx, resolved, record)
	if errors.Is(err, errUnreadable) {
		answer, err = classifier.ask(ctx, resolved, record)
	}
	return answer, err
}

func classifyPrompt(record domain.Record) string {
	text := "（無文字，附件訊息）"
	if record.Text != nil {
		text = *record.Text
	}
	return "你要判斷一則收件匣訊息是不是「請求或待辦任務」（需要對方後續處理／回覆的事項）。" +
		"只回答 yes 或 no，不要其他文字。\n\n訊息內容：\n" + text
}

type denyAll struct{}

func (denyAll) Allow(context.Context, agent.PermissionAsk) bool { return false }

func (classifier *AgentClassifier) ask(ctx context.Context, resolved agent.Resolved, record domain.Record) (bool, error) {
	directory, err := os.MkdirTemp("", "telebrain-classifier-")
	if err != nil {
		return false, fmt.Errorf("create the classifier directory: %w", err)
	}
	defer os.RemoveAll(directory)

	var mutex sync.Mutex
	var chunks []string
	session, err := resolved.Backend.Open(ctx, agent.OpenOptions{
		Cwd: directory, Mode: agent.ModeAuto, Gate: denyAll{}, Model: resolved.Model, Effort: resolved.Effort,
		OnEvent: func(event agent.Event) {
			if event.Kind == agent.EventText {
				mutex.Lock()
				chunks = append(chunks, event.Text)
				mutex.Unlock()
			}
		},
	})
	if err != nil {
		return false, err
	}
	timeout := classifier.Timeout
	if timeout <= 0 {
		timeout = DefaultClassifierTimeout
	}
	turnCtx, cancel := context.WithTimeout(ctx, timeout)
	_, promptErr := session.Prompt(turnCtx, classifyPrompt(record))
	cancel()
	_ = session.Close(context.WithoutCancel(ctx))
	if promptErr != nil {
		return false, promptErr
	}
	mutex.Lock()
	defer mutex.Unlock()
	return parseYesNo(strings.Join(chunks, ""))
}

func isAnswerWrapper(character rune) bool {
	return unicode.IsSpace(character) || strings.ContainsRune("\"'`*“”‘’「」『』", character)
}

func isAnswerSuffix(character rune) bool {
	return unicode.IsSpace(character) || (character < unicode.MaxASCII && unicode.IsPunct(character)) || unicode.IsSymbol(character) && character < unicode.MaxASCII ||
		strings.ContainsRune("。！？，；：、…", character)
}

// parseYesNo reads yes/是 or no/否 once quotes, emphasis marks, spaces and trailing punctuation are taken off.
func parseYesNo(transcript string) (bool, error) {
	normalized := strings.ToLower(strings.TrimFunc(strings.TrimRightFunc(strings.TrimFunc(transcript, isAnswerWrapper), isAnswerSuffix), isAnswerWrapper))
	switch normalized {
	case "yes", "是":
		return true, nil
	case "no", "否":
		return false, nil
	}
	answer := []rune(transcript)
	if len(answer) > answerLimit {
		answer = answer[:answerLimit]
	}
	return false, fmt.Errorf("%w（最多 %d 字）：%q", errUnreadable, answerLimit, string(answer))
}
