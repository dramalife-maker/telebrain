package coworker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"telebrain/domain/chat"
	"telebrain/domain/command"
	questiondomain "telebrain/domain/coworker"
	"telebrain/domain/hometopic"
	"telebrain/services/telegram"
)

// ButtonPrefix starts the callback data of every button of a forwarded question.
const ButtonPrefix = "coworker:"

const (
	actionReply   = "reply"
	actionDismiss = "dismiss"
	actionMemo    = "memo"
	actionDone    = "done"
)

// ownerTooLong is what the owner is told of a reply longer than questiondomain.MaxAnswerChars.
var ownerTooLong = fmt.Sprintf("回覆最多 %d 字，沒有貼出", questiondomain.MaxAnswerChars)

// What the owner is told.
const (
	ownerAnswered     = "這題已經回覆過"
	ownerDismissed    = "這題已標成不用回"
	ownerTextOnly     = "只能用文字回覆這個問題，沒有貼出"
	ownerNotCoworker  = "這個群組已不是同事群組，沒有貼出"
	ownerSendFailed   = "貼回失敗（原訊息可能已刪除），這題還沒回覆"
	pressNotOwner     = "只有擁有者能操作"
	pressStale        = "找不到這題了"
	pressReplyHint    = "直接回覆這則訊息，內容就會貼回群組"
	pressDismissed    = "好，不回這題"
	pressSaved        = "已記下"
	pressSaveFailed   = "沒有存成功，請到控制台新增記憶"
	pressGroupChanged = "這個群組已不是同事群組，沒有記下"
)

func buttonData(action string, id int64) string {
	return ButtonPrefix + action + ":" + strconv.FormatInt(id, 10)
}

// groupName is the label of a group, or its chat id.
func (service *Service) groupName(chatID int64) string {
	if label := service.settings.Chat.Allowed[chatID].Label; label != nil && strings.TrimSpace(*label) != "" {
		return strings.TrimSpace(*label)
	}
	return strconv.FormatInt(chatID, 10)
}

// askOwner is the ask_owner tool of the session active: it records the question with the asker of the running turn and
// posts it in the home thread. A turn forwards at most one question. The answer is what the agent reads.
func (service *Service) askOwner(ctx context.Context, key slotKey, active *slot, question string) string {
	question = strings.TrimSpace(question)
	if length := len([]rune(question)); length == 0 || length > questiondomain.MaxQuestionChars {
		return fmt.Sprintf("錯誤：question 要 1 到 %d 字。", questiondomain.MaxQuestionChars)
	}
	forwarded := "已轉給 " + service.salutation()
	active.asking.Lock()
	defer active.asking.Unlock()
	active.mutex.Lock()
	turn := active.running
	alreadyForwarded := turn != nil && turn.forwarded
	active.mutex.Unlock()
	markForwarded := func() {
		active.mutex.Lock()
		defer active.mutex.Unlock()
		turn.forwarded = true
	}
	switch {
	case turn == nil:
		return "錯誤：目前沒有要轉問的訊息。"
	case alreadyForwarded:
		return "錯誤：這次回覆已經轉問過一次。"
	case service.settings.Chat.GroupID == 0:
		return "錯誤：目前沒辦法轉問。"
	}
	service.Prune(ctx)
	pending, err := service.with.Questions.HasPending(ctx, key.chatID, question)
	if err != nil {
		slog.WarnContext(ctx, "could not look for the same question", "chat_id", key.chatID, "error", err)
		return "錯誤：目前沒辦法轉問。"
	}
	if pending {
		markForwarded()
		return forwarded
	}
	now := service.with.Now()
	if !service.limits.notice(key.chatID, now) {
		return "錯誤：這個群組轉問太頻繁，稍後再試。"
	}
	var thread *int64
	if number, err := strconv.ParseInt(key.threadID, 10, 64); err == nil {
		thread = &number
	}
	id, err := service.with.Questions.Create(ctx, questiondomain.Question{
		ChatID: key.chatID, ThreadID: thread, AskerName: turn.asker, AskerMessageID: turn.messageID, Text: question,
	}, now)
	if errors.Is(err, questiondomain.ErrTooMany) {
		return "錯誤：這個群組待回覆的問題已經太多。"
	}
	if err != nil {
		slog.ErrorContext(ctx, "could not store a coworker question", "chat_id", key.chatID, "error", err)
		return "錯誤：目前沒辦法轉問。"
	}
	notice := fmt.Sprintf("❓ %s %s 問：\n%s", service.groupName(key.chatID), turn.asker, question)
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{
		{Text: "↩ 回覆", CallbackData: buttonData(actionReply, id)},
		{Text: "🙈 不用回", CallbackData: buttonData(actionDismiss, id)},
	}}}
	messageID, err := service.with.Bot.SendInlineKeyboard(hometopic.To(ctx, hometopic.Inbox), service.settings.Chat.GroupID, service.settings.Chat.HomeThreadID, notice, keyboard)
	if err != nil {
		slog.ErrorContext(ctx, "could not forward a coworker question", "chat_id", key.chatID, "error", err)
		if _, err := service.with.Questions.Dismiss(ctx, id, now); err != nil {
			slog.WarnContext(ctx, "could not set the unsent question aside", "question_id", id, "error", err)
		}
		return "錯誤：目前沒辦法轉問。"
	}
	if err := service.with.Questions.SetNotice(ctx, id, service.settings.Chat.GroupID, messageID); err != nil {
		slog.ErrorContext(ctx, "could not record the notice of a coworker question", "question_id", id, "error", err)
	}
	markForwarded()
	return forwarded
}

