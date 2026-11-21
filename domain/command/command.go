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
	ResetUsage    = "用法：/reset"
	RememberUsage = "用法：/remember add [--global] <文字> | list | update <id> <文字> | remove <id>"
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
	// Agent is the name /agent was given.
	Agent   string
	IsUsage bool
}

// LooksLikeCommand reports whether text starts with a slash once leading whitespace is removed.
func LooksLikeCommand(text string) bool {
	return strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "/")
}

// unsupportedVerbs are commands the Rust implementation runs that are not ported yet.
var unsupportedVerbs = map[string]bool{"task": true, "close": true, "system": true, "project": true}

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
	case unsupportedVerbs[verb]:
		return Command{Kind: KindUnsupported, Verb: verb}
	default:
		return Command{Kind: KindUnknown, Verb: verb}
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
