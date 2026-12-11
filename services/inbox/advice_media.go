package inbox

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/domain/userclient"
)

// photoRecords are the photo records among the captured messages of a topic with one of the ids, oldest first.
func photoRecords(records []domain.Record, chatID int64, threadKey string, ids []int64) []domain.Record {
	var photos []domain.Record
	for _, record := range records {
		if record.ChatID == chatID && record.ThreadKey() == threadKey && record.IsPhoto() && slices.Contains(ids, record.MessageID) {
			photos = append(photos, record)
		}
	}
	slices.SortStableFunc(photos, compareRecordOrder)
	return photos
}

func promptPhoto(record domain.Record, path string) domain.PromptPhoto {
	photo := domain.PromptPhoto{MessageID: record.MessageID, Date: record.Date, Path: path}
	if record.From != nil {
		photo.From = *record.From
	}
	return photo
}

// storedPhotos are the photos an advice holds, with the sender and time of the ones whose message is still captured.
func (runner *AdviceRunner) storedPhotos(ctx context.Context, batch domain.AdviceBatch, records []domain.Record) []domain.PromptPhoto {
	if runner.Photos == nil {
		return nil
	}
	stored, err := runner.Photos.List(batch.ID)
	if err != nil {
		slog.WarnContext(ctx, "could not list the photos of an advice", "advice", batch.ID, "error", err)
		return nil
	}
	var photos []domain.PromptPhoto
	for _, kept := range stored {
		photo := domain.PromptPhoto{MessageID: kept.MessageID, Path: kept.Path}
		if found := photoRecords(records, batch.SourceChatID, batch.SourceThreadKey, []int64{kept.MessageID}); len(found) > 0 {
			photo = promptPhoto(found[0], kept.Path)
		}
		photos = append(photos, photo)
	}
	return photos
}

