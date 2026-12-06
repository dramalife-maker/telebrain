// Package miniapp holds the rules of the Telegram Mini App gateway: the check of the init data Telegram signs and the
// short-lived tokens it grants.
package miniapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The window of auth_date around now that init data is accepted in.
const (
	maxInitDataAge  = 5 * time.Minute
	maxInitDataSkew = time.Minute
)

// ErrInitData is the refusal of init data; its text names the failed check and never carries the init data.
var ErrInitData = errors.New("init data refused")

// refusal is an error that errors.Is reports as ErrInitData.
type refusal struct{ reason string }

func (err refusal) Error() string { return ErrInitData.Error() + ": " + err.reason }

func (refusal) Is(target error) bool { return target == ErrInitData }

// VerifyInitData checks the init data of Telegram.WebApp: its hash is the HMAC-SHA256 of the data-check string
// (every field but hash, signature included, URL-decoded, sorted by key, key=value joined by newlines) keyed by
// HMAC-SHA256("WebAppData", botToken); auth_date is at most five minutes old and one minute ahead of now; user.id is
// ownerID. A repeated key, a missing hash, user or auth_date, and a user.id that is not an integer are refused.
func VerifyInitData(initData, botToken string, ownerID int64, now time.Time) error {
	fields, err := url.ParseQuery(initData)
	if err != nil {
		return refusal{"cannot be parsed"}
	}
	for _, values := range fields {
		if len(values) != 1 {
			return refusal{"repeated key"}
		}
	}
	hash, hasHash := fields["hash"]
	if !hasHash {
		return refusal{"no hash"}
	}
	given, err := hex.DecodeString(hash[0])
	if err != nil {
		return refusal{"hash is not hex"}
	}
	delete(fields, "hash")
	if !hmac.Equal(given, initDataHash(fields, botToken)) {
		return refusal{"hash differs"}
	}
	authDate, err := strconv.ParseInt(strings.Join(fields["auth_date"], ""), 10, 64)
	if err != nil {
		return refusal{"auth_date is missing or not a number"}
	}
	age := now.Sub(time.Unix(authDate, 0))
	if age > maxInitDataAge || -age > maxInitDataSkew {
		return refusal{"auth_date is outside the window"}
	}
	id, err := userID(strings.Join(fields["user"], ""))
	if err != nil {
		return err
	}
	if id != ownerID {
		return refusal{"user is not the owner"}
	}
	return nil
}

// initDataHash is the HMAC of the data-check string of fields.
func initDataHash(fields url.Values, botToken string) []byte {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	lines := make([]string, len(keys))
	for index, key := range keys {
		lines[index] = key + "=" + fields[key][0]
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(botToken))
	signer := hmac.New(sha256.New, secret.Sum(nil))
	signer.Write([]byte(strings.Join(lines, "\n")))
	return signer.Sum(nil)
}

// userID is the integer id of the user JSON of the init data.
func userID(text string) (int64, error) {
	var user map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &user) != nil {
		return 0, refusal{"user is missing or not JSON"}
	}
	raw := string(user["id"])
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, refusal{"user id is not an integer"}
	}
	return id, nil
}
