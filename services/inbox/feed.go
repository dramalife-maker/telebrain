// Package inbox captures the messages the user account observes into per-chat JSONL files and serves the inbox test feed.
package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"telebrain/domain/userclient"
)

// errFeedUnavailable is what the features that need a live user client answer in feed mode.
var errFeedUnavailable = errors.New("user client 不可用（inbox test feed 模式）")

// DefaultStallGrace is how long the feed may take beyond the idle limit to answer before the stream counts as stalled.
const DefaultStallGrace = 2 * time.Second

// FeedOptions tune a feed connector; the zero value is the production tuning.
type FeedOptions struct {
	HTTP       *http.Client
	StallGrace time.Duration
}

// NewFeedConnector is the userclient.Connect that long-polls the test feed at base instead of using MTProto. Only the
// host of base is logged.
func NewFeedConnector(base *url.URL, options FeedOptions) userclient.Connect {
	if options.HTTP == nil {
		options.HTTP = &http.Client{}
	}
	if options.StallGrace <= 0 {
		options.StallGrace = DefaultStallGrace
	}
	slog.Warn("TELEBRAIN_INBOX_TEST_FEED_URL 覆寫收件匣收訊", "host", base.Hostname())
	return func(context.Context) (userclient.Source, error) {
		return &feedSource{base: base, options: options}, nil
	}
}

// feedSource is one connection to the feed.
type feedSource struct {
	base     *url.URL
	options  FeedOptions
	offset   int64
	operator *userclient.Operator
	pending  []userclient.Observed
}

// feedMessage is a message of GET /v1/updates, the fields of the Rust observed message.
type feedMessage struct {
	MessageID         int64   `json:"message_id"`
	ChatID            int64   `json:"chat_id"`
	IsGroup           bool    `json:"is_group"`
	Outgoing          bool    `json:"outgoing"`
	From              *string `json:"from"`
	FromID            int64   `json:"from_id"`
	Date              string  `json:"date"`
	ChatTitle         *string `json:"chat_title"`
	ThreadID          *int32  `json:"thread_id"`
	ThreadTitle       *string `json:"thread_title"`
	Text              *string `json:"text"`
	MediaKind         *string `json:"media_kind"`
	MediaFileName     *string `json:"media_file_name"`
	ReplyTo           *int64  `json:"reply_to"`
	MentionsOperator  bool    `json:"mentions_operator"`
	RepliesToOperator bool    `json:"replies_to_operator"`
}

func (message feedMessage) observed() userclient.Observed {
	return userclient.Observed{
		MessageID: message.MessageID, ChatID: message.ChatID, IsGroup: message.IsGroup, Outgoing: message.Outgoing, From: message.From, FromID: message.FromID,
		Date: message.Date, ChatTitle: message.ChatTitle, ThreadID: message.ThreadID, ThreadTitle: message.ThreadTitle, Text: message.Text,
		MediaKind: message.MediaKind, MediaFileName: message.MediaFileName, ReplyTo: message.ReplyTo,
		MentionsOperator: message.MentionsOperator, RepliesToOperator: message.RepliesToOperator,
	}
}

func (source *feedSource) address(path string) string {
	return source.base.ResolveReference(&url.URL{Path: path}).String()
}

