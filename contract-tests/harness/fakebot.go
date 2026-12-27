package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Identity of the bot account the fake serves.
const (
	BotID       = 900001
	BotUsername = "contract_bot"
)

// maxLongPollSeconds caps getUpdates waits so tests fail fast when nothing arrives.
const maxLongPollSeconds = 2

// SentFilePart is one multipart file field from an outbound Bot API call.
type SentFilePart struct {
	FileName string
	Content  []byte
}

// SentDocument is one sendDocument call the bot under test made.
type SentDocument struct {
	ChatID   int64
	FileName string
	Caption  string
	Content  []byte
	Request  BotRequest
}

// BotRequest is one Bot API call the bot under test made.
type BotRequest struct {
	Method string
	Params map[string]any
	// ResultMessageID is the message_id returned for send*/edit* calls; 0 otherwise.
	ResultMessageID int64
	// FileParts maps multipart form field names to uploaded file bytes.
	FileParts map[string]SentFilePart
	// At is when the fake received the call.
	At time.Time
}

// Inbound is one update a test injected for the bot to receive.
type Inbound struct {
	At       time.Time
	UpdateID int64
	ChatID   string
	ThreadID string
	Text     string
}

// ChatID returns the chat_id parameter as a string, or "".
func (request BotRequest) ChatID() string { return formatParam(request.Params["chat_id"]) }

// MessageThreadID returns the message_thread_id parameter as a string, or "".
func (request BotRequest) MessageThreadID() string {
	return formatParam(request.Params["message_thread_id"])
}

// Name returns the name parameter (forum topic title), or "".
func (request BotRequest) Name() string { return formatParam(request.Params["name"]) }

// Text returns the text (or caption) parameter, or "".
func (request BotRequest) Text() string {
	if text := formatParam(request.Params["text"]); text != "" {
		return text
	}
	return formatParam(request.Params["caption"])
}

func formatParam(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	default:
		return fmt.Sprint(typed)
	}
}

// FakeFile is one document the fake Bot API serves through getFile and /file/.
type FakeFile struct {
	FileID       string
	FileUniqueID string
	FilePath     string
	Content      []byte
	FileName     string
	FailGetFile  bool
	FailDownload bool
}

// FakeBot is a fake Telegram Bot API served on loopback. Tests inject user
// updates with SendText and PressButton and inspect what the bot sent.
type FakeBot struct {
	server   *http.Server
	listener net.Listener

	mutex         sync.Mutex
	updateArrived *sync.Cond
	queuedUpdates []map[string]any
	nextUpdateID  int64
	nextMessageID int64
	nextTopicID   int64
	requests      []BotRequest
	inbound       []Inbound
	isClosed      bool
	pollCount     int
	polls         []map[string]any
	files         map[string]*FakeFile
	nextFileSeq   int64
	// topicsMode is has_topics_enabled of the bot; brokenTopics refuse every message and topicRefusal, when not empty,
	// is what createForumTopic fails with.
	topicsMode   bool
	brokenTopics map[string]bool
	topicRefusal string
}

// NewFakeBot starts the fake and stops it when the test ends.
func NewFakeBot(t testing.TB) *FakeBot {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for fake bot: %v", err)
	}
	bot := &FakeBot{
		listener: listener, nextUpdateID: 1, nextMessageID: 1000, nextTopicID: 5000,
		files: map[string]*FakeFile{}, nextFileSeq: 1, brokenTopics: map[string]bool{},
	}
	bot.updateArrived = sync.NewCond(&bot.mutex)
	bot.server = &http.Server{Handler: http.HandlerFunc(bot.serveHTTP), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = bot.server.Serve(listener) }()
	t.Cleanup(bot.Close)
	return bot
}

// SetTopicsMode turns the topics mode of private chats on or off, as BotFather does; it is off until then.
func (bot *FakeBot) SetTopicsMode(on bool) {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	bot.topicsMode = on
}

// BreakTopic makes every later message into a topic fail as Telegram does for a deleted one.
func (bot *FakeBot) BreakTopic(threadID string) {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	bot.brokenTopics[threadID] = true
}

// RefuseTopics makes createForumTopic fail with description; "" lets it work again.
func (bot *FakeBot) RefuseTopics(description string) {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	bot.topicRefusal = description
}

