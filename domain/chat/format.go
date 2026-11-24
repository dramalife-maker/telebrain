package chat

import (
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extensionast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Format is how a message text is rendered by the chat platform.
type Format string

// Message formats.
const (
	FormatPlain       Format = "plain"
	FormatHTML        Format = "html"
	FormatRichMessage Format = "richMessage"
)

// FormatFromLabel maps a relay format label to a Format: "markdown" is a rich message and anything unknown is plain.
func FormatFromLabel(label string) Format {
	switch label {
	case "html":
		return FormatHTML
	case "richMessage", "markdown":
		return FormatRichMessage
	default:
		return FormatPlain
	}
}

var markdownParser = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough)).Parser()

// DetectFormat returns FormatRichMessage when text holds Markdown structure: a link, an image, inline code,
// or text inside emphasis, a heading, a list, a quote, a code block, a table or strikethrough.
func DetectFormat(content string) Format {
	source := []byte(content)
	document := markdownParser.Parse(text.NewReader(source))
	hasMarkdown := false
	formattingDepth := 0
	_ = ast.Walk(document, func(node ast.Node, isEntering bool) (ast.WalkStatus, error) {
		if isFormatting(node) {
			if isEntering {
				formattingDepth++
			} else {
				formattingDepth--
			}
		}
		if !isEntering {
			return ast.WalkContinue, nil
		}
		switch typed := node.(type) {
		case *ast.Link, *ast.Image:
			hasMarkdown = true
		case *ast.CodeSpan:
			hasMarkdown = strings.TrimSpace(string(typed.Text(source))) != "" //nolint:staticcheck // Text is the span's literal content
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			hasMarkdown = hasMarkdown || hasText(typed.Lines(), source)
		case *ast.Text:
			if formattingDepth > 0 && strings.TrimSpace(string(typed.Segment.Value(source))) != "" {
				hasMarkdown = true
			}
		}
		if hasMarkdown {
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	if hasMarkdown {
		return FormatRichMessage
	}
	return FormatPlain
}

func isFormatting(node ast.Node) bool {
	switch node.(type) {
	case *ast.Emphasis, *ast.Heading, *ast.List, *ast.Blockquote, *extensionast.Table, *extensionast.Strikethrough:
		return true
	default:
		return false
	}
}

func hasText(lines *text.Segments, source []byte) bool {
	for index := range lines.Len() {
		segment := lines.At(index)
		if strings.TrimSpace(string(segment.Value(source))) != "" {
			return true
		}
	}
	return false
}
