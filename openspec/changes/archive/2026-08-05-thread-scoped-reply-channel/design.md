## Context

現況：`Brain`（`src/telebrain/brain.py`）是唯一一條常駐、橫跨所有 `chat_id`/`thread_id` 的 ACP session；`Executor`（`src/telebrain/executor.py`）則是每個任務 topic 各自開一條 session，跑完即關（`docs/architecture.html:854` 已記錄「開新 topic 就是開新 session」）。兩者的回覆都是被動收集 agent 串流輸出的 `TextChunk`（`agents/base.py:42-44`），最終固定用 plain text 送出（`chat/telegram.py:165-184` 無 `parse_mode`）。

新 topic 目前由 agent 自己呼叫 `dispatch` 這個 MCP 工具（`mcp/tools.py:445`）建立，並可用 `resume_run` 接續同一 topic 的後續派工（見 `dispatch-run-continuation` spec）。

白名單驗證已存在於 `TelegramAdapter._on_message()`（`chat/telegram.py:111-133`），依 `config.chat.allowed`（`config.py:23-36`，多個 chat_id、各自獨立的使用者名單）過濾收到的訊息；沒過白名單的訊息不會進入 `chat.listen()`。

## Goals / Non-Goals

**Goals:**

- Agent 能明確決定一則 Telegram 回覆用 plain / markdown / html 哪種格式呈現。
- 統一 Brain 與 Executor 的 session 生命週期模型為「每個 `(chat_id, thread_id)` 一個 session」，消除兩者各自處理 chat_id 驗證的不對稱（白名單 vs. 無此問題）。
- 不犧牲 Executor 既有的完成/逾時安全網（`_compose_report()` 的 run id/status/audit envelope）。
- 不新增額外的常駐 process；`send_message` 掛在既有 `telebrain-mcp` server 上。

**Non-Goals:**

- 不處理「一般對話」（`(chat_id, thread_id=None)`）在 telebrain 重啟後要不要 resume 既有 ACP session——現況是重啟即開新 session（`brain.py:171-196` `_ensure_session()` 從不讀取任何持久化的 session id），這是既有、刻意延後的問題（`architecture.html:854`），本次變更維持這個現況：每個 `(chat_id, thread_id)` 的 session 只存在於 telebrain process 的記憶體中，重啟即遺失，需要時重新開一條。
- 不設計 slash 指令開新 topic 的完整語法、權限模型或如何選擇 agent/cwd；只界定一個邊界：**只能開在下指令當下所在的群組，不能跨群指定**。指令本身的介面設計留待後續變更處理。
- 不設計 per-session token 建立/查表/回收的完整生命週期演算法；只界定其用途（每個 session 專屬，用於 `send_message` relay 的正確路由）與基本存在時機（session 開啟時建立，session 關閉時失效）。
- 不重新設計既有 `runs` table 的 schema；`thread-scoped-sessions` 的登記表是否重用 `runs` 的既有欄位或另建輕量結構，由 Implementation Contract 中的資料形狀決定，但不涉及既有 `runs` 欄位語意變更。
- 舊 `dispatch` 工具的底層實作程式碼是否被 slash 指令路徑重用，不在本設計文件中預先判定；只界定「agent 不能再呼叫這個能力」這個外部可觀察行為。

## Decisions

### Session-per-thread 取代 Brain 單例

不再區分「常駐大腦」與「工人」兩種角色。系統維護一份 session 登記表，key 為 `(chat_id, thread_id)`（`thread_id` 可為 `None`，代表群組的一般對話，即現行 Brain 服務的範圍）。收到一則訊息或一次 slash 指令觸發時：若該 key 已有存活的 session，重用；否則開新 session。

被取代的理由：`Executor` 本來就是這個模型的一個特例（`thread_id` 恆不為 `None`，session 用完即關）；`Brain` 是唯一的例外（`thread_id` 恆為 `None`，橫跨所有 `chat_id`）。統一後，兩種情境共用同一套「怎麼驗證這個 session 屬於哪個 chat」的機制（見下一項決策），不用分別處理。

考慮過的替代方案：維持 Brain/Executor 兩套機制，只在 `send_message` 的驗證邏輯上分岔處理（白名單 vs. token）。捨棄理由：分岔邏輯本身就是問題來源，且未來每多一種「常駐但橫跨多 chat」的角色，分岔就要再展開一次。

### Agent 主動呼叫 send_message 才算送出回覆

