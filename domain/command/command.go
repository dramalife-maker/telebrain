// Package command parses the slash commands an admin sends in a chat.
package command

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

//go:embed usage.txt
var usage string

// Usage is the help text of /help and /start.
func Usage() string { return usage }

// Usage replies of commands that were recognised with the wrong arguments.
const (
	ResetUsage = "用法：/reset"
	// CloseUsage answers /close with arguments or outside a topic.
	CloseUsage = "用法：/close（必須在非 home 的 topic 內下，無參數）"
	// CloseHomeRejected answers /close in the home thread.
	CloseHomeRejected = "不可關閉主場（General／home thread）。"
	// ProjectSystemUsage answers /project system without a name and a text.
	ProjectSystemUsage = "用法：/project system <名稱> <文字>"
	RememberUsage      = "用法：/remember add [--global] <文字> | list | update <id> <文字> | remove <id>"
	// BadQuoteReply answers a command whose quotes are not closed.
	BadQuoteReply = "指令解析失敗（引號沒對齊？）：引號沒有正確收尾"
)

// AgentUsage answers /agent with a missing, extra or unknown name: the usage and the enabled agents, sorted.
func AgentUsage(names []string) string {
	sorted := append([]string(nil), names...)
	slices.Sort(sorted)
	available := "（沒有）"
	if len(sorted) > 0 {
		available = strings.Join(sorted, ", ")
	}
	return "用法：/agent <名稱>\n可用 agent：" + available
}

// TaskUsage answers /task with an unknown, disabled or missing agent name: the usage and the enabled agents, sorted.
func TaskUsage(names []string) string {
	sorted := append([]string(nil), names...)
	slices.Sort(sorted)
	available := "（沒有）"
	if len(sorted) > 0 {
		available = strings.Join(sorted, ", ")
	}
	return "用法：/task [--agent <名稱>] [說明]（開在目前這個聊天）\n可用 agent：" + available
}

// ProjectSwitchUsage answers /project switch with a missing, extra or unknown name: the usage and the enabled
// projects, sorted.
func ProjectSwitchUsage(names []string) string {
	sorted := append([]string(nil), names...)
	slices.Sort(sorted)
	available := "（沒有）"
	if len(sorted) > 0 {
		available = strings.Join(sorted, ", ")
	}
	return "用法：/project switch <名稱>|none\n可用專案：" + available
}

// UnknownReply answers a verb nobody knows with the help text.
func UnknownReply(verb string) string { return "不認得的指令 /" + verb + "。\n\n" + usage }

// Kind is the command a text is.
type Kind int

// Command kinds.
const (
	// KindHelp is /help and /start.
	KindHelp Kind = iota + 1
	KindReset
	KindRemember
	// KindAgent is /agent.
	KindAgent
	// KindProjectSwitch is /project switch.
	KindProjectSwitch
	// KindProjectSystem is /project system.
	KindProjectSystem
	// KindSystem is /system.
	KindSystem
	// KindClose is /close.
	KindClose
	// KindTask is /task.
	KindTask
	// KindUnsupported is a command of the Rust implementation that is not ported yet.
	KindUnsupported
	// KindUnknown is a verb no implementation knows.
	KindUnknown
	// KindBadQuote is a command whose quotes are not closed.
	KindBadQuote
)

// RememberAction is the subcommand of /remember.
type RememberAction int

// /remember subcommands.
const (
	ActionAdd RememberAction = iota + 1
	ActionList
	ActionUpdate
	ActionRemove
)

// Remember is a parsed /remember command.
type Remember struct {
	Action   RememberAction
	Content  string
	ID       int64
	IsGlobal bool
}

// Command is a parsed slash command; IsUsage means it was recognised with arguments it does not accept.
type Command struct {
	Kind     Kind
	Verb     string
	Remember Remember
	// Agent is the name /agent and /task --agent were given.
	Agent string
	// Project is the name /project switch and /project system were given.
	Project string
	// Text is the system prompt /system and /project system were given (empty clears it), or the description /task was given.
	Text    string
	IsUsage bool
}

// LooksLikeCommand reports whether text starts with a slash once leading whitespace is removed.
func LooksLikeCommand(text string) bool {
	return strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "/")
}

// unsupportedVerbs are commands the Rust implementation runs that are not ported yet.
var unsupportedVerbs = map[string]bool{"project": true}

