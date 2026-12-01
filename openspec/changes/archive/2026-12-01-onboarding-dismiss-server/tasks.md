## 1. 後端（dev:dba 2026-12-01 審查過）

- [x] 1.1 Migration：用 `cmd/rdbms/make` 產生新 id（大於 remove-kiro 的 1796129152），以 `files/helper.go` 的 `ensureColumns` 加 `{"app_settings","onboarding_checklist_dismissed","INTEGER NOT NULL DEFAULT 0 CHECK (onboarding_checklist_dismissed IN (0, 1))"}`，`DependsOn: {1796129152}`，註冊到 `version.go`；`schema.sql` 的 `app_settings` 在 `inbox_advice_enabled` 之後同步加欄位。驗證（暫存資料庫）：新庫有欄位且預設 0；舊庫補欄位、既有列為 0；重跑為 no-op。
- [x] 1.2 [after: 1.1] 落實 Requirement「Completion view and next steps checklist」的伺服器部分：
  - **不可**把欄位加進 `models.AppSetting`、`buildAppSetting`、`assembleConfig`：`database/repository/settings.go` 的 `Save` 用 `OnConflict{UpdateAll: true}`，加進去每次存檔都會被寫回 0。讀寫改走獨立路徑（例如只 select／update 這一欄，或另建小 model）。
  - `GET /api/onboarding` 回 `dismissed`；`app_settings` 沒有 id=1 這列時回 `false`。
  - 新增 `POST /api/onboarding/dismiss`（同 settings API 的同源檢查，設定模式與執行模式都可用），只 `UPDATE ... SET onboarding_checklist_dismissed = 1 WHERE id = 1`；影響 0 列（尚未設定）回 409，不可用 INSERT 建出空設定列；已經是 1 時不再寫入（冪等，不多發事件）。
  - 確認 onboarding 即時事件在值改變時會發出（`app_settings` 寫入對應 `TopicSettings`，onboarding 事件來源要能反映）。
  
  驗證：單元測試涵蓋預設 false、dismiss 後 true、**dismiss 後再用 `Save` 存設定仍為 1**、沒有設定列時 GET 回 false 且 dismiss 回 409、重複 dismiss 不再寫入、跨來源請求被拒；契約測試 dismiss 後 GET 回 true。

## 2. 前端

- [x] 2.1 [after: 1.2] `views/js/shell/checklist.js` 改用回應的 `dismissed`，按「不再顯示」呼叫 `POST /api/onboarding/dismiss`，成功後收起；失敗時保留清單並顯示錯誤。移除 localStorage 讀寫與 `CHECKLIST_DISMISS_KEY`。`docs/design/frontend.md` 同步。驗證：test-views 調整既有「不再顯示」情境改看伺服器、新增「另一個瀏覽器（清空 localStorage）重新整理仍隱藏」與「dismiss 失敗清單保留」情境。

## 3. 整體驗證

- [x] 3.1 [after: 1.1, 1.2, 2.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；test-views 通過；契約測試一輪全綠（`GOWORK=off`）。