// refusal is the error a switched failure gives a call; "" is none. The caller holds the mutex.
func (bot *FakeBot) refusal(method string, params map[string]any) string {
	switch {
	case method == "createForumTopic":
		return bot.topicRefusal
	case strings.HasPrefix(method, "send") && bot.brokenTopics[formatParam(params["message_thread_id"])]:
		return "Bad Request: message thread not found"
	default:
		return ""
	}
}

// URL is the API base URL to hand to the executable.
func (bot *FakeBot) URL() string { return "http://" + bot.listener.Addr().String() }

// Close stops the server and releases pending long polls.
func (bot *FakeBot) Close() {
	bot.mutex.Lock()
	bot.isClosed = true
	bot.updateArrived.Broadcast()
	bot.mutex.Unlock()
	_ = bot.server.Close()
}

// ListRequests returns a copy of every recorded call.
func (bot *FakeBot) ListRequests() []BotRequest {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	return append([]BotRequest(nil), bot.requests...)
}

// ListRequestsTo returns every recorded call, of any method, addressed to chatID.
func (bot *FakeBot) ListRequestsTo(chatID int64) []BotRequest {
	var matching []BotRequest
	wantChatID := strconv.FormatInt(chatID, 10)
	for _, request := range bot.ListRequests() {
		if request.ChatID() == wantChatID {
			matching = append(matching, request)
		}
	}
	return matching
}

// ListDelivered returns the texts the bot put in front of chatID: sendMessage
// calls and editMessageText edits of earlier messages.
func (bot *FakeBot) ListDelivered(chatID int64) []BotRequest {
	var delivered []BotRequest
	for _, request := range bot.ListRequestsTo(chatID) {
		if request.Method == "sendMessage" || request.Method == "editMessageText" {
			delivered = append(delivered, request)
		}
	}
	return delivered
}

// WaitDelivered waits for a delivered text to chatID containing substring.
func (bot *FakeBot) WaitDelivered(t testing.TB, chatID int64, substring string, timeout time.Duration) BotRequest {
	t.Helper()
	var found BotRequest
	Eventually(t, timeout, fmt.Sprintf("text to %d containing %q", chatID, substring), func() bool {
		for _, request := range bot.ListDelivered(chatID) {
			if strings.Contains(request.Text(), substring) {
				found = request
				return true
			}
		}
		return false
	})
	return found
}

// CountPolls is how many getUpdates calls have arrived.
func (bot *FakeBot) CountPolls() int {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	return bot.pollCount
}

// ListPolls returns the parameters of every getUpdates call, oldest first.
func (bot *FakeBot) ListPolls() []map[string]any {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	return append([]map[string]any(nil), bot.polls...)
}

// ListRequestsNamed returns every recorded call whose method equals method.
func (bot *FakeBot) ListRequestsNamed(method string) []BotRequest {
	var matching []BotRequest
	for _, request := range bot.ListRequests() {
		if request.Method == method {
			matching = append(matching, request)
		}
	}
	return matching
}

// WaitRequestNamed waits for a recorded call of method addressed to chatID.
func (bot *FakeBot) WaitRequestNamed(t testing.TB, method string, chatID int64, timeout time.Duration) BotRequest {
	t.Helper()
	var found BotRequest
	wantChatID := strconv.FormatInt(chatID, 10)
	Eventually(t, timeout, fmt.Sprintf("%s for chat %d", method, chatID), func() bool {
		for _, request := range bot.ListRequestsNamed(method) {
			if request.ChatID() == wantChatID {
				found = request
				return true
			}
		}
		return false
	})
	return found
}

// ListSentDocuments returns outbound sendDocument calls for chatID (0 = all chats).
func (bot *FakeBot) ListSentDocuments(chatID int64) []SentDocument {
	want := ""
	if chatID != 0 {
		want = strconv.FormatInt(chatID, 10)
	}
	var docs []SentDocument
	for _, request := range bot.ListRequestsNamed("sendDocument") {
		if want != "" && request.ChatID() != want {
			continue
		}
		part := request.FileParts["document"]
		if part.FileName == "" {
			for _, candidate := range request.FileParts {
				part = candidate
				break
			}
		}
		parsedChat, _ := strconv.ParseInt(request.ChatID(), 10, 64)
		docs = append(docs, SentDocument{
			ChatID:   parsedChat,
			FileName: part.FileName,
			Caption:  request.Text(),
			Content:  append([]byte(nil), part.Content...),
			Request:  request,
		})
	}
	return docs
}