// HandleOwnerReply posts the answer when message is the owner replying to a forwarded question in the home chat;
// handled is false for any other message, which then goes where it would have gone.
func (service *Service) HandleOwnerReply(ctx context.Context, message chat.IncomingMessage) (handled bool) {
	if message.ReplyToMessageID == nil || message.SenderID != strconv.FormatInt(service.settings.Chat.AdminID, 10) ||
		message.ConversationID != strconv.FormatInt(service.settings.Chat.GroupID, 10) || command.LooksLikeCommand(message.Text) {
		return false
	}
	replyTo, err := strconv.ParseInt(*message.ReplyToMessageID, 10, 64)
	if err != nil {
		return false
	}
	question, err := service.with.Questions.ByNotice(ctx, service.settings.Chat.GroupID, replyTo)
	if err != nil {
		if !errors.Is(err, questiondomain.ErrNotFound) {
			slog.WarnContext(ctx, "could not look for the question of a reply", "error", err)
		}
		return false
	}
	text := strings.TrimSpace(message.Text)
	_, isCoworker := service.group(question.ChatID)
	switch {
	case question.Status == questiondomain.StatusAnswered:
		service.say(ctx, message, ownerAnswered)
	case question.Status == questiondomain.StatusDismissed:
		service.say(ctx, message, ownerDismissed)
	case message.Attachment != nil || len(message.Album) > 0 || text == "":
		service.say(ctx, message, ownerTextOnly)
	case len([]rune(text)) > questiondomain.MaxAnswerChars:
		service.say(ctx, message, ownerTooLong)
	case !isCoworker:
		service.say(ctx, message, ownerNotCoworker)
	default:
		service.post(ctx, message, question, text)
	}
	return true
}

