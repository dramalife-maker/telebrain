package richtext

import (
	"strings"

	"github.com/gotd/td/tg"
)

// FromMTProto reads a rich message of the user account.
func FromMTProto(message tg.RichMessage) Content {
	built := &builder{}
	built.blocks(message.Blocks, 0)
	return built.content()
}

func (built *builder) blocks(blocks []tg.PageBlockClass, depth int) {
	for _, block := range blocks {
		built.block(block, depth)
	}
}

// inline is the words of a text, read in place.
func (built *builder) inline(text tg.RichTextClass, depth int) string {
	if text == nil || depth > maxDepth {
		return ""
	}
	switch typed := text.(type) {
	case *tg.TextPlain:
		return typed.Text
	case *tg.TextConcat:
		var joined strings.Builder
		for _, part := range typed.Texts {
			joined.WriteString(built.inline(part, depth+1))
		}
		return joined.String()
	case *tg.TextMentionName:
		built.ids = append(built.ids, typed.UserID)
		return built.inline(typed.Text, depth+1)
	case *tg.TextCustomEmoji:
		return typed.Alt
	case *tg.TextMath:
		return typed.Source
	}
	if wrapper, ok := text.(interface{ GetText() tg.RichTextClass }); ok {
		return built.inline(wrapper.GetText(), depth+1)
	}
	return ""
}

func (built *builder) say(texts ...tg.RichTextClass) {
	for _, text := range texts {
		built.line(built.inline(text, 0))
	}
}

func (built *builder) caption(caption tg.PageCaption) { built.say(caption.Text, caption.Credit) }

func (built *builder) block(block tg.PageBlockClass, depth int) {
	if block == nil || depth > maxDepth {
		return
	}
	switch typed := block.(type) {
	case *tg.PageBlockList:
		for _, item := range typed.Items {
			built.listItem(item, depth+1)
		}
	case *tg.PageBlockOrderedList:
		for _, item := range typed.Items {
			built.orderedItem(item, depth+1)
		}
	case *tg.PageBlockTable:
		built.say(typed.Title)
		for _, row := range typed.Rows {
			cells := make([]string, 0, len(row.Cells))
			for _, cell := range row.Cells {
				cells = append(cells, built.inline(cell.Text, 0))
			}
			built.line(strings.Join(cells, "\t"))
		}
	case *tg.PageBlockDetails:
		built.say(typed.Title)
		built.blocks(typed.Blocks, depth+1)
	case *tg.PageBlockBlockquoteBlocks:
		built.blocks(typed.Blocks, depth+1)
		built.say(typed.Caption)
	case *tg.PageBlockBlockquote:
		built.say(typed.Text, typed.Caption)
	case *tg.PageBlockPullquote:
		built.say(typed.Text, typed.Caption)
	case *tg.PageBlockCollage:
		built.blocks(typed.Items, depth+1)
		built.caption(typed.Caption)
	case *tg.PageBlockSlideshow:
		built.blocks(typed.Items, depth+1)
		built.caption(typed.Caption)
	case *tg.PageBlockCover:
		built.block(typed.Cover, depth+1)
	case *tg.PageBlockEmbedPost:
		built.blocks(typed.Blocks, depth+1)
		built.caption(typed.Caption)
	case *tg.PageBlockEmbed:
		built.caption(typed.Caption)
	case *tg.PageBlockPhoto:
		built.caption(typed.Caption)
	case *tg.PageBlockVideo:
		built.caption(typed.Caption)
	case *tg.PageBlockAudio:
		built.caption(typed.Caption)
	case *tg.PageBlockDocument:
		built.caption(typed.Caption)
	case *tg.PageBlockMap:
		built.caption(typed.Caption)
	case *tg.PageBlockMath:
		built.line(typed.Source)
	case *tg.PageBlockRelatedArticles:
		built.say(typed.Title)
		for _, article := range typed.Articles {
			built.line(article.Title)
		}
	case *tg.PageBlockAuthorDate:
		built.say(typed.Author)
	default:
		// paragraphs, headings, footers, preformatted, kickers, thinking and the like hold one text
		if single, ok := block.(interface{ GetText() tg.RichTextClass }); ok {
			built.say(single.GetText())
		}
	}
}

func (built *builder) listItem(item tg.PageListItemClass, depth int) {
	switch typed := item.(type) {
	case *tg.PageListItemText:
		built.say(typed.Text)
	case *tg.PageListItemBlocks:
		built.blocks(typed.Blocks, depth+1)
	}
}

func (built *builder) orderedItem(item tg.PageListOrderedItemClass, depth int) {
	switch typed := item.(type) {
	case *tg.PageListOrderedItemText:
		built.say(typed.Text)
	case *tg.PageListOrderedItemBlocks:
		built.blocks(typed.Blocks, depth+1)
	}
}