// WaitSentDocument waits for a sendDocument to chatID.
func (bot *FakeBot) WaitSentDocument(t testing.TB, chatID int64, timeout time.Duration) SentDocument {
	t.Helper()
	var found SentDocument
	Eventually(t, timeout, "sendDocument to "+strconv.FormatInt(chatID, 10), func() bool {
		docs := bot.ListSentDocuments(chatID)
		if len(docs) == 0 {
			return false
		}
		found = docs[len(docs)-1]
		return true
	})
	return found
}

// SendText injects a text message from userID in chatID and returns its message_id.
func (bot *FakeBot) SendText(chatID, userID int64, text string) int64 {
	messageID := bot.allocateMessageID()
	bot.enqueueUpdate(map[string]any{"message": map[string]any{
		"message_id": messageID,
		"date":       time.Now().Unix(),
		"chat":       buildChat(chatID),
		"from":       buildUser(userID),
		"text":       text,
	}})
	return messageID
}

// SendMention injects a group message that starts by mentioning the bot, followed by text, and returns its message_id.
func (bot *FakeBot) SendMention(chatID, userID int64, text string) int64 {
	messageID := bot.allocateMessageID()
	mention := "@" + BotUsername
	bot.enqueueUpdate(map[string]any{"message": map[string]any{
		"message_id": messageID,
		"date":       time.Now().Unix(),
		"chat":       buildChat(chatID),
		"from":       buildUser(userID),
		"text":       mention + " " + text,
		"entities":   []any{map[string]any{"type": "mention", "offset": 0, "length": len(mention)}},
	}})
	return messageID
}

// SendTextReply injects a text message that replies to replyToMessageID.
func (bot *FakeBot) SendTextReply(chatID, userID, replyToMessageID int64, text string) int64 {
	messageID := bot.allocateMessageID()
	bot.enqueueUpdate(map[string]any{"message": map[string]any{
		"message_id": messageID,
		"date":       time.Now().Unix(),
		"chat":       buildChat(chatID),
		"from":       buildUser(userID),
		"text":       text,
		"reply_to_message": map[string]any{
			"message_id": replyToMessageID,
			"date":       time.Now().Unix(),
			"chat":       buildChat(chatID),
		},
	}})
	return messageID
}

// SendTextInThread injects a text message from userID in topic threadID of chatID and returns its message_id.
func (bot *FakeBot) SendTextInThread(chatID, userID, threadID int64, text string) int64 {
	messageID := bot.allocateMessageID()
	bot.enqueueUpdate(map[string]any{"message": map[string]any{
		"message_id":        messageID,
		"message_thread_id": threadID,
		"is_topic_message":  true,
		"date":              time.Now().Unix(),
		"chat":              buildChat(chatID),
		"from":              buildUser(userID),
		"text":              text,
	}})
	return messageID
}

// SendForwardedText injects a text message with forward_origin (FYR prefix path).
func (bot *FakeBot) SendForwardedText(chatID, userID int64, text, forwardName string) int64 {
	messageID := bot.allocateMessageID()
	message := map[string]any{
		"message_id": messageID,
		"date":       time.Now().Unix(),
		"chat":       buildChat(chatID),
		"from":       buildUser(userID),
		"text":       text,
		"forward_origin": map[string]any{
			"type": "user",
			"date": time.Now().Unix(),
			"sender_user": map[string]any{
				"id":            int64(3003),
				"is_bot":        false,
				"first_name":    forwardName,
				"language_code": "zh-hant",
			},
		},
	}
	bot.enqueueUpdate(map[string]any{"message": message})
	return messageID
}

// PressButton injects an inline-button callback for message messageID in chatID.
func (bot *FakeBot) PressButton(chatID, userID, messageID int64, data string) {
	bot.enqueueUpdate(map[string]any{"callback_query": map[string]any{
		"id":            fmt.Sprintf("cb-%d", time.Now().UnixNano()),
		"from":          buildUser(userID),
		"chat_instance": "contract",
		"data":          data,
		"message": map[string]any{
			"message_id": messageID,
			"date":       time.Now().Unix(),
			"chat":       buildChat(chatID),
			"from":       buildBotUser(),
			"text":       "",
		},
	}})
}

