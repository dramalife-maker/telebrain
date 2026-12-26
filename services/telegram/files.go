package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"telebrain/domain/attachment"
)

// FileFetcher downloads the files of a client for the use cases that receive documents.
type FileFetcher struct {
	client *Client
}

var _ attachment.Fetcher = (*FileFetcher)(nil)

// NewFileFetcher creates the fetcher.
func NewFileFetcher(client *Client) *FileFetcher { return &FileFetcher{client: client} }

// Fetch implements attachment.Fetcher.
func (fetcher *FileFetcher) Fetch(ctx context.Context, fileID, path string) error {
	return fetcher.client.DownloadFile(ctx, fileID, path)
}

// fileInfo is the result of getFile.
type fileInfo struct {
	FilePath string `json:"file_path"`
}

// DownloadFile writes the file fileID to destination, replacing it. A failed download leaves no file behind.
func (client *Client) DownloadFile(ctx context.Context, fileID, destination string) error {
	const method = "downloadFile"
	var info fileInfo
	request := struct {
		FileID string `json:"file_id"`
	}{FileID: fileID}
	if err := client.call(ctx, "getFile", request, &info); err != nil {
		return err
	}
	if info.FilePath == "" {
		return client.redact(method, errors.New("getFile returned no file path"))
	}

	download, err := http.NewRequestWithContext(ctx, http.MethodGet, client.baseURL+"/file/bot"+client.token+"/"+info.FilePath, nil)
	if err != nil {
		return client.redact(method, fmt.Errorf("build request: %w", err))
	}
	response, err := client.httpClient.Do(download)
	if err != nil {
		return client.redact(method, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return client.redact(method, fmt.Errorf("HTTP %d", response.StatusCode))
	}

	file, err := os.Create(destination)
	if err != nil {
		return client.redact(method, fmt.Errorf("create file: %w", err))
	}
	_, copyErr := io.Copy(file, response.Body)
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = os.Remove(destination)
		return client.redact(method, fmt.Errorf("write file: %w", err))
	}
	return nil
}

// SendDocument uploads the local file at path to chatID; a nil threadID targets the General topic and an empty
// caption sends none. The result is the id of the sent message.
func (client *Client) SendDocument(ctx context.Context, chatID int64, threadID *int64, path, caption string) (int64, error) {
	return client.place(ctx, chatID, threadID, caption, captionLimit, func(to Destination, content string) (int64, error) {
		return client.uploadDocument(ctx, chatID, to.ThreadID, path, content)
	})
}

// uploadDocument sends the file to a topic exactly as given.
func (client *Client) uploadDocument(ctx context.Context, chatID int64, threadID *int64, path, caption string) (int64, error) {
	const method = "sendDocument"
	file, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("%s: open file: %w", method, err)
	}
	defer file.Close()

	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		writer.CloseWithError(writeDocumentForm(form, file, chatID, threadID, filepath.Base(path), caption))
	}()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.baseURL+"/bot"+client.token+"/"+method, reader)
	if err != nil {
		_ = reader.CloseWithError(err)
		return 0, client.redact(method, fmt.Errorf("build request: %w", err))
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := client.httpClient.Do(request)
	if err != nil {
		_ = reader.CloseWithError(err)
		return 0, client.redact(method, err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return 0, client.redact(method, fmt.Errorf("read response: %w", err))
	}
	var sent sentMessage
	if err := client.decode(method, response.StatusCode, content, &sent); err != nil {
		return 0, err
	}
	return sent.MessageID, nil
}

// writeDocumentForm writes the multipart body of sendDocument; the file is the last part.
func writeDocumentForm(form *multipart.Writer, file io.Reader, chatID int64, threadID *int64, name, caption string) error {
	if err := form.WriteField("chat_id", strconv.FormatInt(chatID, 10)); err != nil {
		return err
	}
	if threadID != nil {
		if err := form.WriteField("message_thread_id", strconv.FormatInt(*threadID, 10)); err != nil {
			return err
		}
	}
	if caption != "" {
		if err := form.WriteField("caption", caption); err != nil {
			return err
		}
	}
	part, err := form.CreateFormFile("document", name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, file); err != nil {
		return err
	}
	return form.Close()
}