func (source *feedSource) Operator(ctx context.Context) (userclient.Operator, error) {
	if source.operator != nil {
		return *source.operator, nil
	}
	response, err := source.get(ctx, source.address("v1/operator"), source.options.HTTP)
	if err != nil {
		return userclient.Operator{}, fmt.Errorf("feed operator: %w", err)
	}
	defer response.Body.Close()
	var body struct {
		UserID   int64   `json:"user_id"`
		Username *string `json:"username"`
		Name     string  `json:"name"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return userclient.Operator{}, fmt.Errorf("feed operator JSON: %w", err)
	}
	operator := userclient.Operator{UserID: body.UserID, Username: body.Username, Name: body.Name}
	source.operator = &operator
	return operator, nil
}

func (source *feedSource) Dialogs(context.Context) ([]userclient.Dialog, error) {
	return nil, errFeedUnavailable
}

func (source *feedSource) Next(ctx context.Context, idle time.Duration) (userclient.Item, error) {
	if len(source.pending) == 0 {
		if err := source.poll(ctx, idle); err != nil {
			return userclient.Item{}, err
		}
		if len(source.pending) == 0 {
			return userclient.Item{}, nil
		}
	}
	message := source.pending[0]
	source.pending = source.pending[1:]
	source.fillMention(&message)
	return userclient.Item{Message: &message}, nil
}

// poll asks the feed for the updates after the saved offset and queues them.
func (source *feedSource) poll(ctx context.Context, idle time.Duration) error {
	query := url.Values{"offset": {strconv.FormatInt(source.offset, 10)}, "timeout": {strconv.FormatInt(max(int64(idle/time.Second), 1), 10)}}
	target := source.address("v1/updates") + "?" + query.Encode()
	client := *source.options.HTTP
	client.Timeout = idle + source.options.StallGrace
	response, err := source.get(ctx, target, &client)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var timeout interface{ Timeout() bool }
		if errors.As(err, &timeout) && timeout.Timeout() {
			return &userclient.StallError{Idle: idle}
		}
		return fmt.Errorf("feed updates: %w", err)
	}
	defer response.Body.Close()
	var body struct {
		Messages   []feedMessage `json:"messages"`
		NextOffset int64         `json:"next_offset"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return fmt.Errorf("feed updates JSON: %w", err)
	}
	source.offset = body.NextOffset
	for _, message := range body.Messages {
		source.pending = append(source.pending, message.observed())
	}
	return nil
}

func (source *feedSource) get(ctx context.Context, target string, client *http.Client) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		response.Body.Close()
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return response, nil
}

// fillMention marks an incoming group message whose text names the operator's username, ignoring letter case.
func (source *feedSource) fillMention(message *userclient.Observed) {
	if !message.IsGroup || message.Outgoing || source.operator == nil || source.operator.Username == nil || message.Text == nil {
		return
	}
	if strings.Contains(strings.ToLower(*message.Text), strings.ToLower("@"+*source.operator.Username)) {
		message.MentionsOperator = true
	}
}

func (source *feedSource) Close() {}

var (
	_ userclient.Live   = (*feedSource)(nil)
	_ userclient.Sender = (*feedSource)(nil)
)

// FetchDocument implements userclient.Live; the feed has no documents.
func (source *feedSource) FetchDocument(context.Context, userclient.DocumentRef, string) error {
	return errFeedUnavailable
}

// TopicTitle implements userclient.Live; the feed names no topics.
func (source *feedSource) TopicTitle(context.Context, int64, int) (string, bool, error) {
	return "", false, nil
}

// feedSend is the body of POST /v1/send of the test feed: what the owner's account would send.
type feedSend struct {
	ChatID  int64  `json:"chat_id"`
	TopicID *int   `json:"topic_id,omitempty"`
	ReplyTo int64  `json:"reply_to"`
	Text    string `json:"text"`
}

// feedSendAnswer is the answer of the feed to a send: the new message id, or the Telegram error to simulate.
type feedSendAnswer struct {
	MessageID        int64  `json:"message_id"`
	Error            string `json:"error"`
	FloodWaitSeconds int    `json:"flood_wait_seconds"`
}

// SendText implements userclient.Sender by handing the message to the test feed, never to Telegram.
func (source *feedSource) SendText(ctx context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error) {
	encoded, err := json.Marshal(feedSend{ChatID: chatID, TopicID: topicID, ReplyTo: replyTo, Text: text})
	if err != nil {
		return 0, fmt.Errorf("feed send JSON: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, source.address("v1/send"), bytes.NewReader(encoded))
	if err != nil {
		return 0, fmt.Errorf("feed send request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := source.options.HTTP.Do(request)
	if err != nil {
		return 0, fmt.Errorf("feed send: %w", err)
	}
	defer response.Body.Close()
	var answer feedSendAnswer
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		return 0, fmt.Errorf("feed send answer JSON: %w", err)
	}
	switch {
	case answer.FloodWaitSeconds > 0:
		return 0, &userclient.FloodWaitError{Seconds: answer.FloodWaitSeconds}
	case answer.Error == "peer_flood":
		return 0, &userclient.PeerFloodError{}
	case response.StatusCode != http.StatusOK || answer.MessageID == 0:
		return 0, fmt.Errorf("feed send: HTTP %d", response.StatusCode)
	}
	return answer.MessageID, nil
}
