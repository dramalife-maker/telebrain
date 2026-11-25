package userclient

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/gotd/td/tg"
)

const (
	// defaultLookupTimeout bounds how long one lookup of unknown users may hold up an observed message.
	defaultLookupTimeout = 5 * time.Second
	// defaultLookupRetry is how long a user the lookup did not find is not looked up again.
	defaultLookupRetry = time.Minute
)

// userFinder asks the live connection for users by id; the users it does not return are unknown.
type userFinder func(ctx context.Context, ids []int64) ([]*tg.User, error)

// userBook remembers the users the connection has seen, by id. Updates of private chats often arrive as short
// updates without the user they come from, so the names are taken from what was seen before, or asked for.
type userBook struct {
	mutex  sync.Mutex
	users  map[int64]*tg.User
	missed map[int64]time.Time

	// timeout and retry are defaultLookupTimeout and defaultLookupRetry when zero.
	timeout time.Duration
	retry   time.Duration
}

// remember keeps the users that have a name.
func (book *userBook) remember(users ...*tg.User) {
	book.mutex.Lock()
	defer book.mutex.Unlock()
	if book.users == nil {
		book.users = map[int64]*tg.User{}
	}
	for _, user := range users {
		if user != nil && (user.FirstName != "" || user.LastName != "" || user.Username != "") {
			book.users[user.ID] = user
			delete(book.missed, user.ID)
		}
	}
}

// rememberEntities keeps the users of a message update.
func (book *userBook) rememberEntities(entities tg.Entities) {
	for _, user := range entities.Users {
		book.remember(user)
	}
}

// rememberBatch keeps the users of an update batch that lists them.
func (book *userBook) rememberBatch(batch tg.UpdatesClass) {
	var classes []tg.UserClass
	switch typed := batch.(type) {
	case *tg.Updates:
		classes = typed.Users
	case *tg.UpdatesCombined:
		classes = typed.Users
	}
	for _, class := range classes {
		if user, isUser := class.(*tg.User); isUser {
			book.remember(user)
		}
	}
}

// complete adds the users of a private-chat message that entities lacks: the user of the chat and the sender, except
// the account itself. A user is taken from the book, else asked for through find, which is bounded by the timeout; a
// user nobody knows stays missing.
func (book *userBook) complete(ctx context.Context, entities tg.Entities, message *tg.Message, selfID int64, find userFinder) tg.Entities {
	if _, isPrivate := message.PeerID.(*tg.PeerUser); !isPrivate {
		return entities
	}
	var missing []int64
	filled := entities
	copied := false
	add := func(id int64) {
		if id == 0 || id == selfID {
			return
		}
		if _, found := entities.Users[id]; found {
			return
		}
		user, known := book.known(id)
		if !known {
			missing = append(missing, id)
			return
		}
		if !copied {
			filled.Users, copied = copyUsers(entities.Users), true
		}
		filled.Users[id] = user
	}
	peerUser := message.PeerID.(*tg.PeerUser).UserID
	add(peerUser)
	if sender, isUser := message.FromID.(*tg.PeerUser); isUser && sender.UserID != peerUser {
		add(sender.UserID)
	}
	missing = dedupe(missing)
	if len(missing) == 0 || find == nil {
		return filled
	}
	for _, user := range book.lookup(ctx, missing, find) {
		if !copied {
			filled.Users, copied = copyUsers(entities.Users), true
		}
		filled.Users[user.ID] = user
	}
	return filled
}

func (book *userBook) known(id int64) (*tg.User, bool) {
	book.mutex.Lock()
	defer book.mutex.Unlock()
	user, found := book.users[id]
	return user, found
}

// lookup asks find for the ids not looked up unsuccessfully lately, remembers the users it returns and notes the ids it
// did not find.
func (book *userBook) lookup(ctx context.Context, ids []int64, find userFinder) []*tg.User {
	book.mutex.Lock()
	retry := book.retry
	if retry <= 0 {
		retry = defaultLookupRetry
	}
	var due []int64
	for _, id := range ids {
		if missedAt, missed := book.missed[id]; !missed || time.Since(missedAt) >= retry {
			due = append(due, id)
		}
	}
	timeout := book.timeout
	if timeout <= 0 {
		timeout = defaultLookupTimeout
	}
	book.mutex.Unlock()
	if len(due) == 0 {
		return nil
	}
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	found, err := find(lookupCtx, due)
	if err != nil {
		slog.WarnContext(ctx, "could not look up the users of a private chat", "users", len(due), "error", err)
	}
	book.remember(found...)
	book.mutex.Lock()
	defer book.mutex.Unlock()
	if book.missed == nil {
		book.missed = map[int64]time.Time{}
	}
	var named []*tg.User
	for _, id := range due {
		if user, isKnown := book.users[id]; isKnown {
			named = append(named, user)
			continue
		}
		book.missed[id] = time.Now()
	}
	return named
}

func copyUsers(users map[int64]*tg.User) map[int64]*tg.User {
	copied := make(map[int64]*tg.User, len(users)+2)
	for id, user := range users {
		copied[id] = user
	}
	return copied
}

func dedupe(ids []int64) []int64 {
	seen := map[int64]bool{}
	var unique []int64
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}