// Parse reads a text that LooksLikeCommand.
func Parse(text string) Command {
	tokens, isBalanced := split(text)
	if !isBalanced {
		return Command{Kind: KindBadQuote}
	}
	if len(tokens) == 0 {
		return Command{Kind: KindHelp}
	}
	verb := verbOf(tokens[0])
	arguments := tokens[1:]
	switch {
	case verb == "help" || verb == "start":
		return Command{Kind: KindHelp}
	case verb == "reset":
		return Command{Kind: KindReset, IsUsage: len(arguments) > 0}
	case verb == "remember":
		return parseRemember(arguments)
	case verb == "agent":
		if len(arguments) != 1 {
			return Command{Kind: KindAgent, IsUsage: true}
		}
		return Command{Kind: KindAgent, Agent: arguments[0]}
	case verb == "close":
		return Command{Kind: KindClose, IsUsage: len(arguments) > 0}
	case verb == "task":
		return parseTask(arguments)
	case verb == "system":
		return Command{Kind: KindSystem, Text: strings.TrimSpace(strings.Join(arguments, " "))}
	case verb == "project":
		return parseProject(arguments)
	case unsupportedVerbs[verb]:
		return Command{Kind: KindUnsupported, Verb: verb}
	default:
		return Command{Kind: KindUnknown, Verb: verb}
	}
}

// parseTask reads /task [--agent <name>] [description]; --agent must follow /task directly, anywhere else it is
// description text. Whether the agent exists is for the caller to check.
func parseTask(arguments []string) Command {
	task := Command{Kind: KindTask}
	if len(arguments) > 0 && isAgentFlag(arguments[0]) {
		if len(arguments) < 2 {
			return Command{Kind: KindTask, IsUsage: true}
		}
		task.Agent = arguments[1]
		arguments = arguments[2:]
	}
	task.Text = strings.TrimSpace(strings.Join(arguments, " "))
	return task
}

// isAgentFlag accepts --agent and -agent, also when a phone keyboard turned the dashes into an em dash, an en dash
// or a minus sign.
func isAgentFlag(token string) bool {
	normalized := strings.Map(func(character rune) rune {
		switch character {
		case '\u2014', '\u2013', '\u2212':
			return '-'
		default:
			return character
		}
	}, token)
	return normalized == "--agent" || normalized == "-agent"
}

// parseProject reads /project switch and /project system; the other /project actions are not ported.
func parseProject(arguments []string) Command {
	if len(arguments) == 0 {
		return Command{Kind: KindUnsupported, Verb: "project"}
	}
	rest := arguments[1:]
	switch strings.ToLower(arguments[0]) {
	case "switch":
		if len(rest) != 1 {
			return Command{Kind: KindProjectSwitch, IsUsage: true}
		}
		return Command{Kind: KindProjectSwitch, Project: rest[0]}
	case "system":
		if len(rest) < 2 {
			return Command{Kind: KindProjectSystem, IsUsage: true}
		}
		return Command{Kind: KindProjectSystem, Project: rest[0], Text: strings.Join(rest[1:], " ")}
	default:
		return Command{Kind: KindUnsupported, Verb: "project"}
	}
}

func usageOfRemember() Command { return Command{Kind: KindRemember, IsUsage: true} }

func parseRemember(arguments []string) Command {
	if len(arguments) == 0 {
		return usageOfRemember()
	}
	remember := func(value Remember) Command { return Command{Kind: KindRemember, Remember: value} }
	switch strings.ToLower(arguments[0]) {
	case "list":
		if len(arguments) == 1 {
			return remember(Remember{Action: ActionList})
		}
	case "add":
		rest := arguments[1:]
		isGlobal := len(rest) > 0 && rest[0] == "--global"
		if isGlobal {
			rest = rest[1:]
		}
		if content := strings.TrimSpace(strings.Join(rest, " ")); len(arguments) >= 2 && content != "" {
			return remember(Remember{Action: ActionAdd, Content: content, IsGlobal: isGlobal})
		}
	case "update":
		if len(arguments) >= 3 {
			id, err := strconv.ParseInt(arguments[1], 10, 64)
			content := strings.TrimSpace(strings.Join(arguments[2:], " "))
			if err == nil && content != "" {
				return remember(Remember{Action: ActionUpdate, ID: id, Content: content})
			}
		}
	case "remove":
		if len(arguments) == 2 {
			if id, err := strconv.ParseInt(arguments[1], 10, 64); err == nil {
				return remember(Remember{Action: ActionRemove, ID: id})
			}
		}
	}
	return usageOfRemember()
}

// verbOf is the lower case command name without the slash and a trailing @botname.
func verbOf(first string) string {
	name := strings.TrimLeft(first, "/")
	name, _, _ = strings.Cut(name, "@")
	return strings.ToLower(name)
}

// split cuts text at white space; single and double quotes group words and may sit inside a word.
// It reports false when a quote is not closed.
func split(text string) ([]string, bool) {
	var tokens []string
	var token strings.Builder
	var quote rune
	hasToken := false
	for _, character := range strings.TrimSpace(text) {
		switch {
		case quote != 0 && character == quote:
			quote = 0
		case quote != 0:
			token.WriteRune(character)
		case character == '"' || character == '\'':
			quote, hasToken = character, true
		case unicode.IsSpace(character):
			if hasToken {
				tokens = append(tokens, token.String())
				token.Reset()
				hasToken = false
			}
		default:
			token.WriteRune(character)
			hasToken = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	if hasToken {
		tokens = append(tokens, token.String())
	}
	return tokens, true
}
