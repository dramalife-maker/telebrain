package query

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"telebrain/domain/userclient"
)

// Limits of the account-wide dialog search.
const (
	// SearchQueryMaxChars is the longest search text.
	SearchQueryMaxChars = 100
	// SearchResultLimit is how many dialogs a search returns.
	SearchResultLimit = 50
	// SearchPageSize is how many dialogs one Telegram request reads.
	SearchPageSize = 100
	// SearchDialogLimit is how many dialogs of the account are read in all.
	SearchDialogLimit = 1000
	// SearchCacheTTL is how long a read dialog list is reused.
	SearchCacheTTL = 5 * time.Minute
)

// InvalidSearchError is a search text that cannot be used.
type InvalidSearchError struct{ Message string }

// Error implements error.
func (err *InvalidSearchError) Error() string { return err.Message }

// SearchDialogs finds dialogs among all the dialogs of the account.
type SearchDialogs struct {
	source Source
	// reading makes searches that overlap share one read of the account's dialogs.
	reading sync.Mutex
}

// NewSearchDialogs creates the query.
func NewSearchDialogs(source Source) *SearchDialogs { return &SearchDialogs{source: source} }

// Handle returns the dialogs whose title contains text (ignoring case) or whose chat id is text, at most
// SearchResultLimit, in the order of the account's dialog list. It reports not connected as an empty answer.
func (query *SearchDialogs) Handle(ctx context.Context, text string) (Dialogs, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > SearchQueryMaxChars {
		return Dialogs{}, &InvalidSearchError{Message: fmt.Sprintf("搜尋文字必須是 1 到 %d 個字", SearchQueryMaxChars)}
	}
	if _, connected := query.source.connection(ctx); !connected {
		return Dialogs{}, nil
	}
	all, err := query.accountDialogs(ctx)
	if err != nil {
		return Dialogs{}, err
	}
	return Dialogs{Connected: true, Dialogs: matchDialogs(all, text)}, nil
}

// accountDialogs returns the kept list of the account's dialogs, reading it first when there is none that is fresh.
func (query *SearchDialogs) accountDialogs(ctx context.Context) ([]userclient.Dialog, error) {
	query.reading.Lock()
	defer query.reading.Unlock()
	if kept, found := query.source.Hub.AccountDialogs(time.Now().Add(-SearchCacheTTL)); found {
		return kept, nil
	}
	live := query.source.Hub.Live()
	pager, canPage := live.(userclient.DialogPager)
	if !canPage {
		return nil, errors.New("尚未連上 Telegram，請稍後再試")
	}
	readAt := time.Now()
	var (
		all  []userclient.Dialog
		seen = map[int64]bool{}
		next *userclient.DialogCursor
	)
	for len(all) < SearchDialogLimit {
		page, err := pager.DialogPage(ctx, next, SearchPageSize)
		if err != nil {
			if _, isWait := errors.AsType[*userclient.FloodWaitError](err); isWait {
				return nil, err
			}
			return nil, fmt.Errorf("讀取對話清單失敗：%w", err)
		}
		for _, dialog := range page.Dialogs {
			if !seen[dialog.ChatID] && len(all) < SearchDialogLimit {
				seen[dialog.ChatID] = true
				all = append(all, dialog)
			}
		}
		if page.Next == nil || len(page.Dialogs) == 0 || (next != nil && *page.Next == *next) {
			break
		}
		next = page.Next
	}
	query.source.Hub.StoreAccountDialogs(live, all, readAt)
	return all, nil
}

func matchDialogs(all []userclient.Dialog, text string) []userclient.Dialog {
	lowered := strings.ToLower(text)
	id, isID := strconv.ParseInt(text, 10, 64)
	matches := []userclient.Dialog{}
	for _, dialog := range all {
		titled := dialog.Title != nil && strings.Contains(strings.ToLower(*dialog.Title), lowered)
		if titled || (isID == nil && dialog.ChatID == id) {
			matches = append(matches, dialog)
			if len(matches) == SearchResultLimit {
				break
			}
		}
	}
	return matches
}
