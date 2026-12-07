## Why

擁有者 2026-12-06 決定（grill-me A-Q1–Q3，原型 `dist/proto/advice-send.html`）：建議卡片上的回覆草稿與待釐清問題可以一鍵用擁有者的 Telegram 個人帳號送出，省去複製貼上。這是實驗功能，預設關閉；每次送出都要擁有者確認。自動詢問（`advice-auto-ask`）依賴本變更的發送能力與發送紀錄。

## What Changes

- **新增設定** `features.advice_send`（預設 false）：設定頁「實驗功能」新增開關，說明會以你的帳號送出、每次都會確認。
- **發送能力**：user client 新增以個人帳號發文字訊息的能力，可指定話題與回覆的訊息。限流錯誤（`FLOOD_WAIT`、`PEER_FLOOD`）回傳為明確的型別。
- **發送紀錄**：新資料表 `inbox_advice_outbound`，每則代發一列，記錄建議、來源（`manual`／`auto`）、內容、目的地、回覆的訊息、Telegram 訊息 id、結果與時間。
- **API**：`POST /api/inbox/advice/{id}/send`，body 為 `{text, origin_kind: "draft"|"question", question_index?}`。
  - 檢查：功能開啟；建議已送出且未略過、未解決；user client 可用；內容 trim 後非空、4096 字以內；不得含 `[請填入`。
  - 回覆對象是這則建議輸入裡對方最後一則訊息。
  - 成功後記錄發送，並在建議討論加一筆「你代發」。
  - 回應帶 Telegram 訊息 id。
- **控制台與手機 Mini App**：
  - 回覆草稿卡片有「送出」，每題待釐清問題有「代問」。
  - 按下後開確認框（手機版從下方滑出），寫明「將以你的帳號傳到〈聊天／話題〉，回覆〈對方那句〉」，內容可以改，按「確認送出」才發。
  - 草稿有未填的 `[請填入…]` 時「送出」停用，並顯示提示。
  - 功能關閉時這些按鈕都不顯示。
- **討論紀錄**：thread API 與畫面列出代發紀錄，標示「你代發」或「助理代問」，附時間與目的地。
- **Mini App**：白名單加入 `POST /mini/api/inbox/advice/:id/send`，套用與 AI 路由相同的每通行證每分鐘 10 次上限。

## Non-Goals

- 自動詢問（另見 `advice-auto-ask`）。
- 從 Telegram 通知直接送出。
- 發送附件、編輯或收回已送出的訊息。
- 實機驗證 Telegram 限流（擁有者明令禁止，測試一律用假的 user client）。

## Capabilities

### New Capabilities

- `advice-send`：建議代發的設定、發送、紀錄、API 與畫面。

### Modified Capabilities

- `telegram-mini-app`：白名單 API 加入代發路由（以 ADDED 需求描述新增的路由與頻率限制，不改既有需求文字）。

## Impact

- Affected specs: advice-send（新）, telegram-mini-app
- Affected code: domain/settings（features）, domain/userclient（Sender）, services/userclient（發送）, cmd/rdbms/migrate/files（新 migration）, database/repository（outbound）, application/inbox（send command、thread query）, controllers/inbox, routers/console.go, routers/miniapp.go, views/js/inbox, views/js/settings, views/mini, scripts/test-views.cjs, scripts/test-mini.cjs, contract-tests, docs/design/go-inbox-db.md, AGENTS.md, CHANGELOG.md
