package brain

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/command"
	"telebrain/domain/project"
)

const (
	// taskTitleLimit is the most characters of a topic title.
	taskTitleLimit = 128
	// taskDefaultTitle titles the topic of a /task without a description.
	taskDefaultTitle = "任務"
	extractTimeout   = summaryTimeout

	openTopicFailedPrefix        = "開新 topic 失敗："
	openTopicSessionFailedPrefix = "開新 topic 的 session 失敗："
	closeTopicFailedPrefix       = "關閉 topic 失敗："
	deleteSessionFailedPrefix    = "topic 已在 Telegram 關閉，但刪除 session 失敗："
)

// ProjectLister lists every project; /task offers the enabled ones to the extraction.
type ProjectLister interface {
	Handle(ctx context.Context) ([]project.Project, error)
}

// SessionDeleter removes the session record of a conversation.
type SessionDeleter interface {
	Handle(ctx context.Context, chatID string, threadID *string) error
}

// denyGate refuses every permission request.
type denyGate struct{}

func (denyGate) Allow(context.Context, domain.PermissionAsk) bool { return false }

// Wait blocks until the turns started by OpenTask have finished.
func (brain *Brain) Wait() { brain.background.Wait() }

// OpenTask opens a topic in the chat for a /task, titled by the extraction (the description when the extraction
// finds nothing), opens its session bound to the matched project and the given agent (nil is the brain's default
// agent), and runs the description, sent as it was typed, there in the background once the reply to the command has
// been sent (see chat.AfterReply). The result is the text to answer the user with.
func (brain *Brain) OpenTask(ctx context.Context, chatID, description string, agent *string) string {
	matched, title := brain.extractTask(ctx, description)
	threadID, err := brain.options.Topics.OpenThread(ctx, chatID, title)
	if err != nil {
		slog.ErrorContext(ctx, "could not open the task topic", "chat_id", chatID, "error", err)
		return openTopicFailedPrefix + err.Error()
	}
	active, err := brain.openSlot(ctx, chatID, &threadID, openRequest{agent: agent, setProject: true, project: matched})
	if err != nil {
		slog.ErrorContext(ctx, "could not open the session of the task topic", "chat_id", chatID, "thread_id", threadID, "error", err)
		return openTopicSessionFailedPrefix + err.Error()
	}
	if strings.TrimSpace(description) != "" {
		brain.background.Add(1)
		chat.AfterReply(ctx, func() {
			go func() {
				defer brain.background.Done()
				brain.runPrompt(context.WithoutCancel(ctx), active, chatID, &threadID, description)
			}()
		})
	}
	shown := brain.options.Brain.Agent
	if agent != nil {
		shown = *agent
	}
	return fmt.Sprintf("已在目前聊天開了新 topic（thread=%s，agent=%s）。後續請在那個 topic 裡繼續說。", threadID, shown)
}

// taskFallbackTitle is the title when the extraction gives none: the description, or 任務 when it is blank.
func taskFallbackTitle(description string) string {
	if strings.TrimSpace(description) == "" {
		return taskDefaultTitle
	}
	return truncateRunes(description, taskTitleLimit)
}

