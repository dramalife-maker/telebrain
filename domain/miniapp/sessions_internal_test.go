package miniapp

import (
	"testing"
	"time"
)

// Feature: Mini App 通行證
//
//	Scenario: 通行證只存雜湊
//	  Given 登入後的 gateway
//	  When 檢查它存放的內容
//	  Then 只有一筆，是 SHA-256 的 hex，不等於通行證原文
func Test_Gateway_KeepsOnlyTheHashOfATokenInMemory(t *testing.T) {
	gateway := NewGateway("123:BOT", 7, DefaultPolicy())
	token, err := gateway.IssueFor(time.Now())
	if err != nil {
		t.Fatal(err)
	}

	stored := gateway.storedKeys()

	if len(stored) != 1 || stored[0] == token.Value || len(stored[0]) != 64 {
		t.Fatalf("stored %v", stored)
	}
}
