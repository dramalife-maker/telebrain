package mcpclient_test

import (
	"regexp"
	"testing"

	"telebrain/domain/mcpclient"
)

// Feature: 外部 client 的 token
//
//	Scenario: token 帶前綴與 32 bytes 的 hex，雜湊固定、提示是前綴後 6 碼（external-mcp-gateway: Clients are managed from the command line）
//	  Given 兩次產生的 token
//	  When 取雜湊與提示
//	  Then 兩個 token 不同且格式正確；同一 token 雜湊一致、為 64 碼 hex；提示為前綴後 6 碼
//
// spectra-scenario: external-mcp-gateway / Token is shown once
func Test_NewToken_IsPrefixedRandomAndHashedStably(t *testing.T) {
	first, firstErr := mcpclient.NewToken()
	second, secondErr := mcpclient.NewToken()

	shape := regexp.MustCompile(`^telebrain-ext-[0-9a-f]{64}$`)
	if firstErr != nil || secondErr != nil || !shape.MatchString(first) || !shape.MatchString(second) || first == second {
		t.Fatalf("tokens %q (%v) %q (%v)", first, firstErr, second, secondErr)
	}
	// sha256 of "telebrain-ext-abc"
	const hashed = "telebrain-ext-abc"
	if got := mcpclient.HashOf(hashed); got != mcpclient.HashOf(hashed) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(got) || got == mcpclient.HashOf(hashed+"d") {
		t.Fatalf("hash %q", got)
	}
	if got := mcpclient.HintOf("telebrain-ext-0123456789"); got != "012345" {
		t.Fatalf("hint %q", got)
	}
}
