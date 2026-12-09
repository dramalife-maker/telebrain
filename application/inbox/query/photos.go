package query

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"telebrain/domain/inbox"
)

// AdvicePhotos reads the photos of the advice for the console.
type AdvicePhotos struct {
	advice inbox.AdviceRepository
	photos inbox.PhotoReader
}

// NewAdvicePhotos creates the query.
func NewAdvicePhotos(advice inbox.AdviceRepository, photos inbox.PhotoReader) *AdvicePhotos {
	return &AdvicePhotos{advice: advice, photos: photos}
}

// AdviceCard is what a todo says about the advice it came from: its heading and every todo it is linked to.
type AdviceCard struct {
	Title   string
	TodoIDs []int64
}

// Card is the heading and the linked todos of an advice, whatever its state; inbox.ErrAdviceNotFound when there is no
// such advice.
func (query *AdvicePhotos) Card(ctx context.Context, adviceID int64) (AdviceCard, error) {
	batch, err := query.advice.Get(ctx, adviceID)
	if err != nil {
		return AdviceCard{}, err
	}
	var suggestion inbox.AdviceAnalysisResult
	if batch.ResultJSON != nil {
		if json.Unmarshal([]byte(*batch.ResultJSON), &suggestion) != nil {
			suggestion = inbox.AdviceAnalysisResult{}
		}
	}
	return AdviceCard{Title: suggestion.Heading(), TodoIDs: batch.TodoIDs}, nil
}

// List lists the photos of an advice by message id; inbox.ErrAdviceNotFound when there is no such advice.
func (query *AdvicePhotos) List(ctx context.Context, adviceID int64) ([]inbox.StoredPhoto, error) {
	if _, err := query.advice.Get(ctx, adviceID); err != nil {
		return nil, err
	}
	return query.photos.List(adviceID)
}

// Read is the content of the stored photo of a message of an advice; found is false for any other message. Only the
// files the photo reader lists are read.
func (query *AdvicePhotos) Read(adviceID, messageID int64) (content []byte, found bool, err error) {
	photos, err := query.photos.List(adviceID)
	if err != nil {
		return nil, false, err
	}
	for _, photo := range photos {
		if photo.MessageID != messageID {
			continue
		}
		content, err := os.ReadFile(photo.Path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("read the photo of message %d: %w", messageID, err)
		}
		return content, true, nil
	}
	return nil, false, nil
}
