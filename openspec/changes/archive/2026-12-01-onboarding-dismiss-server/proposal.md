## Why

總覽的「下一步」清單按「不再顯示」後，標記存在瀏覽器 localStorage（`telebrain.checklist.dismissed`）。系統匣內嵌視窗與外部瀏覽器不共用 localStorage，主控台換 port 也會換一份，所以擁有者 2026-12-01 實測時清單又出現。擁有者決定改存在後端。

## What Changes

- `app_settings` 新增 `onboarding_checklist_dismissed INTEGER NOT NULL DEFAULT 0`（0／1）。
- `GET /api/onboarding` 回應多一個 `dismissed`；新增 `POST /api/onboarding/dismiss`，只把這個欄位設為 1，走 settings API 同樣的同源檢查。
- 這個欄位不屬於設定頁存檔的內容：`PUT` 設定、匯入或精靈存檔都不會改到它。
- 總覽改用 `dismissed` 決定是否顯示，移除 localStorage 的讀寫；舊的 localStorage 標記不搬。
- 完成畫面的清單不受影響。

## Non-Goals

- 設定頁「重新顯示下一步清單」（擁有者未要求，先不做）。
- 整理 `app_settings` 表（擁有者之後另案）。

## Impact

- 影響規格：`setup-wizard`。
- 影響程式：`cmd/rdbms/migrate`、`database/models`、settings repository、`application/onboarding`、`controllers/onboarding`、`views/js/shell/checklist.js`、`scripts/test-views.cjs`、契約測試、`docs/design/frontend.md`。
