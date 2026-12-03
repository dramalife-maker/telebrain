// Package attachment holds the documents and photos users upload to the bot: where a download is stored, what the agent
// is told about it and the record that lets the file be cleaned up later.
package attachment

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	// fallbackName is the stored name of a document whose name has nothing usable.
	fallbackName = "attachment"
	// FailureNotice is put before the agent prompt when the download failed.
	FailureNotice = "[附件下載失敗，agent 看不到這份檔案]\n"
	// PhotoFailureNotice is FailureNotice for a photo.
	PhotoFailureNotice = "[圖片下載失敗，agent 看不到這張圖]\n"

	separators = `/\`
	// invalidNameCharacters cannot appear in a Windows file name; ":" would address an alternate data stream.
	invalidNameCharacters = `<>:"|?*`
	trimmedSuffix         = ". "
)

// Notice is put before the agent prompt for a document stored as storedName. It names the file relative to the
// working directory of the session with the backslashes of the Windows host.
func Notice(storedName string) string {
	return "[使用者上傳了檔案：.brain\\temp\\" + storedName + "]\n"
}

// PhotoNotice is Notice for a photo; it also tells the agent that it may read the file to see the picture.
func PhotoNotice(storedName string) string {
	return "[使用者上傳了圖片：.brain\\temp\\" + storedName + "（可以直接讀取這個檔案查看圖片）]\n"
}

// SafeName is the last path segment of name with every character a file name cannot hold replaced by "_" and no
// trailing dot or space. A name that has nothing left is "attachment".
func SafeName(name string) string {
	trimmed := strings.TrimRight(name, separators)
	last := trimmed[strings.LastIndexAny(trimmed, separators)+1:]
	cleaned := strings.Map(func(character rune) rune {
		if unicode.IsControl(character) || strings.ContainsRune(invalidNameCharacters, character) {
			return '_'
		}
		return character
	}, last)
	cleaned = strings.TrimRight(cleaned, trimmedSuffix)
	if cleaned == "" {
		return fallbackName
	}
	return cleaned
}

// Target is where a downloaded document is stored.
type Target struct {
	// Dir is the .brain/temp directory of the working directory.
	Dir string
	// Name is the stored file name: the message id, "_" and the safe name.
	Name string
	// Path is the absolute path of the file; it is always directly inside Dir.
	Path string
}

// NewTarget places the document of the message messageID named originalName under .brain/temp in cwd.
// messageID must be an integer text, and the resulting path must be a direct child of the directory.
func NewTarget(cwd, messageID, originalName string) (Target, error) {
	if messageID == "" || strings.TrimLeft(messageID, "0123456789") != "" {
		return Target{}, fmt.Errorf("message id %q is not a number", messageID)
	}
	root, err := filepath.Abs(cwd)
	if err != nil {
		return Target{}, fmt.Errorf("resolve working directory: %w", err)
	}
	dir := filepath.Join(root, ".brain", "temp")
	name := messageID + "_" + SafeName(originalName)
	path := filepath.Join(dir, name)
	if filepath.Dir(path) != dir || filepath.Base(path) != name {
		return Target{}, fmt.Errorf("stored name %q leaves %s", name, dir)
	}
	return Target{Dir: dir, Name: name, Path: path}, nil
}

// Download is the record of a document that was downloaded.
type Download struct {
	ID int64
	// ChatID and ThreadID say where the document was sent; a nil ThreadID is the main conversation.
	ChatID   int64
	ThreadID *int64
	// MessageID is the id of the message that carried the document.
	MessageID string
	// FileName is the stored file name, AbsolutePath the file.
	FileName     string
	AbsolutePath string
	// TelegramFileID is the file id of the source document.
	TelegramFileID string
	DownloadedAt   time.Time
	// Deleted is true once the file has been cleaned up; DeletedAt is then set.
	Deleted   bool
	DeletedAt *time.Time
}

// Repository stores the download records.
type Repository interface {
	// Add stores a new record; ID and Deleted are ignored.
	Add(ctx context.Context, download Download) error
	// Expired lists the records not yet deleted that were downloaded before cutoff, oldest first.
	Expired(ctx context.Context, cutoff time.Time) ([]Download, error)
	// MarkDeleted marks the record deleted at the given time.
	MarkDeleted(ctx context.Context, id int64, at time.Time) error
}

// Fetcher downloads a document of the chat platform to a local path.
type Fetcher interface {
	// Fetch writes the file fileID to path, creating it.
	Fetch(ctx context.Context, fileID, path string) error
}

// Source is what the bot API says about the message that carried a document: enough to find the same message again
// through the user account.
type Source struct {
	ChatID int64
	// IsGroup is false for a private chat.
	IsGroup bool
	// MessageID is the id the bot API gave the message; the user account numbers the messages of a private chat or a
	// basic group by itself, so it names the message only in a channel or a supergroup.
	MessageID int64
	// SenderID is the user id of the sender.
	SenderID int64
	// SentAt is when the message was sent; zero when unknown.
	SentAt time.Time
	// FileName is the name the sender gave the file, empty when there was none.
	FileName string
	// Size is the size of the file in bytes, 0 when unknown.
	Size int64
}

// Fallback fetches the document of a message through the user account, for a document the bot API refused.
type Fallback interface {
	// FetchMessage writes the document of the message to path, creating it. It fails rather than write a document it
	// cannot show to be the one of the message.
	FetchMessage(ctx context.Context, source Source, path string) error
}

// tooBigText is what the bot API says about a file it will not hand out.
const tooBigText = "file is too big"

// IsTooBig reports whether err is the refusal of the bot API to download a file for its size.
func IsTooBig(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), tooBigText)
}