// transientDownload reports a download failure that a later attempt may not meet: the account has no connection, or the
// download was cut off.
func transientDownload(err error) bool {
	return errors.Is(err, userclient.ErrNotConnected) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// selfDestructing reports a photo that is not loaded because its message has a self-destruct timer.
func selfDestructing(ctx context.Context, messageID int64, err error) bool {
	if !errors.Is(err, userclient.ErrSelfDestructingPhoto) {
		return false
	}
	slog.InfoContext(ctx, "a self-destructing photo is not downloaded", "message", messageID)
	return true
}

// batchPhotos downloads the photos of the messages of a batch into its folder, newest first, until it holds
// MaxAdvicePhotos, and returns every one of them, oldest first, with the file of the ones it holds. unavailable is a
// transient failure of one of the downloads.
func (runner *AdviceRunner) batchPhotos(ctx context.Context, batch domain.AdviceBatch, now time.Time) (photos []domain.PromptPhoto, unavailable error) {
	if runner.Photos == nil {
		return nil, nil
	}
	window, err := runner.Store.Window(batch.CreatedAt.Add(-adviceWindow), now)
	if err != nil {
		slog.WarnContext(ctx, "could not read the messages of the photos of an advice", "advice", batch.ID, "error", err)
		return nil, nil
	}
	records := photoRecords(window, batch.SourceChatID, batch.SourceThreadKey, domain.SnapshotMessageIDs(batch.InputSnapshot))
	stored, err := runner.Photos.List(batch.ID)
	if err != nil {
		slog.WarnContext(ctx, "could not list the photos of an advice", "advice", batch.ID, "error", err)
		return nil, nil
	}
	paths := map[int64]string{}
	for _, photo := range stored {
		paths[photo.MessageID] = photo.Path
	}
	timed := map[int64]bool{}
	for _, record := range slices.Backward(records) {
		if len(paths) >= domain.MaxAdvicePhotos {
			break
		}
		if _, kept := paths[record.MessageID]; kept {
			continue
		}
		path, err := download(ctx, runner.Account, record.ChatID, record.MessageID, runner.Photos.folder(batch.ID))
		if selfDestructing(ctx, record.MessageID, err) {
			timed[record.MessageID] = true
			continue
		}
		if err != nil {
			slog.WarnContext(ctx, "could not download a photo of an advice", "advice", batch.ID, "message", record.MessageID, "error", err)
			if transientDownload(err) {
				unavailable = err
			}
			continue
		}
		paths[record.MessageID] = path
	}
	photos = make([]domain.PromptPhoto, 0, len(records))
	for _, record := range records {
		photo := promptPhoto(record, paths[record.MessageID])
		photo.SelfDestructing = timed[record.MessageID]
		photos = append(photos, photo)
	}
	return photos, unavailable
}

// groupPhotos is the photos of a group re-evaluation: the ones the members hold, then the newest MaxAdvicePhotos new
// inbound photos, downloaded into a staging folder. keep moves each staged photo to the advice its message was assigned
// to; done removes what was not kept. unavailable is a transient failure of one of the downloads.
func (runner *AdviceRunner) groupPhotos(ctx context.Context, members []domain.AdviceBatch, triggers []domain.Record, now time.Time) (photos []domain.PromptPhoto, keep func([]domain.GroupAssignment), done func(), unavailable error) {
	keep, done = func([]domain.GroupAssignment) {}, func() {}
	if runner.Photos == nil {
		return nil, keep, done, nil
	}
	records, err := runner.Store.Window(now.Add(-adviceWindow), now)
	if err != nil {
		slog.WarnContext(ctx, "could not read the messages of the photos of a group", "error", err)
		return nil, keep, done, nil
	}
	for _, member := range members {
		for _, photo := range runner.storedPhotos(ctx, member, records) {
			photo.AdviceID = member.ID
			photos = append(photos, photo)
		}
	}
	var arrived []domain.Record
	for _, record := range triggers {
		if record.Direction == domain.In && record.IsPhoto() {
			arrived = append(arrived, record)
		}
	}
	if len(arrived) == 0 {
		return photos, keep, done, nil
	}
	slices.SortStableFunc(arrived, compareRecordOrder)
	folder, remove, err := runner.Photos.staging()
	if err != nil {
		slog.WarnContext(ctx, "could not stage the photos of a group", "error", err)
	}
	staged, timed := map[int64]string{}, map[int64]bool{}
	for _, record := range slices.Backward(arrived) {
		if err != nil || len(staged) >= domain.MaxAdvicePhotos {
			break
		}
		path, failure := download(ctx, runner.Account, record.ChatID, record.MessageID, folder)
		if selfDestructing(ctx, record.MessageID, failure) {
			timed[record.MessageID] = true
			continue
		}
		if failure != nil {
			slog.WarnContext(ctx, "could not download a photo of a group", "message", record.MessageID, "error", failure)
			if transientDownload(failure) {
				unavailable = failure
			}
			continue
		}
		staged[record.MessageID] = path
	}
	for _, record := range arrived {
		photo := promptPhoto(record, staged[record.MessageID])
		photo.SelfDestructing = timed[record.MessageID]
		photos = append(photos, photo)
	}
	if err != nil {
		return photos, keep, done, nil
	}
	keep = func(assignments []domain.GroupAssignment) {
		// Newest first: they take the places left in an advice.
		for _, record := range slices.Backward(arrived) {
			path, isStaged := staged[record.MessageID]
			if !isStaged {
				continue
			}
			for _, assignment := range assignments {
				if assignment.MessageID == record.MessageID && assignment.AdviceID != nil {
					runner.Photos.adopt(ctx, *assignment.AdviceID, record.MessageID, path)
				}
			}
		}
	}
	return photos, keep, remove, unavailable
}

// prunePhotos removes the photo folders of the advice that no longer exist.
func (runner *AdviceRunner) prunePhotos(ctx context.Context) {
	if runner.Photos == nil {
		return
	}
	err := runner.Photos.prune(func(adviceID int64) (bool, error) {
		_, err := runner.Repo.Get(ctx, adviceID)
		if errors.Is(err, domain.ErrAdviceNotFound) {
			return false, nil
		}
		return true, err
	})
	if err != nil {
		slog.WarnContext(ctx, "could not remove the photos of pruned advice", "error", err)
	}
}
