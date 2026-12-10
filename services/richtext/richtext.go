// Package richtext reads the plain text and the mentions of a Telegram rich message, which keeps its words in blocks
// instead of in the text and entities of the message. It reads both shapes telebrain receives: the MTProto types of the
// user account (FromMTProto) and the JSON of the Bot API (FromBotAPI). A block or text type it does not know is read
// through the fields it shares with the others, and one with none adds nothing.
package richtext

import (
	"slices"
	"strings"
)

// maxDepth bounds how deeply blocks and texts are followed.
const maxDepth = 64

// Content is what a rich message says.
type Content struct {
	// Text is the words of the blocks, a line for each block; cells of a table row are separated by tabs.
	Text string
	// MentionedIDs are the users mentioned by id; Usernames those mentioned by a username that the text may not spell.
	MentionedIDs []int64
	Usernames    []string
}

// MentionsID reports whether the user with id is mentioned by id.
func (content Content) MentionsID(id int64) bool { return slices.Contains(content.MentionedIDs, id) }

// builder collects the lines and mentions of a message.
type builder struct {
	lines     []string
	ids       []int64
	usernames []string
}

func (built *builder) line(parts ...string) {
	if text := strings.TrimSpace(strings.Join(parts, "")); text != "" {
		built.lines = append(built.lines, text)
	}
}

func (built *builder) content() Content {
	return Content{Text: strings.Join(built.lines, "\n"), MentionedIDs: built.ids, Usernames: built.usernames}
}
