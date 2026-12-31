package inbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"telebrain/domain/entityref"
	"telebrain/domain/hometopic"
	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// Texts of the button answers.
const (
	answerNotAllowed = "你沒有權限操作這個按鈕"
	answerFailed     = "加入待辦失敗，請到控制台查看"
	noThreadKey      = "_"
	answerLimit500   = 200
)

// Home is where the bot sends the confirmation lists and the failure notices.
type Home struct {
	ChatID   int64
	ThreadID *int64
}

// BotConfirmer sends the confirmation list to the home with an add and a dismiss button for every candidate.
type BotConfirmer struct {
	Client *telegram.Client
	Home   Home
}

// Send implements Confirmer.
func (confirmer BotConfirmer) Send(ctx context.Context, list domain.ConfirmList) error {
	body := list.Header
	rows := make([][]telegram.InlineKeyboardButton, 0, len(list.Entries))
	for _, entry := range list.Entries {
		body += "\n\n" + entry.Text
		key := ThreadKeyOf(entry.ThreadID)
		rows = append(rows, []telegram.InlineKeyboardButton{
			{Text: "進 todo", CallbackData: ButtonData("add", entry.ChatID, key, entry.MessageID)},
			{Text: "略過", CallbackData: ButtonData("dismiss", entry.ChatID, key, entry.MessageID)},
		})
	}
	_, err := confirmer.Client.SendInlineKeyboard(hometopic.To(ctx, hometopic.Todos), confirmer.Home.ChatID, confirmer.Home.ThreadID, body, telegram.InlineKeyboardMarkup{InlineKeyboard: rows})
	return err
}

// BotNotifier sends plain notices to the home.
type BotNotifier struct {
	Client *telegram.Client
	Home   Home
}

// Notify sends text to the home.
func (notifier BotNotifier) Notify(ctx context.Context, text string) error {
	return notifier.Client.SendMessage(ctx, notifier.Home.ChatID, notifier.Home.ThreadID, text)
}

// Tell sends a text of the group summaries to the home without a sound.
func (notifier BotNotifier) Tell(ctx context.Context, text string) error {
	_, err := notifier.Client.SendQuietly(hometopic.To(ctx, hometopic.Summaries), notifier.Home.ChatID, notifier.Home.ThreadID, text)
	return err
}

// ThreadKeyOf is the thread part of a button's data: the topic id, or _.
func ThreadKeyOf(threadID *string) string {
	if threadID == nil {
		return noThreadKey
	}
	return *threadID
}

// ButtonData is the callback data of a confirmation button: inbox:<action>:<chat>:<thread or _>:<message>.
func ButtonData(action string, chatID int64, threadKey string, messageID int64) string {
	return fmt.Sprintf("inbox:%s:%d:%s:%d", action, chatID, threadKey, messageID)
}

// Press is a parsed button press.
type Press struct {
	Action    string
	ChatID    int64
	ThreadKey string
	MessageID int64
}

// ParseButtonData reads the callback data of an inbox button; ok is false for any other data.
func ParseButtonData(data string) (Press, bool) {
	parts := strings.SplitN(data, ":", 5)
	if len(parts) != 5 || parts[0] != "inbox" || (parts[1] != "add" && parts[1] != "dismiss" && parts[1] != "done") {
		return Press{}, false
	}
	chatID, chatErr := strconv.ParseInt(parts[2], 10, 64)
	messageID, messageErr := strconv.ParseInt(parts[4], 10, 64)
	if chatErr != nil || messageErr != nil {
		return Press{}, false
	}
	key := parts[3]
	if key == noThreadKey {
		key = ""
	}
	return Press{Action: parts[1], ChatID: chatID, ThreadKey: key, MessageID: messageID}, true
}

// Adder adds the candidate of a message to the todos.
type Adder interface {
	HandleByKey(ctx context.Context, chatID int64, threadKey string, messageID int64) (string, error)
}

// Dismisser sets the candidate of a message aside.
type Dismisser interface {
	HandleByKey(ctx context.Context, chatID int64, threadKey string, messageID int64) error
}

// BotAnswerer is the part of the Bot API a button press needs.
type BotAnswerer interface {
	AnswerCallbackQuery(ctx context.Context, queryID, text string, showAlert bool) error
	EditReplyMarkup(ctx context.Context, chatID, messageID int64, keyboard telegram.InlineKeyboardMarkup) error
}

