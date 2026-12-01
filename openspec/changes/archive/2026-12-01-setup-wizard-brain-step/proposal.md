## Why

第一次使用的目標使用者是一般人：會自己申請 Telegram bot，但不會安裝 CLI 或 ACP。目前簡易設定直接把大腦預設成 `claude-code`，使用者沒裝 `claude-agent-acp` 時，要等到第一次在 Telegram 對話失敗才會發現，而且看不出原因。擁有者也希望讓使用者自己選大腦，因為有些人主要用其他工具。

決策來源：2026-11-27 與擁有者的首次使用流程訪談。精靈拆成三份：本份（大腦步驟）、`setup-wizard-skeleton`（精靈骨架）、`setup-wizard-inbox-step`（收件匣步驟）。

## What Changes

- 新增設定 API，設定模式與執行模式都能用：
  - 列出 5 種大腦 profile（claude-code、cursor、agy、kiro、codex），以及各自的預設指令是否在 PATH 上找得到。
  - 對指定的 profile 做一次連線握手，只啟動、初始化、關閉，不送訊息、不花額度。回傳成功或失敗原因。
- 設定精靈新增「選大腦」步驟，排在 bot token 之前：
  - 5 種全部列出，即時顯示「已安裝」或「未安裝」。
  - 未安裝的可以展開教學：3 到 5 個步驟、可複製的指令、官方連結，不放截圖。
  - 選了已安裝的大腦會自動握手；失敗時顯示原因，但不擋下一步。
  - Kiro、Codex 旁邊標示「收件匣的主動建議、分類、討論不能用」。
- 精靈不問模型和 effort，存檔時用該 profile 的預設值。
- 教學文字跟程式一起進版控，放在 `views/`。
- 不代為安裝任何東西。

## Impact

- 新規格 capability：`setup-wizard`。
- 影響程式：`controllers/settings`（或新的 setup controller）、`application/settings`、`services/agent`（握手）、`domain/settings`（`ProfileDefaults`）、`routers`、`views/`（簡易設定表單、教學內容）、`scripts/test-views.cjs`、契約測試。
- 不改資料庫結構。