func truncateRunes(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

// extractTask asks a throwaway session of the brain's agent for the enabled project the description names and a
// condensed title. A blank description, a failed turn or an answer that names no enabled project falls back to
// the description as the title and no project.
func (brain *Brain) extractTask(ctx context.Context, description string) (*project.Project, string) {
	fallback := taskFallbackTitle(description)
	if strings.TrimSpace(description) == "" {
		return nil, fallback
	}
	answer, err := brain.askExtraction(ctx, brain.extractionPrompt(ctx, description))
	if err != nil {
		slog.WarnContext(ctx, "the /task extraction failed, using the default title", "error", err)
		return nil, fallback
	}
	return brain.parseExtraction(ctx, answer, fallback)
}

// askExtraction runs one turn in a session that can read nothing, call no tool and has no MCP server, and
// returns the text it streamed.
func (brain *Brain) askExtraction(ctx context.Context, prompt string) (string, error) {
	resolved, err := brain.options.Resolver.Resolve(ctx, brain.options.Brain.Agent)
	if err != nil {
		return "", err
	}
	var mutex sync.Mutex
	var chunks []string
	opened, err := resolved.Backend.Open(ctx, domain.OpenOptions{
		Cwd: brain.options.Workdir, Mode: domain.ModeAuto, Gate: denyGate{}, Model: resolved.Model, Effort: resolved.Effort,
		OnEvent: func(event domain.Event) {
			if event.Kind == domain.EventText && event.Text != "" {
				mutex.Lock()
				chunks = append(chunks, event.Text)
				mutex.Unlock()
			}
		},
	})
	if err != nil {
		return "", err
	}
	turnCtx, cancel := context.WithTimeout(ctx, extractTimeout)
	_, promptErr := opened.Prompt(turnCtx, prompt)
	cancel()
	_ = opened.Close(ctx)
	if promptErr != nil {
		return "", promptErr
	}
	mutex.Lock()
	defer mutex.Unlock()
	return strings.Join(chunks, ""), nil
}

// extractionPrompt lists the enabled projects and asks for {"project", "title"} as JSON.
func (brain *Brain) extractionPrompt(ctx context.Context, description string) string {
	lines := []string{
		"從使用者的 /task 說明中抽出對應專案與濃縮 topic 標題。",
		"只回一段 JSON，格式：",
		`{"project": "<已註冊專案名稱或 null>", "title": "<濃縮標題>"}`,
		"規則：",
		"- 只有說明明顯提到已知專案名稱或別名時才填 project；不確定就填 null。",
		"- title 要短，適合當聊天室 topic 標題；不要直接複製整段說明。",
		"- 不要執行任何工具，不要輸出 JSON 以外的說明。",
		"",
		"已知專案：",
	}
	candidates := brain.enabledProjects(ctx)
	if len(candidates) == 0 {
		lines = append(lines, "（目前沒有已註冊專案）")
	}
	for _, candidate := range candidates {
		aliases, err := json.Marshal(candidate.Aliases)
		if err != nil || candidate.Aliases == nil {
			aliases = []byte("[]")
		}
		lines = append(lines, fmt.Sprintf("- name=%q description=%q aliases=%s", candidate.Name, candidate.Description, aliases))
	}
	lines = append(lines, "", "使用者說明：", description)
	return strings.Join(lines, "\n")
}

func (brain *Brain) enabledProjects(ctx context.Context) []project.Project {
	if brain.options.ProjectLister == nil {
		return nil
	}
	listed, err := brain.options.ProjectLister.Handle(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not list the projects for the /task extraction", "error", err)
		return nil
	}
	var enabled []project.Project
	for _, candidate := range listed {
		if candidate.Enabled {
			enabled = append(enabled, candidate)
		}
	}
	return enabled
}

// parseExtraction reads the JSON object between the first { and the last } of answer.
func (brain *Brain) parseExtraction(ctx context.Context, answer, fallback string) (*project.Project, string) {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		slog.WarnContext(ctx, "the /task extraction answer holds no JSON")
		return nil, fallback
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(answer[start:end+1]), &data); err != nil {
		slog.WarnContext(ctx, "the /task extraction answer is not valid JSON", "error", err)
		return nil, fallback
	}
	title := fallback
	if text, isText := data["title"].(string); isText && strings.TrimSpace(text) != "" {
		title = truncateRunes(strings.TrimSpace(text), taskTitleLimit)
	}
	switch name := data["project"].(type) {
	case nil:
		return nil, title
	case string:
		if name == "" {
			return nil, title
		}
		if brain.options.ProjectFinder == nil {
			return nil, fallback
		}
		found, err := brain.options.ProjectFinder.Handle(ctx, strings.TrimSpace(name))
		if err != nil {
			slog.WarnContext(ctx, "the /task extraction named a project that is not usable", "project", name, "error", err)
			return nil, fallback
		}
		return &found, title
	default:
		return nil, fallback
	}
}

// CloseTopic ends the topic a conversation runs in: a running turn is cancelled first, the topic is closed (a
// private chat deletes it), then the live session is closed and its record deleted so a later message opens a
// new session. General and the home thread are refused. The result is the text to answer the user with.
func (brain *Brain) CloseTopic(ctx context.Context, chatID string, threadID *string) string {
	if threadID == nil {
		return command.CloseUsage
	}
	if brain.isMainChat(chatID, threadID) {
		return command.CloseHomeRejected
	}
	if active := brain.getSlot(chatID, threadID); active != nil {
		brain.awaitTurn(ctx, active, chatID)
	}
	if err := brain.options.Topics.CloseThread(ctx, chatID, *threadID); err != nil {
		slog.ErrorContext(ctx, "could not close the topic", "chat_id", chatID, "thread_id", *threadID, "error", err)
		return closeTopicFailedPrefix + err.Error()
	}
	brain.closeLive(ctx, chatID, threadID, false)
	if err := brain.options.SessionDeleter.Handle(ctx, chatID, threadID); err != nil {
		slog.ErrorContext(ctx, "could not delete the session record of a closed topic", "chat_id", chatID, "thread_id", *threadID, "error", err)
		return deleteSessionFailedPrefix + err.Error()
	}
	return fmt.Sprintf("已關閉 topic（thread=%s）。", *threadID)
}

// awaitTurn cancels the running turn of active, if any, and returns once the turn has ended.
func (brain *Brain) awaitTurn(ctx context.Context, active *slot, chatID string) {
	if !active.turn.TryLock() {
		if err := active.session.Cancel(ctx); err != nil {
			slog.WarnContext(ctx, "could not cancel the running turn", "chat_id", chatID, "error", err)
		}
		active.turn.Lock()
	}
	active.turn.Unlock()
}