// RegisterFile stores content under a new file_id for getFile / download.
func (bot *FakeBot) RegisterFile(t testing.TB, fileName string, content []byte) *FakeFile {
	t.Helper()
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	seq := bot.nextFileSeq
	bot.nextFileSeq++
	fileID := fmt.Sprintf("file-%d", seq)
	uniqueID := fmt.Sprintf("uniq-%d", seq)
	stored := &FakeFile{
		FileID: fileID, FileUniqueID: uniqueID,
		FilePath: fmt.Sprintf("documents/%s", fileID),
		Content:  append([]byte(nil), content...),
		FileName: fileName,
	}
	bot.files[fileID] = stored
	return stored
}

// SendDocument injects a document message; an empty fileName omits file_name.
// threadID 0 means no topic. Returns the message_id.
func (bot *FakeBot) SendDocument(chatID, userID, threadID int64, file *FakeFile, caption string) int64 {
	messageID := bot.allocateMessageID()
	document := map[string]any{
		"file_id": file.FileID, "file_unique_id": file.FileUniqueID,
		"file_size": len(file.Content),
	}
	if file.FileName != "" {
		document["file_name"] = file.FileName
	}
	message := map[string]any{
		"message_id": messageID,
		"date":       time.Now().Unix(),
		"chat":       buildChat(chatID),
		"from":       buildUser(userID),
		"document":   document,
	}
	if caption != "" {
		message["caption"] = caption
	}
	if threadID != 0 {
		message["message_thread_id"] = threadID
		message["is_topic_message"] = true
	}
	bot.enqueueUpdate(map[string]any{"message": message})
	return messageID
}

// SendPhoto injects a photo message whose largest size is file; the smaller size listed first names no file. A blank
// caption or mediaGroupID is omitted. Returns the message_id.
func (bot *FakeBot) SendPhoto(chatID, userID int64, file *FakeFile, caption, mediaGroupID string) int64 {
	messageID := bot.allocateMessageID()
	message := map[string]any{
		"message_id": messageID,
		"date":       time.Now().Unix(),
		"chat":       buildChat(chatID),
		"from":       buildUser(userID),
		"photo": []any{
			map[string]any{"file_id": "thumb-" + file.FileID, "file_unique_id": "thumb-" + file.FileUniqueID, "width": 90, "height": 90},
			map[string]any{"file_id": file.FileID, "file_unique_id": file.FileUniqueID, "width": 1280, "height": 960, "file_size": len(file.Content)},
		},
	}
	if caption != "" {
		message["caption"] = caption
	}
	if mediaGroupID != "" {
		message["media_group_id"] = mediaGroupID
	}
	bot.enqueueUpdate(map[string]any{"message": message})
	return messageID
}

func buildChat(chatID int64) map[string]any {
	chat := map[string]any{"id": chatID}
	if chatID > 0 {
		chat["type"] = "private"
		chat["first_name"] = "User"
	} else {
		chat["type"] = "supergroup"
		chat["title"] = "Group"
	}
	return chat
}

func buildUser(userID int64) map[string]any {
	return map[string]any{"id": userID, "is_bot": false, "first_name": "User" + strconv.FormatInt(userID, 10)}
}

func buildBotUser() map[string]any {
	return map[string]any{"id": BotID, "is_bot": true, "first_name": "Contract Bot", "username": BotUsername}
}

func (bot *FakeBot) allocateMessageID() int64 {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	messageID := bot.nextMessageID
	bot.nextMessageID++
	return messageID
}

func (bot *FakeBot) enqueueUpdate(update map[string]any) {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	update["update_id"] = bot.nextUpdateID
	bot.inbound = append(bot.inbound, describeInbound(update, bot.nextUpdateID))
	bot.nextUpdateID++
	bot.queuedUpdates = append(bot.queuedUpdates, update)
	bot.updateArrived.Broadcast()
}

