// Package userclient holds the rules of the Telegram user account (MTProto) that feeds the inbox: the login steps, the
// messages the account observes, the recent dialogs and the retry budget of its session.
package userclient

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// SessionFileName is the file under the data directory that keeps the session of the user account. It is not the name
// the former Rust implementation used, whose file is in another format.
const SessionFileName = "telegram_user.gotd.session"

// FormerSessionFileName is the name this implementation used before SessionFileName; the former Rust implementation
// kept its own, incompatible session under it.
const FormerSessionFileName = "telegram_user.session"

// Texts of a failed login, as shown in the settings page.
const (
	MessageMissingFields   = "api_id、api_hash、phone 皆必填"
	MessageNoCodeRequested = "尚未送出登入碼請求"
	MessageNoPasswordStep  = "目前不需要 2FA 密碼"
	MessageNoLogin         = "沒有進行中的登入"
	MessageInvalidCode     = "驗證碼無效"
	MessageSignUpRequired  = "此手機號碼尚未在官方 Telegram App 註冊，請先以官方 App 註冊後再登入"
	MessageInvalidPassword = "2FA 密碼錯誤"
	MessageNetworkPrefix   = "連線 Telegram 失敗"
	MessageNotAuthorized   = "尚未完成登入"
	MessageHashRequired    = "api_hash 必填"
	// AlertSessionLost is sent once to the home chat when the session cannot be reopened any more.
	AlertSessionLost = "Inbox user-client session 失效，請至設定頁重新登入。"
)

// LoginError is a failed login step; its message is shown as it is.
type LoginError struct{ Message string }

// Error implements error.
func (err *LoginError) Error() string { return err.Message }

// Failure is a LoginError with the given message.
func Failure(message string) error { return &LoginError{Message: message} }

// Outcome is how a code submission ended.
type Outcome int

// Outcomes of SubmitCode.
const (
	// Authorized is a code that completed the login.
	Authorized Outcome = iota
	// PasswordRequired is a code that was accepted but needs the cloud password next.
	PasswordRequired
)

// Login is the MTProto side of one login attempt: the code request, the code, the 2FA password and the session file.
type Login interface {
	// RequestCode asks Telegram to send a login code to phone and starts a session that is written to sessionPath.
	RequestCode(ctx context.Context, apiID int32, apiHash, phone, sessionPath string) error
	// SubmitCode signs in with the code.
	SubmitCode(ctx context.Context, code string) (Outcome, error)
	// SubmitPassword completes a login that needed the cloud password.
	SubmitPassword(ctx context.Context, password string) error
	// Finish makes sure the authorized session is saved at sessionPath and releases the connection.
	Finish(ctx context.Context, sessionPath string) error
	// Close releases the connection of an attempt that was abandoned.
	Close()
}

// LoginFactory creates the Login of a new attempt.
type LoginFactory func() Login

// Observed is a message the user account saw, with the fields of the Rust observed message.
type Observed struct {
	MessageID int64
	ChatID    int64
	IsGroup   bool
	Outgoing  bool
	From      *string
	// FromID is the Telegram user id of the sender of an incoming message; 0 when unknown.
	FromID int64
	// Date is RFC 3339 with a numeric offset.
	Date          string
	ChatTitle     *string
	ThreadID      *int32
	ThreadTitle   *string
	Text          *string
	MediaKind     *string
	MediaFileName *string
	// MediaTTLSeconds is how long the media of a self-destructing message stays; 0 for any other.
	MediaTTLSeconds int
	ReplyTo         *int64
	// Mentioned is the flag Telegram puts on an incoming message that mentions the user or replies to them.
	Mentioned bool
	// HasAt says that the text holds an "@"; EntityKinds are the kinds of the entities of the text, such as "mention".
	HasAt       bool
	EntityKinds []string
	// Rich says that the message is a rich message; its Text is then read from the blocks when the message has none.
	Rich bool
	// MentionsOperator is true for an incoming message that mentions the user; RepliesToOperator for one that replies to
	// them without mentioning them.
	MentionsOperator  bool
	RepliesToOperator bool
}

// Operator is the logged-in user.
type Operator struct {
	UserID   int64
	Username *string
	// Name is the first and last name; empty when unknown.
	Name string
}

// Dialog is one entry of the recent conversations of the user account.
type Dialog struct {
	ChatID  int64
	Title   *string
	IsGroup bool
}

// Consumer takes the messages the user account observes. Observe must return quickly: it runs on the queue between
// the update pump and the inbox, never on the pump itself.
type Consumer interface {
	Observe(ctx context.Context, message Observed)
}

// ErrStreamEnded is an update stream that ended without an error.
var ErrStreamEnded = errors.New("update stream ended")