新增 MCP 工具 `send_message(chat_id, thread_id, text, format)`。Agent 產生的串流文字（`TextChunk`）不再被視為回覆內容；擁有該 session 的一方（見下方 relay 機制）只有在收到 `send_message` 呼叫後才會把內容送到 Telegram。

等待期間的即時性由既有的 `ToolEvent` 驅動狀態訊息 `edit()` 機制提供（`executor.py:151-182` 的 `STATUS_EDIT_INTERVAL` 模式沿用），不做文字內容的即時預覽——原本的預覽機制在長回覆時常出現破碎字句，且已有工具呼叫提示可以緩解等待感。

考慮過的替代方案：保留被動收集當作預設回覆、`send_message` 僅在需要非 plain 格式時才使用（並存模式）。捨棄理由：並存需要額外邏輯判斷「這輪是否已經被 agent 自己送出」以避免重複送兩則，比起「一律要求主動呼叫」更複雜。

### 格式由 agent 顯式宣告，預設 plain，每輪重置

`send_message` 的 `format` 參數僅接受 `"plain"`、`"markdown"`、`"html"`，省略時視為 `"plain"`。格式狀態不跨輪保留——每次 `send_message` 呼叫的 `format` 只對這次呼叫生效，不影響同一 session 未來其他輪次的預設值。

理由：ACP 的 `session_update` 只提供連續文字串流（`agents/acp.py:135-149`），沒有 side-channel 可以夾帶格式中繼資料，顯式工具呼叫是最不脆弱的做法；`plain` 預設是因為 Telegram 對未跳脫的 Markdown/HTML 語法會直接拒絕整則訊息（`BadRequest`），沒有指定格式時選最不會失敗的選項。

### send_message 掛在既有 telebrain-mcp，relay 用 process 內記憶體，不落 DB

`send_message` 是 `Tools` class（`mcp/tools.py`）的新方法，跟 `mytodo_add` 等工具註冊在同一個 `telebrain-mcp` server 上（`mcp/server.py`），不另開第二個 MCP server。

`Tools.send_message()` 被呼叫時，把 `(text, format)` 寫進 `telebrain-mcp` 這個 process 自己持有、以 `(chat_id, thread_id)` 為 key、以 `asyncio.Lock`（或等效鎖）保護的記憶體字典，不寫入 SQLite。同時在 `mcp/server.py` 既有的 ASGI app 上新增一條內部 HTTP 路由（沿用 `BearerAuth` 中介層做認證），供擁有該 `(chat_id, thread_id)` session 的主程式在 `session.prompt()` 結束後呼叫，取回（並刪除）這筆待送內容。

理由：這筆內容是單一輪次、存活時間以秒計的資料（格式每輪重置的決策已經確立這個生命週期），不需要 DB 的耐久性；省去新表與 migration。代價：若 `telebrain-mcp` 這個 subprocess 恰好在這幾秒內重啟，待取的內容會遺失——但因為內容本來就是單輪次的，遺失後退回「沒有收到 send_message」的既有 fallback 行為（見 Implementation Contract），不是資料完整性問題。

考慮過的替代方案：
1. 另開一個獨立的 telegram MCP server，`send_message` 直接打 Telegram Bot API（不 relay 回主程式）。捨棄理由：這會重複實作一份 Telegram 呼叫邏輯（`TelegramAdapter` 已經有），且 Executor 現有的 `_compose_report()` envelope／逾時安全網邏輯全部要重新設計。
2. 用 DB table 做 relay（比照 `runs` table 的模式）。捨棄理由：內容耐久性需求極低，DB 的好處（撐過重啟）用不到，只多了 schema／migration 的維護成本。

### 白名單維持在既有收訊息關卡，不在 send_message 重複驗證

`send_message` 不驗證 `chat_id` 是否在 `config.chat.allowed` 內。理由：能呼叫到 `send_message` 並被成功 pop 走的內容，前提是主程式手上有一個對應 `(chat_id, thread_id)` 的存活 session；而這樣的 session 只可能源自一則已經通過 `TelegramAdapter._on_message()` 白名單檢查（`chat/telegram.py:111-133`）的訊息，或是一次同樣經過該白名單、在群組內下達的 slash 指令。因此白名單保護沒有被移除，只是不需要在 `send_message` 這一層重複做。

