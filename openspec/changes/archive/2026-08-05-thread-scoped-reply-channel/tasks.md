## 1. ChatAdapter 格式支援

- [x] 1.1 `ChatAdapter.send()`/`ChatAdapter.edit()`（`chat/base.py`）簽章加上 `format: Literal["plain","markdown","html"] = "plain"` 參數；行為對應需求 "ChatAdapter delivers replies using the requested format"。驗證：新增/更新 fake ChatAdapter 測試，斷言呼叫時收到的 `format` 值被正確傳遞。
- [x] 1.2 `TelegramAdapter.send()`/`edit()`（`chat/telegram.py`）依 `format` 呼叫 python-telegram-bot 時分別帶入 `ParseMode.MARKDOWN_V2`、`ParseMode.HTML`，`plain` 不帶 `parse_mode`；對應 "ChatAdapter delivers replies using the requested format" 的 markdown/html/plain 三個 scenario。驗證：`tests/test_telegram.py` 新增三個案例分別斷言送出的 `parse_mode` 值。

## 2. send_message 工具與 relay 機制

- [x] 2.1 在 `Tools`（`mcp/tools.py`）新增 `send_message(chat_id, thread_id, text, format="plain")` 方法，`format` 不在允許值內時回傳錯誤訊息且不寫入 relay；對應設計決策「Agent 主動呼叫 send_message 才算送出回覆」與「格式由 agent 顯式宣告，預設 plain，每輪重置」，以及需求 "send_message is the only path for an agent reply to reach Telegram" 與 "Reply format defaults to plain and resets every turn"。驗證：`tests/test_mcp_tools.py` 新增案例涵蓋合法/非法 `format`。
- [x] 2.2 `send_message` 呼叫時把 `(text, format)` upsert 進 `telebrain-mcp` process 內、以 `(chat_id, thread_id)` 為 key、有鎖保護的記憶體字典，不寫入 SQLite；對應設計決策「send_message 掛在既有 telebrain-mcp，relay 用 process 內記憶體，不落 DB」與需求 "send_message relays through the owning process rather than calling Telegram directly"。驗證：新增測試以同一 key 連續呼叫兩次 `send_message`，斷言後者覆蓋前者。
- [x] 2.3 在 `mcp/server.py` 既有 ASGI app 新增一條內部 HTTP 路由，沿用 `BearerAuth`，依 `(chat_id, thread_id)` 查詢並刪除（pop）relay 字典中的項目，查無資料時回傳可區分於「空字串內容」的明確訊號；並為該字典設定項目數上限，超過時淘汰最舊的未取值項目以避免無界成長。對應需求 "Owning process retrieves and consumes the relayed reply" 與 "No relayed reply is a distinguishable state"，以及設計文件 Risks 中「agent 帶入錯誤 chat_id/thread_id」的緩解措施。驗證：新增測試涵蓋「有資料時回傳並清除」「無資料時的訊號」「寫入超過上限筆數時最舊項目被淘汰」三種情況。
- [x] 2.4 `send_message` 不對 `chat_id` 執行 `config.chat.allowed` 白名單檢查；對應設計決策「白名單維持在既有收訊息關卡，不在 send_message 重複驗證」與需求 "send_message does not re-validate the chat allowlist"。驗證：新增測試以任意 `chat_id`（含不在白名單中的值）呼叫 `send_message`，斷言呼叫成功且未觸發白名單查詢。

## 3. Session-per-thread：Brain 併入 Executor 的模型