// post claims the question, sends the answer to the asker and confirms it in the home thread.
func (service *Service) post(ctx context.Context, message chat.IncomingMessage, question questiondomain.Question, text string) {
	claimed, err := service.with.Questions.Answer(ctx, question.ID, text, service.with.Now())
	if err != nil {
		slog.ErrorContext(ctx, "could not claim a coworker question", "question_id", question.ID, "error", err)
		service.say(ctx, message, ownerSendFailed)
		return
	}
	if !claimed {
		service.say(ctx, message, ownerAnswered)
		return
	}
	if _, err := service.with.Bot.SendReply(ctx, question.ChatID, question.ThreadID, question.AskerMessageID, service.salutation()+" 回覆："+text); err != nil {
		slog.ErrorContext(ctx, "could not post the answer back", "question_id", question.ID, "error", err)
		if err := service.with.Questions.Reopen(ctx, question.ID); err != nil {
			slog.ErrorContext(ctx, "could not reopen a coworker question", "question_id", question.ID, "error", err)
		}
		service.say(ctx, message, ownerSendFailed)
		return
	}
	confirmation := "✅ 已貼回 " + service.groupName(question.ChatID) + "。"
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{}}
	if access, _ := service.group(question.ChatID); len(access.MemoryTags) > 0 {
		keyboard.InlineKeyboard = [][]telegram.InlineKeyboardButton{{
			{Text: "📝 記下來（" + access.MemoryTags[0] + "）", CallbackData: buttonData(actionMemo, question.ID)},
		}}
	}
	if _, err := service.with.Bot.SendInlineKeyboard(hometopic.To(ctx, hometopic.Inbox), service.settings.Chat.GroupID, service.settings.Chat.HomeThreadID, confirmation, keyboard); err != nil {
		slog.WarnContext(ctx, "could not confirm the posted answer", "question_id", question.ID, "error", err)
	}
}

// Press answers a press of a button whose data starts with ButtonPrefix; only the owner, in the home chat, does
// anything.
func (service *Service) Press(ctx context.Context, query telegram.CallbackQuery) {
	answer := func(text string, alert bool) {
		if err := service.with.Bot.AnswerCallbackQuery(ctx, query.ID, text, alert); err != nil {
			slog.WarnContext(ctx, "could not answer a coworker button", "error", err)
		}
	}
	if query.Message == nil || query.From.ID != service.settings.Chat.AdminID || query.Message.Chat.ID != service.settings.Chat.GroupID {
		answer(pressNotOwner, true)
		return
	}
	action, rest, _ := strings.Cut(strings.TrimPrefix(query.Data, ButtonPrefix), ":")
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || action == actionDone {
		answer("", false)
		return
	}
	question, err := service.with.Questions.Get(ctx, id)
	if err != nil {
		answer(pressStale, false)
		return
	}
	messageID := query.Message.MessageID
	isNotice := question.NoticeMessageID != nil && *question.NoticeMessageID == messageID &&
		question.NoticeChatID != nil && *question.NoticeChatID == query.Message.Chat.ID
	done := func(label string) {
		keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{{Text: label, CallbackData: buttonData(actionDone, id)}}}}
		if err := service.with.Bot.EditReplyMarkup(ctx, query.Message.Chat.ID, messageID, keyboard); err != nil {
			slog.WarnContext(ctx, "could not update the buttons of a coworker question", "error", err)
		}
	}
	switch {
	case action == actionReply && isNotice && question.Status == questiondomain.StatusPending:
		answer(pressReplyHint, true)
	case action == actionDismiss && isNotice:
		dismissed, err := service.with.Questions.Dismiss(ctx, id, service.with.Now())
		if err != nil || !dismissed {
			answer(ownerAnswered, false)
			return
		}
		answer(pressDismissed, false)
		done("🙈 不用回")
	case action == actionReply && isNotice:
		answer(ownerAnswered, false)
	case action == actionMemo && question.Status == questiondomain.StatusAnswered && question.Answer != nil:
		text, saved := service.remember(ctx, question)
		answer(text, !saved)
		if saved {
			done("📝 已記下")
		}
	default:
		answer(pressStale, false)
	}
}

// remember saves the answer of the owner as a global memory with the first tag of the group, once per question. The
// question of the coworker is only the title.
func (service *Service) remember(ctx context.Context, question questiondomain.Question) (string, bool) {
	access, isCoworker := service.group(question.ChatID)
	if !isCoworker || len(access.MemoryTags) == 0 {
		return pressGroupChanged, false
	}
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.remembered[question.ID] {
		return pressSaved, true
	}
	if err := service.with.Memories.Save(ctx, memoryTitle(question.Text), *question.Answer, access.MemoryTags[0]); err != nil {
		slog.ErrorContext(ctx, "could not remember a coworker answer", "question_id", question.ID, "error", err)
		return pressSaveFailed, false
	}
	service.remembered[question.ID] = true
	return pressSaved, true
}