風險邊界：若 `send_message` 帶入的 `chat_id`/`thread_id` 跟呼叫者實際擁有的 session 不一致（例如 agent 產生錯誤的 id），寫入的內容不會被任何人 pop 走，屬於靜默丟棄，不會外洩到其他 chat（見 Implementation Contract 的失敗行為）。

### dispatch 工具移除，新 topic 改由 slash 指令觸發且不可跨群

Agent 端可呼叫的 `dispatch` MCP 工具（含開新 topic 與 `resume_run` 接續兩種用法）整個從 agent 可用的工具清單移除。新 topic 的建立改由使用者在 Telegram 群組內輸入 slash 指令觸發；該指令只能在下指令當下所在的群組開新 topic，不能指定其他 chat_id。

理由：`resume_run` 原本存在的目的（接續同一 topic 的對話）在 session-per-thread 模型下不再需要——同一個 topic 本來就對應一條存活的 session，agent 可以直接在對話裡繼續，不需要「派一個新 run 去接續」這個中介概念。「不可跨群」的邊界確保新 session 的 `chat_id` 天然繼承已通過白名單的來源（下指令的訊息本身就先過了 `_on_message()` 的白名單），不需要額外驗證。

`dispatch` 底層實作（開 topic、建 run 等）是否被 slash 指令路徑重用，屬於 tasks.md 階段依實作情況決定的範圍，本設計文件只界定 agent 端能力的移除。

### /reset 的語意調整為「重載當下 session」

現行 `/reset`（`brain-session-reload` spec）重載的是「唯一那條常駐大腦 session」。Session-per-thread 之後，`/reset` 改為重載下指令當下所在 `(chat_id, thread_id)` 對應的那個 session：關閉現有 session（若存在）、開一條新的並送出 briefing，行為跟現行邏輯相同，只是作用範圍從全域改成單一 session。

## Implementation Contract

**Session 登記表**
- 資料形狀：`(chat_id, thread_id) -> session handle`，`thread_id` 可為 `None`。存活於主程式（`telebrain` 主 process，非 `telebrain-mcp`）的記憶體中，不持久化（見 Non-Goals）。
- 生命週期事件：
  - 收到訊息或 slash 指令時，若對應 key 無存活 session，呼叫 `AgentBackend.open_session()` 建立；若有，直接對現有 session 呼叫 `prompt()`。
  - `thread_id` 不為 `None` 的任務 session：任務完成或逾時後關閉（沿用 Executor 現行的 `session.close()` 行為）。
  - `thread_id` 為 `None` 的一般對話 session：維持現行 Brain 的存活策略（`session_reset_after_hours` 逾時規則沿用）。

**`send_message` MCP 工具**
- 簽章：`send_message(chat_id: str, thread_id: str | None, text: str, format: str = "plain") -> str`，註冊於 `telebrain-mcp`（`Tools` class，`mcp/tools.py`），`format` 僅接受 `"plain"` / `"markdown"` / `"html"`，其他值視為輸入錯誤並回傳文字說明，不寫入 relay 字典。
- 行為：驗證通過後，upsert 進 process 內記憶體字典（`(chat_id, thread_id)` 為 key），覆寫該 key 既有的未取值內容（同一 session 同輪多次呼叫時，後者覆蓋前者）。

**內部 relay HTTP 路由**
- 掛在 `mcp/server.py` 既有 ASGI app 上，沿用同一個 `BearerAuth` 中介層。
- 語意：以 `(chat_id, thread_id)` 查詢並刪除（pop）對應項目；查無資料回傳明確的「無待送內容」訊號（而非與正常內容同構的空字串），供呼叫端區分「agent 沒呼叫」與「agent 送了空字串」兩種情況。

**`ChatAdapter` 介面**（`chat/base.py`）
- `send()`／`edit()` 新增 `format: Literal["plain", "markdown", "html"] = "plain"` 參數。
- `TelegramAdapter`（`chat/telegram.py`）內部映射：`"markdown"` → python-telegram-bot `ParseMode.MARKDOWN_V2`、`"html"` → `ParseMode.HTML`、`"plain"` → 不帶 `parse_mode`。