- [x] 3.1 建立一份以 `(chat_id, thread_id)` 為 key 的 session 登記表（主 telebrain process 記憶體內，非持久化），對應設計決策「Session-per-thread 取代 Brain 單例」與需求 "Each chat/thread maps to exactly one session"；`thread_id` 為 `None` 代表一般對話。驗證：新增測試對同一 key 連續兩次觸發，斷言第二次重用同一個 session 物件；對不同 key 觸發，斷言各自開新 session。
- [x] 3.2 移除 `Brain` class 橫跨所有 chat 的常駐邏輯，改為透過 3.1 的登記表處理一般對話（`thread_id=None`）與任務 topic（`thread_id` 不為 `None`），登記表僅存在於 process 記憶體、不持久化；對應需求 "Sessions do not persist across telebrain restarts"。驗證：`tests/test_brain.py`／`tests/test_executor.py` 更新為透過統一的登記表介面測試，斷言以新的登記表實例（模擬重啟）處理同一 key 會開新 session 而非沿用舊的。
- [x] 3.3 Executor 的 `_execute()` 在 `session.prompt()` 結束後（正常完成／`asyncio.TimeoutError`／例外三種路徑），一律呼叫 2.3 的 relay 路由取回內容，取到則作為 `_compose_report()` 的 `body` 並套用對應 `format` 送出，取不到則用現行 fallback 文案且仍照常組裝 envelope；對應需求 "A finished turn without a send_message call still produces a reply" 的 "Task topic falls back to the completion report" scenario。驗證：`tests/test_executor.py` 新增三個案例（正常完成有/無 relay 內容、逾時無 relay 內容），斷言送出內容與 `format` 正確。
- [x] 3.4 一般對話（`thread_id=None`）的每輪收尾同樣呼叫 relay 路由，取到則依格式送出正式回覆，取不到則送出固定 fallback 文案；對應需求 "A finished turn without a send_message call still produces a reply" 的 "General conversation falls back to a fixed message" scenario。驗證：新增測試涵蓋「有 relay 內容」與「無 relay 內容」兩種路徑，斷言送出內容與 fallback 文案。

## 4. 新 topic 由 slash 指令觸發，agent 端 dispatch 移除

- [x] 4.1 從 `TOOL_NAMES`（`mcp/tools.py:19-31`）移除 `dispatch`，agent 端不再能呼叫它；對應設計決策「dispatch 工具移除，新 topic 改由 slash 指令觸發且不可跨群」與需求 "New topics are opened only through a slash command, scoped to the invoking chat" 的 "Agents cannot initiate a new topic" scenario，以及被移除的 "Dispatch continues an existing task topic"、"Continuation resolves through the topic, not the referenced run"、"Continuation inherits the agent and honours the requested mode"、"Dispatch rejects unusable continuation targets"、"One topic displays one run number" 五項需求。驗證：`tests/test_mcp_tools.py` 移除／更新涵蓋 `dispatch` 的既有案例，新增案例斷言 `dispatch` 不在已註冊工具清單中。
- [x] 4.2 新增一個群組內的 slash 指令，觸發時在下指令當下所在的 `chat_id` 開新 topic 並註冊對應的 3.1 session，且不接受指定其他 `chat_id`；對應需求 "New topics are opened only through a slash command, scoped to the invoking chat" 的 "Slash command opens a topic in the current chat" scenario。驗證：`tests/test_commands.py` 新增案例，斷言指令觸發後新 topic 開在發送指令的 `chat_id`，且指令沒有可傳入其他 `chat_id` 的參數。

## 5. /reset 語意調整為當下 session

- [x] 5.1 `/reset`（`commands.py`）改為關閉並重開下指令當下所在 `(chat_id, thread_id)` 對應的 3.1 session（含無現有 session 時直接開新的情況），並送出 briefing 與成功確認；對應設計決策 /reset 的語意調整為「重載當下 session」與需求 "User can force-reload the brain session via slash command" 的四個 scenario。驗證：`tests/test_commands.py` 更新既有案例，斷言 `/reset` 只影響下指令當下的 `(chat_id, thread_id)`，不影響其他 chat/thread 的 session；含 `/reset@SomeBot` 形式的案例。
- [x] 5.2 `/help`／`/start` 的說明文字更新為「`/reset` 重載目前 chat/thread 對應的 session」，不再描述成「唯一的常駐大腦 session」；對應需求 "Help lists the reset command"。驗證：`tests/test_commands.py` 斷言 `/help` 回覆內容包含更新後的描述。

## 6. 收尾與既有測試/文件更新

- [x] 6.1 更新 `README.md` 中描述 `dispatch`、Brain 常駐 session 的段落，反映 session-per-thread 與 slash 指令開 topic 的新行為，不再出現已移除的 `dispatch`/`resume_run` 描述。驗證：人工比對 `README.md` 內容與 proposal/design 一致。
- [x] 6.2 確認以上變更不破壞既有測試涵蓋範圍。驗證：`pytest` 全數通過。
