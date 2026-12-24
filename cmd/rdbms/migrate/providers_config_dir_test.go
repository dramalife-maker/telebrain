package migrate

import (
	"io"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// providerConfigDirVersion is the migration of the account folder of a Claude Code provider.
const providerConfigDirVersion = 1798700000

// Feature: Claude Code Provider 的帳號資料夾
//
//	Scenario: 前一版的資料庫升級後，既有的 Provider 帳號資料夾是空白；重跑沒有變化；只有 claude-code 能填；兩個 Provider 可以填同一個值（重複由應用程式擋）
//	  Given 前一版的資料庫（預設四個 Provider）
//	  When 遷移兩次，再寫入各種更新
//	  Then 既有列都是空白；第二次沒有改結構；claude-code 填值可以；其他種類填值被拒
//
// spectra-scenario: settings-sqlite-store / Work account launches with its folder
func Test_Migrate_ProvidersConfigDir(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(providerConfigDirVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM providers`, "4")

	err := runVersions(ctx, db, io.Discard, versionsThrough(providerConfigDirVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'providers' AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(providerConfigDirVersion))
	itselfErr := (&files.Migrate1798700000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, itself %v, schema changed %v", err, againErr, itselfErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM providers WHERE config_dir = ''`, "4")
	execAll(ctx, t, db,
		`UPDATE providers SET config_dir = 'C:\Users\me\.claude-work' WHERE kind = 'claude-code'`,
		`INSERT INTO providers (kind, name, command, env_json, config_dir) VALUES ('claude-code', 'Claude（個人）', '', '{}', 'C:\Users\me\.claude-work')`,
	)
	for name, refused := range map[string]string{
		"a folder on a codex provider":  `UPDATE providers SET config_dir = 'C:\x' WHERE kind = 'codex'`,
		"a folder on a cursor provider": `UPDATE providers SET config_dir = 'C:\x' WHERE kind = 'cursor'`,
	} {
		if err := db.WithContext(ctx).Exec(refused).Error; err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM providers WHERE config_dir <> ''`, "2")
}