// serveHTTP 處理 /bot<token>/<method> 與 /file/bot<token>/<path>；方法名比對不分首字母大小寫（teloxide 送 PascalCase）。
func (bot *FakeBot) serveHTTP(writer http.ResponseWriter, request *http.Request) {
	path := strings.Trim(request.URL.Path, "/")
	segments := strings.Split(path, "/")
	if len(segments) >= 3 && segments[0] == "file" && strings.HasPrefix(segments[1], "bot") {
		bot.serveFileDownload(writer, strings.Join(segments[2:], "/"))
		return
	}
	if len(segments) != 2 || !strings.HasPrefix(segments[0], "bot") {
		http.NotFound(writer, request)
		return
	}
	method := strings.ToLower(segments[1][:1]) + segments[1][1:]
	params, fileParts := parseParams(request)

	if method == "getUpdates" {
		bot.serveUpdates(writer, params)
		return
	}

	bot.mutex.Lock()
	index := len(bot.requests)
	bot.requests = append(bot.requests, BotRequest{Method: method, Params: params, FileParts: fileParts, At: time.Now()})
	if method == "getFile" {
		fileID := formatParam(params["file_id"])
		file := bot.files[fileID]
		bot.mutex.Unlock()
		if file == nil || file.FailGetFile {
			writeAPIError(writer, 400, "file not found")
			return
		}
		writeResult(writer, map[string]any{
			"file_id": file.FileID, "file_unique_id": file.FileUniqueID,
			"file_size": len(file.Content), "file_path": file.FilePath,
		})
		return
	}
	refusal := bot.refusal(method, params)
	bot.mutex.Unlock()
	if refusal != "" {
		writeAPIError(writer, 400, refusal)
		return
	}
	result := bot.buildResult(method, params)
	if message, ok := result.(map[string]any); ok {
		if id, ok := message["message_id"].(int64); ok {
			bot.mutex.Lock()
			if index < len(bot.requests) {
				bot.requests[index].ResultMessageID = id
			}
			bot.mutex.Unlock()
		}
	}
	writeResult(writer, result)
}

func (bot *FakeBot) serveFileDownload(writer http.ResponseWriter, filePath string) {
	bot.mutex.Lock()
	bot.requests = append(bot.requests, BotRequest{Method: "downloadFile", Params: map[string]any{"file_path": filePath}, At: time.Now()})
	var file *FakeFile
	for _, candidate := range bot.files {
		if candidate.FilePath == filePath {
			file = candidate
			break
		}
	}
	bot.mutex.Unlock()
	if file == nil || file.FailDownload {
		http.Error(writer, "not found", http.StatusNotFound)
		return
	}
	writer.Header().Set("Content-Type", "application/octet-stream")
	_, _ = writer.Write(file.Content)
}

func writeAPIError(writer http.ResponseWriter, code int, description string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"ok": false, "error_code": code, "description": description,
	})
}

// serveUpdates 回傳 offset 之後的更新；沒有更新時等到有更新或逾時。
func (bot *FakeBot) serveUpdates(writer http.ResponseWriter, params map[string]any) {
	offset, _ := strconv.ParseInt(formatParam(params["offset"]), 10, 64)
	timeoutSeconds, _ := strconv.Atoi(formatParam(params["timeout"]))
	timeoutSeconds = min(timeoutSeconds, maxLongPollSeconds)
	deadline := time.Now().Add(time.Duration(timeoutSeconds) * time.Second)
	wakeAtDeadline := time.AfterFunc(time.Until(deadline), func() {
		bot.mutex.Lock()
		bot.updateArrived.Broadcast()
		bot.mutex.Unlock()
	})
	defer wakeAtDeadline.Stop()

	bot.mutex.Lock()
	bot.pollCount++
	bot.polls = append(bot.polls, params)
	var updates []map[string]any
	for {
		if offset > 0 {
			remaining := bot.queuedUpdates[:0]
			for _, update := range bot.queuedUpdates {
				if updateID, _ := update["update_id"].(int64); updateID >= offset {
					remaining = append(remaining, update)
				}
			}
			bot.queuedUpdates = remaining
		}
		updates = append([]map[string]any(nil), bot.queuedUpdates...)
		if len(updates) > 0 || bot.isClosed || !time.Now().Before(deadline) {
			break
		}
		bot.updateArrived.Wait()
	}
	bot.mutex.Unlock()
	if updates == nil {
		updates = []map[string]any{}
	}
	writeResult(writer, updates)
}

