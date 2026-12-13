// Package command parses the slash commands an admin sends in a chat.
package command

import (
	_ "embed"
	"errors"
	"slices"
	"strings"
	"unicode"

	"telebrain/domain/entityref"
)

//go:embed usage.txt
var usage string

// Usage is the help text of /help and /start.
func Usage() string { return usage }

// Usage replies of commands that were recognised with the wrong arguments.
const (
	ResetUsage = "用法：/reset"
	// LockdownUsage answers /lockdown with arguments.
	LockdownUsage = "用法：/lockdown"
	// CloseUsage answers /close with arguments or outside a topic.
	CloseUsage = "用法：/close（必須在非 home 的 topic 內下，無參數）"
	// CloseHomeRejected answers /close in the home thread.
	CloseHomeRejected = "不可關閉主場（General／home thread）。"
	// ProjectAddUsage, ProjectWritableUsage and ProjectRemoveUsage answer the /project actions given wrong arguments.
	ProjectAddUsage      = "用法：/project add <名稱> <路徑> [--writable]"
	ProjectWritableUsage = "用法：/project writable <名稱> on|off"
	ProjectRemoveUsage   = "用法：/project remove <名稱>"
	RememberUsage        = "用法：/remember add [--global] <文字> | list | update <id> <文字> | remove <id>"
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
	// KindSystem is /system.
	KindSystem
	// KindClose is /close.
	KindClose
	// KindProjectList is /project list.
	KindProjectList
	// KindProjectAdd is /project add.
	KindProjectAdd
	// KindProjectWritable is /project writable.
	KindProjectWritable
	// KindProjectRemove is /project remove.
	KindProjectRemove
	// KindProjectUnknown is /project with an action nobody knows; Text is the action in lower case.
	KindProjectUnknown
	// KindUnknown is a verb no implementation knows.
	KindUnknown
	// KindBadQuote is a command whose quotes are not closed.
	KindBadQuote
	// KindLockdown is /lockdown: pause every outside AI client. usage.txt does not name it.
	KindLockdown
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
	// Problem, when set, is why the id of an update or remove is refused (an id of another kind); nothing is to be changed.
	Problem string
}

// Command is a parsed slash command; IsUsage means it was recognised with arguments it does not accept.
type Command struct {
	Kind     Kind
	Verb     string
	Remember Remember
	// Agent is the name /agent was given.
	Agent string
	// Project is the name the /project actions were given.
	Project string
	// Path is the directory /project add was given.
	Path string
	// Writable is the --writable flag of /project add, or on of /project writable.
	Writable bool
	// Text is the system prompt /system was given (empty clears it), or the action of an unknown /project.
	Text    string
	IsUsage bool
}

// LooksLikeCommand reports whether text starts with a slash once leading whitespace is removed.
func LooksLikeCommand(text string) bool {
	return strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "/")
}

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
	switch verb {
	case "help", "start":
		return Command{Kind: KindHelp}
	case "reset":
		return Command{Kind: KindReset, IsUsage: len(arguments) > 0}
	case "remember":
		return parseRemember(arguments)
	case "agent":
		if len(arguments) != 1 {
			return Command{Kind: KindAgent, IsUsage: true}
		}
		return Command{Kind: KindAgent, Agent: arguments[0]}
	case "lockdown":
		return Command{Kind: KindLockdown, IsUsage: len(arguments) > 0}
	case "close":
		return Command{Kind: KindClose, IsUsage: len(arguments) > 0}
	case "system":
		return Command{Kind: KindSystem, Text: strings.TrimSpace(strings.Join(arguments, " "))}
	case "project":
		return parseProject(arguments)
	default:
		return Command{Kind: KindUnknown, Verb: verb}
	}
}

// parseProject reads the /project actions; a bare /project is the help.
func parseProject(arguments []string) Command {
	if len(arguments) == 0 {
		return Command{Kind: KindHelp}
	}
	action, rest := strings.ToLower(arguments[0]), arguments[1:]
	switch action {
	case "list":
		return Command{Kind: KindProjectList}
	case "add":
		return parseProjectAdd(rest)
	case "writable":
		if len(rest) != 2 || (strings.ToLower(rest[1]) != "on" && strings.ToLower(rest[1]) != "off") {
			return Command{Kind: KindProjectWritable, IsUsage: true}
		}
		return Command{Kind: KindProjectWritable, Project: rest[0], Writable: strings.ToLower(rest[1]) == "on"}
	case "remove":
		if len(rest) != 1 {
			return Command{Kind: KindProjectRemove, IsUsage: true}
		}
		return Command{Kind: KindProjectRemove, Project: rest[0]}

	default:
		return Command{Kind: KindProjectUnknown, Text: action}
	}
}

// parseProjectAdd reads <name> <path> [--writable]: the flag may stand anywhere and the path is the words after
// the name joined by spaces.
func parseProjectAdd(arguments []string) Command {
	writable := false
	var words []string
	for _, argument := range arguments {
		if argument == "--writable" {
			writable = true
			continue
		}
		words = append(words, argument)
	}
	if len(words) < 2 {
		return Command{Kind: KindProjectAdd, IsUsage: true}
	}
	return Command{Kind: KindProjectAdd, Project: words[0], Path: strings.Join(words[1:], " "), Writable: writable}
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
			id, err := entityref.Parse(entityref.Memory, arguments[1])
			content := strings.TrimSpace(strings.Join(arguments[2:], " "))
			if problem := mismatchOf(err); problem != "" {
				return remember(Remember{Action: ActionUpdate, Problem: problem})
			}
			if err == nil && content != "" {
				return remember(Remember{Action: ActionUpdate, ID: id, Content: content})
			}
		}
	case "remove":
		if len(arguments) == 2 {
			id, err := entityref.Parse(entityref.Memory, arguments[1])
			if problem := mismatchOf(err); problem != "" {
				return remember(Remember{Action: ActionRemove, Problem: problem})
			}
			if err == nil {
				return remember(Remember{Action: ActionRemove, ID: id})
			}
		}
	}
	return usageOfRemember()
}

// mismatchOf is the message of an id of another kind; "" for any other error and for none.
func mismatchOf(err error) string {
	var mismatch *entityref.MismatchError
	if errors.As(err, &mismatch) {
		return mismatch.Error()
	}
	return ""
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