// Buttons answers the presses of the confirmation buttons.
type Buttons struct {
	Add     Adder
	Dismiss Dismisser
	// Advice and AdviceAccept answer the buttons under the notices of advice; without them those presses are answered as
	// not running. AdviceDismiss answers the two dismiss buttons; without it those presses are answered as not running.
	Advice        AdviceReader
	AdviceAccept  AdviceAcceptor
	AdviceDismiss AdviceDismisser
	// AdviceMemo answers the button that saves the memo of an advice; without it that press is answered as not running.
	AdviceMemo AdviceMemoSaver
	// AutoAsk answers the button that pauses automatic asking; without it that press is answered as not running.
	AutoAsk AutoAskPauser
	// Habits answers the buttons of the habit proposals; without it those presses are answered as not running.
	Habits HabitPresser
	// Tracking answers the buttons of the tracking reminders and nudge drafts, and TrackingSend sends a nudge; without
	// them those presses are answered as not running.
	Tracking     TrackingPresser
	TrackingSend AdviceSender
	// Settings names the owner, the one presser the tracking and memo buttons act for; without it they are answered as
	// not running.
	Settings settingsdomain.Repository
}

// HabitPresser decides a habit proposal for the owner; *HabitRunner implements it.
type HabitPresser interface {
	Press(ctx context.Context, press HabitPress) (answer string, alert bool)
}

// AutoAskPauser pauses automatic asking for the owner.
type AutoAskPauser interface {
	// PauseFrom pauses it when presserID is the owner and returns the answer to show; ok is false for anyone else.
	PauseFrom(ctx context.Context, presserID int64) (answer string, ok bool)
}

// reply is the answer to a press: the toast, whether it is a pop-up, and the label that replaces the pressed row ("" keeps it).
type reply struct {
	text  string
	alert bool
	label string
}

// HandleButtonPress answers one press of a button of the bot's messages, as Handle does through the bot client.
func (buttons *Buttons) HandleButtonPress(ctx context.Context, bot *telegram.Client, allowlist *telegram.Allowlist, query telegram.CallbackQuery) {
	buttons.Handle(ctx, bot, allowlist, query)
}

// Handle answers one press: a user who is not allowed in the chat is refused, an inbox button is run through the
// add or dismiss use case and answered, and the pressed row becomes a status button. Other buttons are ignored.
func (buttons *Buttons) Handle(ctx context.Context, bot BotAnswerer, allowlist *telegram.Allowlist, query telegram.CallbackQuery) {
	var chatID int64
	if query.Message != nil {
		chatID = query.Message.Chat.ID
	}
	if query.Message == nil || !allowlist.AdmitPresser(chatID, query.From.ID) {
		answer(ctx, bot, query.ID, answerNotAllowed, false)
		return
	}
	if query.Data == PauseAutoAskData {
		buttons.handlePause(ctx, bot, query)
		return
	}
	if strings.HasPrefix(query.Data, habitDataPrefix) {
		buttons.handleHabit(ctx, bot, query)
		return
	}
	if strings.HasPrefix(query.Data, trackDataPrefix) {
		if press, valid := ParseTrackingData(query.Data); valid {
			buttons.handleTracking(ctx, bot, query, press)
			return
		}
		answer(ctx, bot, query.ID, "", false)
		return
	}
	if strings.HasPrefix(query.Data, adviceDataPrefix) {
		if action, id, valid := parseAdviceData(query.Data); valid {
			buttons.handleAdvice(ctx, bot, query, action, id)
			return
		}
		answer(ctx, bot, query.ID, "", false)
		return
	}
	press, isInbox := ParseButtonData(query.Data)
	if !isInbox {
		answer(ctx, bot, query.ID, "", false)
		return
	}
	result := buttons.run(ctx, press)
	answer(ctx, bot, query.ID, result.text, result.alert)
	if result.label == "" || query.Message.ReplyMarkup == nil {
		return
	}
	keyboard, found := replaceRow(*query.Message.ReplyMarkup, query.Data, result.label, press)
	if !found {
		return
	}
	if err := bot.EditReplyMarkup(ctx, chatID, query.Message.MessageID, keyboard); err != nil {
		slog.WarnContext(ctx, "could not update the inbox keyboard", "error", err)
	}
}

