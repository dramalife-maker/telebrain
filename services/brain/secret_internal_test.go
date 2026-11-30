package brain

import (
	"os"
	"path/filepath"
	"testing"
)

// Feature: 不可信回合讀不到機密檔
//
//	Scenario: 看不完或看不了的搜尋範圍視為含機密檔（go-inbox-advice: Untrusted turns cannot read secret files）
//	  Given 沒有機密檔的資料夾，與一個不存在的路徑
//	  When 在查看上限內、超過上限、與不存在的路徑上判斷搜尋範圍
//	  Then 上限內的資料夾不含機密檔；超過上限與看不了的路徑視為含機密檔
func Test_HoldsSecret_FailsClosed(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	previous := maxSearchedEntries
	t.Cleanup(func() { maxSearchedEntries = previous })

	// the folder and its three files are four entries
	maxSearchedEntries = 4
	within := holdsSecret(root, "")
	maxSearchedEntries = 3
	beyond := holdsSecret(root, "")
	maxSearchedEntries = previous
	missing := holdsSecret(filepath.Join(root, "missing"), "")

	if within || !beyond || !missing {
		t.Fatalf("within the limit %v, beyond it %v, a missing folder %v", within, beyond, missing)
	}
}