// StallError is an update stream that made no progress for the idle limit.
type StallError struct{ Idle time.Duration }

// Error implements error.
func (err *StallError) Error() string { return "update stream idle stall (" + err.Idle.String() + ")" }

// Item is what a Source delivers: a message, or only the sign that the stream is alive when Message is nil.
type Item struct {
	Message *Observed
}

// Source is one connection of the user account: its identity, its recent dialogs and its updates.
type Source interface {
	Operator(ctx context.Context) (Operator, error)
	// Dialogs lists the recent dialogs; it never runs on the update pump.
	Dialogs(ctx context.Context) ([]Dialog, error)
	// Next waits for the next update at most idle. A *StallError is an idle stream, ErrStreamEnded a normal end and any
	// other error a failure that counts against the retry budget.
	Next(ctx context.Context, idle time.Duration) (Item, error)
	// Close releases the connection.
	Close()
}

// DocumentRef says which document of a dialog is wanted, as the bot API described the message that carried it.
type DocumentRef struct {
	// DialogID is the Bot API dialog id of the conversation.
	DialogID int64
	// MessageID is the id the bot API gave the message; it names the message only in a channel or a supergroup, where
	// the ids are shared by all accounts.
	MessageID int64
	// SenderID, SentAt, FileName and Size recognize the message in a private chat or a basic group, where the user
	// account numbers the messages by itself. A zero SentAt, an empty FileName or a zero Size cannot match.
	SenderID int64
	SentAt   time.Time
	FileName string
	Size     int64
}

// Live is the connection of the user account while the receive task runs, as the parts beside the task use it. Dialog ids
// are Bot API dialog ids.
type Live interface {
	// FetchDocument writes the document ref names to path, creating it. It fails rather than write a document it cannot
	// show to belong to that dialog and to be the one the ref describes.
	FetchDocument(ctx context.Context, ref DocumentRef, path string) error
	// TopicTitle returns the title of forum topic topicID in dialog dialogID; found is false when the dialog has no
	// usable title for that topic.
	TopicTitle(ctx context.Context, dialogID int64, topicID int) (title string, found bool, err error)
}

// PhotoLive is a Live connection that can also download the photos of the messages the account has observed.
type PhotoLive interface {
	// FetchPhoto writes the photo of message messageID of dialog dialogID to path, creating it. messageID is the id the
	// account gave the message. A photo over limit bytes is an error and nothing is written.
	FetchPhoto(ctx context.Context, dialogID, messageID, limit int64, path string) error
}

// DialogCursor is where the next page of the account's dialogs starts: the position of the last dialog read. OffsetPeerID
// is a Bot API dialog id.
type DialogCursor struct {
	OffsetDate   int
	OffsetID     int
	OffsetPeerID int64
}

// DialogPage is one page of the account's dialogs, newest first. Next is nil on the last page.
type DialogPage struct {
	Dialogs []Dialog
	Next    *DialogCursor
}

// FloodWaitError is a Telegram request refused until Seconds have passed.
type FloodWaitError struct{ Seconds int }

// Error implements error.
func (err *FloodWaitError) Error() string {
	return fmt.Sprintf("Telegram 要求等待 %d 秒後再試", err.Seconds)
}

// PeerFloodError is Telegram's PEER_FLOOD: the account may not start conversations or send to others for now.
type PeerFloodError struct{}

// Error implements error.
func (*PeerFloodError) Error() string { return "Telegram 暫時限制這個帳號發訊" }

// ErrNotConnected is a request that needs the live connection of the user account while there is none.
var ErrNotConnected = errors.New("the user client is not connected")

// ErrSelfDestructingPhoto is the photo of a message with a self-destruct timer, which is never downloaded.
var ErrSelfDestructingPhoto = errors.New("the photo is self-destructing")

// Sender sends messages from the user account.
type Sender interface {
	// SendText sends text from the account to dialog chatID (a Bot API dialog id), into forum topic topicID when it is
	// not nil, as a reply to message replyTo (0 is no reply), and returns the id of the new message. A flood wait is a
	// *FloodWaitError, PEER_FLOOD a *PeerFloodError and a missing connection ErrNotConnected.
	SendText(ctx context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error)
}

// DialogPager reads all the dialogs of the account, a page at a time; a Live connection may implement it.
type DialogPager interface {
	// DialogPage reads at most limit dialogs after cursor, or from the newest when cursor is nil. A flood wait is a
	// *FloodWaitError.
	DialogPage(ctx context.Context, cursor *DialogCursor, limit int) (DialogPage, error)
}

// Connect opens a Source on the saved session.
type Connect func(ctx context.Context) (Source, error)