func answer(ctx context.Context, bot BotAnswerer, queryID, text string, alert bool) {
	runes := []rune(text)
	if len(runes) > answerLimit500 {
		text = string(runes[:answerLimit500-1]) + "…"
	}
	if err := bot.AnswerCallbackQuery(ctx, queryID, text, alert); err != nil {
		slog.WarnContext(ctx, "could not answer the inbox button", "error", err)
	}
}

// run performs the press and maps the outcome to the answer the Rust implementation gave.
func (buttons *Buttons) run(ctx context.Context, press Press) reply {
	var err error
	var reference string
	switch press.Action {
	case "add":
		reference, err = buttons.Add.HandleByKey(ctx, press.ChatID, press.ThreadKey, press.MessageID)
		if err == nil {
			shown := displayReference(reference)
			return reply{text: "已加入待辦 " + shown, label: "✅ 已加入待辦 " + shown}
		}
	case "dismiss":
		err = buttons.Dismiss.HandleByKey(ctx, press.ChatID, press.ThreadKey, press.MessageID)
		if err == nil {
			return reply{text: "已略過", label: "⏭ 已略過"}
		}
	default:
		return reply{text: "這則已處理過"}
	}
	switch {
	case errors.Is(err, domain.ErrAlreadyProcessed):
		return reply{text: "這則已處理過", label: "✔ 已處理過"}
	case errors.Is(err, domain.ErrProcessing), errors.Is(err, domain.ErrClaimLost):
		return reply{text: "處理中"}
	case errors.Is(err, domain.ErrCandidateNotFound), errors.Is(err, domain.ErrRecordNotFound):
		return reply{text: "找不到這則訊息"}
	default:
		slog.ErrorContext(ctx, "inbox button action failed", "error", err)
		return reply{text: answerFailed, alert: true}
	}
}

// displayReference shows a reference that is a plain todo number as T-N; any other reference is shown as it is.
func displayReference(reference string) string {
	if reference != "" && strings.Trim(reference, "0123456789") == "" {
		if id, err := strconv.ParseInt(reference, 10, 64); err == nil {
			return entityref.Format(entityref.Todo, id)
		}
	}
	return reference
}

// replaceRow swaps the row that holds the pressed button for one status button; found is false when no row holds it.
func replaceRow(keyboard telegram.InlineKeyboardMarkup, pressed, label string, press Press) (telegram.InlineKeyboardMarkup, bool) {
	done := telegram.InlineKeyboardButton{Text: label, CallbackData: ButtonData("done", press.ChatID, threadKeyText(press.ThreadKey), press.MessageID)}
	found := false
	rows := make([][]telegram.InlineKeyboardButton, 0, len(keyboard.InlineKeyboard))
	for _, row := range keyboard.InlineKeyboard {
		holds := false
		for _, button := range row {
			holds = holds || button.CallbackData == pressed
		}
		if holds {
			found = true
			rows = append(rows, []telegram.InlineKeyboardButton{done})
			continue
		}
		rows = append(rows, row)
	}
	return telegram.InlineKeyboardMarkup{InlineKeyboard: rows}, found
}

func threadKeyText(key string) string {
	if key == "" {
		return noThreadKey
	}
	return key
}

// handleHabit answers a press of a habit button.
func (buttons *Buttons) handleHabit(ctx context.Context, bot BotAnswerer, query telegram.CallbackQuery) {
	action, id, valid := parseHabitData(query.Data)
	switch {
	case !valid:
		answer(ctx, bot, query.ID, "", false)
	case buttons.Habits == nil:
		answer(ctx, bot, query.ID, answerNotRunning, false)
	default:
		text, alert := buttons.Habits.Press(ctx, HabitPress{PresserID: query.From.ID, Action: action, ID: id, ChatID: query.Message.Chat.ID, MessageID: query.Message.MessageID})
		answer(ctx, bot, query.ID, text, alert)
	}
}

// handlePause answers a press of the pause button: only the owner pauses; the answer is the same each time it is pressed.
func (buttons *Buttons) handlePause(ctx context.Context, bot BotAnswerer, query telegram.CallbackQuery) {
	if buttons.AutoAsk == nil {
		answer(ctx, bot, query.ID, answerNotRunning, false)
		return
	}
	text, ok := buttons.AutoAsk.PauseFrom(ctx, query.From.ID)
	if !ok {
		answer(ctx, bot, query.ID, answerNotAllowed, false)
		return
	}
	answer(ctx, bot, query.ID, text, false)
}
