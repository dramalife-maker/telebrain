package userclient

import (
	"context"
	"sync/atomic"
	"time"

	"telebrain/domain/userclient"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
)

// dialogLimit is how many recent dialogs the dialog list holds.
const dialogLimit = 50

// itemBuffer is the number of observed messages the update handler may hold before it waits for the receive loop.
const itemBuffer = 1024

// Credentials reads the api_id and api_hash saved in the settings.
type Credentials func(ctx context.Context) (apiID int32, apiHash string, err error)

// NewConnector is the userclient.Connect that opens the saved session with gotd.
func NewConnector(sessionPath string, credentials Credentials) userclient.Connect {
	return func(ctx context.Context) (userclient.Source, error) {
		apiID, apiHash, err := credentials(ctx)
		if err != nil {
			return nil, err
		}
		return open(ctx, sessionPath, apiID, apiHash)
	}
}

// source is one gotd connection of the user account.
type source struct {
	client     *telegram.Client
	link       *connection
	items      chan userclient.Item
	progress   chan struct{}
	identified chan struct{}
	operator   atomic.Pointer[userclient.Operator]
	identity   error
	peers      peerBook
	users      userBook
}

func open(ctx context.Context, sessionPath string, apiID int32, apiHash string) (*source, error) {
	opened := &source{
		items:      make(chan userclient.Item, itemBuffer),
		progress:   make(chan struct{}, 1),
		identified: make(chan struct{}),
	}
	dispatcher := tg.NewUpdateDispatcher()
	dispatcher.OnNewMessage(func(ctx context.Context, entities tg.Entities, update *tg.UpdateNewMessage) error {
		opened.deliver(ctx, entities, update.Message)
		return nil
	})
	dispatcher.OnNewChannelMessage(func(ctx context.Context, entities tg.Entities, update *tg.UpdateNewChannelMessage) error {
		opened.deliver(ctx, entities, update.Message)
		return nil
	})
	manager := updates.New(updates.Config{Handler: telegram.UpdateHandlerFunc(func(ctx context.Context, batch tg.UpdatesClass) error {
		opened.users.rememberBatch(batch)
		select {
		case opened.progress <- struct{}{}:
		default:
		}
		return dispatcher.Handle(ctx, batch)
	})})
	opened.client = telegram.NewClient(int(apiID), apiHash, telegram.Options{SessionStorage: sessionStorage(sessionPath), UpdateHandler: manager})
	opened.link = dial(ctx, opened.client, func(ctx context.Context) error {
		self, err := opened.client.Self(ctx)
		if err != nil {
			opened.identity = err
			close(opened.identified)
			return err
		}
		operator := userclient.Operator{UserID: self.ID}
		if self.Username != "" {
			operator.Username = &self.Username
		}
		opened.operator.Store(&operator)
		close(opened.identified)
		return manager.Run(ctx, opened.client.API(), self.ID, updates.AuthOptions{})
	})
	if err := opened.link.await(ctx); err != nil {
		opened.link.close()
		return nil, err
	}
	return opened, nil
}

// deliver hands a message update to the receive loop, waiting for room in the buffer.
func (opened *source) deliver(ctx context.Context, entities tg.Entities, class tg.MessageClass) {
	message, isMessage := class.(*tg.Message)
	operator := opened.operator.Load()
	if !isMessage || operator == nil {
		return
	}
	opened.peers.remember(entities)
	opened.users.rememberEntities(entities)
	entities = opened.users.complete(ctx, entities, message, operator.UserID, opened.findUsers)
	observed, ok := observe(message, entities, *operator)
	if !ok {
		return
	}
	select {
	case opened.items <- userclient.Item{Message: &observed}:
	case <-ctx.Done():
	}
}

func (opened *source) Operator(ctx context.Context) (userclient.Operator, error) {
	select {
	case <-opened.identified:
	case <-opened.link.done:
		return userclient.Operator{}, opened.link.failure()
	case <-ctx.Done():
		return userclient.Operator{}, ctx.Err()
	}
	if opened.identity != nil {
		return userclient.Operator{}, opened.identity
	}
	return *opened.operator.Load(), nil
}

func (opened *source) Dialogs(ctx context.Context) ([]userclient.Dialog, error) {
	response, err := opened.client.API().MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: dialogLimit})
	if err != nil {
		return nil, err
	}
	var (
		dialogs []tg.DialogClass
		users   []tg.UserClass
		chats   []tg.ChatClass
	)
	switch typed := response.(type) {
	case *tg.MessagesDialogs:
		dialogs, users, chats = typed.Dialogs, typed.Users, typed.Chats
	case *tg.MessagesDialogsSlice:
		dialogs, users, chats = typed.Dialogs, typed.Users, typed.Chats
	default:
		return nil, nil
	}
	entities := namesOf(users, chats)
	opened.peers.remember(entities)
	opened.users.rememberEntities(entities)
	return dialogList(dialogs, entities), nil
}

func (opened *source) Next(ctx context.Context, idleLimit time.Duration) (userclient.Item, error) {
	timer := time.NewTimer(idleLimit)
	defer timer.Stop()
	select {
	case item := <-opened.items:
		return item, nil
	case <-opened.progress:
		return userclient.Item{}, nil
	case <-timer.C:
		return userclient.Item{}, &userclient.StallError{Idle: idleLimit}
	case <-opened.link.done:
		if opened.link.err == nil {
			return userclient.Item{}, userclient.ErrStreamEnded
		}
		return userclient.Item{}, opened.link.failure()
	case <-ctx.Done():
		return userclient.Item{}, ctx.Err()
	}
}

func (opened *source) Close() { opened.link.close() }

// namesOf indexes the users and chats of a dialogs response by id.
func namesOf(users []tg.UserClass, chats []tg.ChatClass) tg.Entities {
	entities := tg.Entities{Users: map[int64]*tg.User{}, Chats: map[int64]*tg.Chat{}, Channels: map[int64]*tg.Channel{}}
	for _, class := range users {
		if user, isUser := class.(*tg.User); isUser {
			entities.Users[user.ID] = user
		}
	}
	for _, class := range chats {
		switch chat := class.(type) {
		case *tg.Chat:
			entities.Chats[chat.ID] = chat
		case *tg.Channel:
			entities.Channels[chat.ID] = chat
		}
	}
	return entities
}

// dialogList turns the dialogs of a response into the entries of the recent dialog list.
func dialogList(dialogs []tg.DialogClass, entities tg.Entities) []userclient.Dialog {
	names := entityNames(entities)
	list := make([]userclient.Dialog, 0, len(dialogs))
	for _, class := range dialogs {
		dialog, isDialog := class.(*tg.Dialog)
		if !isDialog {
			continue
		}
		where, found := names.peerOf(dialog.Peer)
		if !found {
			continue
		}
		list = append(list, userclient.Dialog{ChatID: where.id, Title: optional(where.name), IsGroup: where.isGroup})
	}
	return list
}

// findUsers asks the connection for users whose access hash it has seen; users it has not seen cannot be asked for.
func (opened *source) findUsers(ctx context.Context, ids []int64) ([]*tg.User, error) {
	var inputs []tg.InputUserClass
	for _, id := range ids {
		if input, known := opened.peers.inputUser(id); known {
			inputs = append(inputs, input)
		}
	}
	if len(inputs) == 0 {
		return nil, nil
	}
	classes, err := opened.client.API().UsersGetUsers(ctx, inputs)
	if err != nil {
		return nil, err
	}
	var users []*tg.User
	for _, class := range classes {
		if user, isUser := class.(*tg.User); isUser {
			users = append(users, user)
		}
	}
	return users, nil
}