func (bot *FakeBot) buildResult(method string, params map[string]any) any {
	switch method {
	case "getMe":
		botUser := buildBotUser()
		botUser["can_join_groups"] = true
		botUser["can_read_all_group_messages"] = true
		botUser["supports_inline_queries"] = false
		botUser["can_connect_to_business"] = false
		botUser["has_main_web_app"] = false
		bot.mutex.Lock()
		botUser["has_topics_enabled"] = bot.topicsMode
		bot.mutex.Unlock()
		return botUser
	case "getChat":
		chatID, _ := strconv.ParseInt(formatParam(params["chat_id"]), 10, 64)
		chat := buildChat(chatID)
		if chatID < 0 {
			chat["is_forum"] = true
		}
		chat["accent_color_id"] = 0
		chat["max_reaction_count"] = 0
		chat["accepted_gift_types"] = map[string]any{
			"unlimited_gifts": false, "limited_gifts": false, "unique_gifts": false, "premium_subscription": false,
		}
		return chat
	case "getWebhookInfo":
		return map[string]any{"url": "", "has_custom_certificate": false, "pending_update_count": 0}
	case "getChatMember":
		// creator：forum 開機檢查視為可管理 topics；私聊路徑不看此欄。
		return map[string]any{"status": "creator", "user": buildBotUser(), "is_anonymous": false}
	case "createForumTopic":
		bot.mutex.Lock()
		topicID := bot.nextTopicID
		bot.nextTopicID++
		bot.mutex.Unlock()
		return map[string]any{
			"message_thread_id": topicID,
			"name":              formatParam(params["name"]),
			"icon_color":        7322096,
		}
	}
	isMessageMethod := strings.HasPrefix(method, "send") || strings.HasPrefix(method, "edit") ||
		strings.HasPrefix(method, "forward") || strings.HasPrefix(method, "copy")
	if !isMessageMethod {
		return true
	}
	chatID, _ := strconv.ParseInt(formatParam(params["chat_id"]), 10, 64)
	message := map[string]any{
		"message_id": bot.allocateMessageID(),
		"date":       time.Now().Unix(),
		"chat":       buildChat(chatID),
		"from":       buildBotUser(),
	}
	if text := formatParam(params["text"]); text != "" {
		message["text"] = text
	}
	return message
}

func writeResult(writer http.ResponseWriter, result any) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(map[string]any{"ok": true, "result": result})
}

// parseParams decodes a Bot API request in any encoding teloxide may use;
// file parts of multipart bodies are recorded by file name only.
func parseParams(request *http.Request) (map[string]any, map[string]SentFilePart) {
	params := map[string]any{}
	fileParts := map[string]SentFilePart{}
	for name, values := range request.URL.Query() {
		params[name] = values[0]
	}
	mediaType, mediaParams, _ := mime.ParseMediaType(request.Header.Get("Content-Type"))
	switch {
	case mediaType == "application/json":
		body, _ := io.ReadAll(request.Body)
		var decoded map[string]any
		if json.Unmarshal(body, &decoded) == nil {
			maps.Copy(params, decoded)
		}
	case mediaType == "application/x-www-form-urlencoded":
		body, _ := io.ReadAll(request.Body)
		if values, err := url.ParseQuery(string(body)); err == nil {
			for name, list := range values {
				params[name] = list[0]
			}
		}
	case strings.HasPrefix(mediaType, "multipart/"):
		reader := multipart.NewReader(request.Body, mediaParams["boundary"])
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			content, _ := io.ReadAll(part)
			if part.FileName() != "" {
				params[part.FormName()] = "<file:" + part.FileName() + ">"
				fileParts[part.FormName()] = SentFilePart{
					FileName: part.FileName(),
					Content:  content,
				}
			} else {
				params[part.FormName()] = string(content)
			}
		}
	}
	return params, fileParts
}

// ListInbound returns every update injected so far, in order.
func (bot *FakeBot) ListInbound() []Inbound {
	bot.mutex.Lock()
	defer bot.mutex.Unlock()
	return append([]Inbound(nil), bot.inbound...)
}

// describeInbound summarizes an injected update: a message by its chat, topic and text, a button press by its data.
func describeInbound(update map[string]any, updateID int64) Inbound {
	inbound := Inbound{At: time.Now(), UpdateID: updateID}
	if message, isMessage := update["message"].(map[string]any); isMessage {
		if chat, isChat := message["chat"].(map[string]any); isChat {
			inbound.ChatID = formatParam(chat["id"])
		}
		inbound.ThreadID = formatParam(message["message_thread_id"])
		inbound.Text = formatParam(message["text"])
		return inbound
	}
	if query, isQuery := update["callback_query"].(map[string]any); isQuery {
		inbound.Text = "button " + formatParam(query["data"])
	}
	return inbound
}