**Executor 收尾行為**
- `_execute()` 在 `session.prompt()` 結束後（含正常完成、`asyncio.TimeoutError`、例外三種路徑），一律呼叫 relay 路由以自己的 `chat_id`/`thread_id` 嘗試取回內容：
  - 取到內容：以該內容作為 `_compose_report()` 的 `body`，套用對應 `format` 送出（`_chat.send()`，沿用既有的「完成時送新訊息、不編輯進度訊息」規則）。
  - 沒有內容（agent 全程未呼叫 `send_message`）：`body` 使用現行 fallback 文案（`"（agent 沒有輸出文字）"` 的等義訊息，反映「沒有收到 send_message」而非「沒有文字輸出」），`_compose_report()` 的 envelope（run id/status/audit）仍照常組裝並送出——安全網行為不變。

**一般對話（原 Brain）收尾行為**
- 每輪 `prompt()` 結束後，同樣嘗試取回內容：取到則依格式送出正式回覆；沒有取到則比照現行 `reply = self._text() or "（沒有回應）"` 的精神，送出一則固定的系統文案（例如「（沒有回應）」），維持「使用者一定會收到某種回覆」的既有保證。

**失敗與邊界情況**
- `send_message` 的 `chat_id`/`thread_id` 若不對應任何存活 session：內容被寫入 relay 字典但永遠不會被 pop，最終被同 key 的下一次寫入覆蓋，或留在記憶體中——為避免無界成長，relay 字典的項目數上限為一個固定值（例如同時存活 session 數的合理上限），超過時淘汰最舊的未取值項目。這不是資料遺失的問題，因為這類項目本來就對應不到任何會來讀取的一方。

**驗收方式**
- `send_message` 呼叫後，對應 session 的 `_execute()`/一般對話收尾邏輯能在單元測試中以直接呼叫 relay 的方式驗證「取到內容、格式正確套用」與「未取到內容、fallback 文案送出」兩種路徑。
- `ChatAdapter` 的 fake/test double 需能斷言 `send()`/`edit()` 收到的 `format` 參數值。
- `dispatch` 從 `TOOL_NAMES`（`mcp/tools.py:19-31`）移除後，既有涵蓋 `dispatch` 的測試（`test_mcp_tools.py`、`test_executor.py` 等）需要更新或移除對應案例。

## Risks / Trade-offs

- **[Risk]** `telebrain-mcp` subprocess 在 `send_message` 呼叫之後、relay 被 pop 之前重啟，該輪回覆遺失 → **Mitigation**：內容本屬單輪次、非持久性資料，遺失後走既有 fallback 文案，使用者看到的是「這輪沒收到格式化內容」而非資料損毀或系統當機。
- **[Risk]** Agent 呼叫 `send_message` 時帶入錯誤的 `chat_id`/`thread_id`，內容永遠不被讀取 → **Mitigation**：relay 字典設上限並淘汰最舊項目，避免無界記憶體成長；此類呼叫對使用者而言等同「agent 沒有回覆」，行為與其他 fallback 情境一致。
- **[Risk]** 移除 `dispatch` 是 BREAKING 變更，任何依賴 agent 自主開新 topic 的既有工作流程（若存在）會失效 → **Mitigation**：由使用者明確在本次討論中確認拔除，且短期內以人工 slash 指令取代；已記錄於 proposal 的 BREAKING 標記。
- **[Risk]** 一般對話 session 重啟後仍然失憶（維持現況，非本次修復範圍）→ **Mitigation**：已在 Non-Goals 中明確排除，維持既有已知限制，未來由另一個變更處理。

## Migration Plan

1. 先實作 `ChatAdapter`/`TelegramAdapter` 的 `format` 參數與 relay 機制（`send_message` 工具、內部 HTTP 路由、記憶體字典），此階段可與現行被動收集機制並存測試。
2. 切換 `Executor._execute()` 與一般對話收尾邏輯改讀 relay 結果，被動收集的 `TextChunk` 停止被當成回覆內容（僅保留給 `ToolEvent` 驅動的狀態提示使用）。
3. 將 Brain 併入 session-per-thread 登記表，移除 `Brain` 作為獨立 class 的橫跨全 chat 邏輯。
4. 從 `TOOL_NAMES` 移除 `dispatch`，同步更新受影響測試；`/reset` 語意調整為當下 session。
5. 新 topic 的 slash 指令觸發路徑留待後續變更實作（不可跨群的邊界已在本次確立，但指令介面設計不在本次範圍）。

沒有需要資料遷移的既有資料（relay 內容不持久化；`runs` table schema 不變）。若切換後發現問題，可回退到被動收集機制作為臨時措施（`format` 恆為 plain），但因為這是行為性變更而非資料結構變更，回退不需要額外的資料修復步驟。
