package userclient

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"telebrain/domain/userclient"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

// NewLogin is the userclient.LoginFactory that signs in over MTProto with gotd.
func NewLogin() userclient.Login { return &login{} }

// login is one login attempt: a connected gotd client, the phone and the code hash Telegram returned.
type login struct {
	mutex    sync.Mutex
	client   *telegram.Client
	link     *connection
	phone    string
	codeHash string
}

func (attempt *login) RequestCode(ctx context.Context, apiID int32, apiHash, phone, sessionPath string) error {
	attempt.mutex.Lock()
	defer attempt.mutex.Unlock()
	attempt.release()

	client := telegram.NewClient(int(apiID), apiHash, telegram.Options{
		SessionStorage: sessionStorage(sessionPath),
		UpdateHandler:  telegram.UpdateHandlerFunc(func(context.Context, tg.UpdatesClass) error { return nil }),
	})
	link := dial(ctx, client, idle)
	if err := link.await(ctx); err != nil {
		link.close()
		return networkFailure(err)
	}
	sent, err := client.Auth().SendCode(ctx, phone, auth.SendCodeOptions{})
	if err != nil {
		link.close()
		return networkFailure(err)
	}
	code, isCode := sent.(*tg.AuthSentCode)
	if !isCode {
		link.close()
		return userclient.Failure(fmt.Sprintf("%s：Telegram 回應非預期的登入碼型別 %T", userclient.MessageNetworkPrefix, sent))
	}
	attempt.client, attempt.link, attempt.phone, attempt.codeHash = client, link, phone, code.PhoneCodeHash
	return nil
}

func (attempt *login) SubmitCode(ctx context.Context, code string) (userclient.Outcome, error) {
	attempt.mutex.Lock()
	defer attempt.mutex.Unlock()
	if attempt.client == nil {
		return userclient.Authorized, userclient.Failure(userclient.MessageNoCodeRequested)
	}
	_, err := attempt.client.Auth().SignIn(ctx, attempt.phone, code, attempt.codeHash)
	var signUp *auth.SignUpRequired
	switch {
	case err == nil:
		return userclient.Authorized, nil
	case errors.Is(err, auth.ErrPasswordAuthNeeded):
		return userclient.PasswordRequired, nil
	case errors.As(err, &signUp):
		return userclient.Authorized, userclient.Failure(userclient.MessageSignUpRequired)
	case tg.IsPhoneCodeInvalid(err), tg.IsPhoneCodeExpired(err), tg.IsPhoneCodeEmpty(err):
		return userclient.Authorized, userclient.Failure(userclient.MessageInvalidCode)
	default:
		return userclient.Authorized, networkFailure(err)
	}
}

func (attempt *login) SubmitPassword(ctx context.Context, password string) error {
	attempt.mutex.Lock()
	defer attempt.mutex.Unlock()
	if attempt.client == nil {
		return userclient.Failure(userclient.MessageNoLogin)
	}
	_, err := attempt.client.Auth().Password(ctx, password)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, auth.ErrPasswordInvalid):
		return userclient.Failure(userclient.MessageInvalidPassword)
	default:
		return networkFailure(err)
	}
}

func (attempt *login) Finish(ctx context.Context, sessionPath string) error {
	attempt.mutex.Lock()
	defer attempt.mutex.Unlock()
	if attempt.client == nil {
		return userclient.Failure(userclient.MessageNoLogin)
	}
	status, err := attempt.client.Auth().Status(ctx)
	if err != nil {
		return networkFailure(err)
	}
	if !status.Authorized {
		return userclient.Failure(userclient.MessageNotAuthorized)
	}
	attempt.release()
	return restrict(sessionPath)
}

func (attempt *login) Close() {
	attempt.mutex.Lock()
	defer attempt.mutex.Unlock()
	attempt.release()
}

// release closes the connection of the attempt; the caller holds the mutex.
func (attempt *login) release() {
	if attempt.link != nil {
		attempt.link.close()
	}
	attempt.client, attempt.link = nil, nil
}

// networkFailure is a login step that failed on the way to Telegram or on a Telegram error.
func networkFailure(err error) error {
	return userclient.Failure(userclient.MessageNetworkPrefix + "：" + err.Error())
}
