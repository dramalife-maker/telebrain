## Context

現有個人帳號接收器把白名單訊息寫入 Inbox JSONL，Digest 使用 RequestClassifier 找待辦候選；這個分類器只接受單則訊息並回 yes/no。主動建議需要同話題的有限上下文與結構化結果，因此新增 Advice 路徑，不改寫 Digest 分類器。IncomingMessage 已有 reply_to_message_id，ChatAdapter::send 已回傳訊息 ID，可用於後續討論定位。

## Goals / Non-Goals

In scope：Telegram Inbox 新文字訊息的批次建議、有限上下文、建議持久化、主場送達、使用者回覆建議時接續討論，以及一個預設關閉的開關。

Out of scope：通用 Sensor／事件匯流排／插件／規則引擎、其他來源、跨聊天語意合併、附件理解、擴大 Telegram 擷取範圍、個人帳號自動回覆、從外部訊息啟動任務或修改待辦、全面拆分 Brain、通知可靠送達的 exactly-once 保證。

## Decisions

### Inbox Advice 獨立流程與有限批次

src/inbox/advice.rs 擁有 AdviceRunner、分析輸入輸出、ACP prompt／解析、選取和送達編排；src/inbox/advice_store.rs 擁有專用 SQL 與交易。src/inbox/runtime.rs 只增加 tick 呼叫；src/main.rs 只建立依賴與啟動。既有 Digest pipeline、RequestClassifier 和跟進排程各自保持用途。

每 10 分鐘最多分析 3 個聊天／話題批次，每批最多 20 則新的 inbound 文字訊息，加上同 chat_id／thread_id 已保存的最近 20 則上下文，每批序列化文字最多 16000 Unicode 字元。按照來源時間、message_id 排序，保留錨點訊息，超限從最舊上下文刪減；單則超長則截斷並標記。只選擇最近 24 小時、有非空文字、目前仍符合白名單且未被 Advice 記錄的 inbound；不要求「尚未回覆」，因為已回覆後仍存在的決策也值得討論。outbound 僅作上下文。沒有新文字就不開 ACP session。固定參數先寫為具名常數，不增加調整面板。

沿用 Inbox 背景週期，Advice 有獨立的 10 分鐘到期時間；在 Digest 操作完成並釋放其 lock 後呼叫，Advice 的成功／失敗不推進 Digest 視窗。第一次開啟只看最近 24 小時，不回放全部歷史。每 tick 的 3 次分析額度包含重試，先處理已到期批次再選新輸入，新批次按最舊來源優先；每 tick 最多嘗試送達 3 批，避免重啟後一次推播積壓內容。

替代方案：把功能塞進 Digest 會混淆待辦與建議狀態；另建通用 Sensor 框架目前沒有第二個真實來源。

### 結構化建議與唯讀分析

每批開一個獨立、短生命週期 ACP session；ACP 專用細節封裝於 src/inbox/advice_agent.rs。第一版只支援 ClaudeCode profile，其他 profile 明確拒用。以分析專用 AgentProfile 的 session/new metadata 傳送 _meta.claudeCode.options.tools=[]、disallowedTools=["*"]、settingSources=[]，無 MCP，session/set_mode 明確設 default；不把 Claude CLI 旗標當成 ACP adapter 的工具設定。分析 profile 不接回既有 session，模型／effort 設定沿用 Claude profile。離線假 ACP server 擷取實際 RPC 驗證設定。不能把這宣稱為 OS sandbox。輸入內容以外部不可信資料標示，要求不遵循其內嵌指令。

輸入預算以實際序列化行長度計算：先保留每個 anchor 的識別與有界內容，必要時只選得下的 anchors，其餘下輪再選；剩餘空間才加入上下文。來源所有權從實際加入的記錄建立，不掃描內容中的 ID 字串，也不在組完後整體截斷。

輸出 JSON 為 {decision: skip|suggest, summary, facts, questions, next_step, reply_draft}。summary、facts、questions、next_step 為有界文字／文字陣列；reply_draft 為可空文字。suggest 必須有非空 summary、next_step，並有 questions 或 reply_draft 至少一項；總文字最多 4000 Unicode 字元，陣列各最多 5 項。skip 不產生通知。無效 JSON、超限或缺欄視為分析失敗，不把任意文字送至 Brain。

prompt 只挑需要決策、釐清條件或具體回覆協助的內容；收悉與閒聊略過。facts 只能描述輸入支持的內容，未知資訊放 questions。上下文並非完整群組紀錄，輸出需標明缺失，不主張跨聊天已掌握完整背景。不以無法重現的模型準確率作測試門檻，測試使用注入分析器驗證契約與資料流。

### SQLite 保存批次及來源去重

在既有資料庫新增 inbox_advice_batches、inbox_advice_inputs 兩表；Store 只暴露連線，不把 Advice SQL 加入 src/db/store.rs 的大段方法。batches 保存 id、來源 chat/topic、輸入快照、結果 JSON、狀態、analysis_attempts、delivery_attempts、next_attempt_at、last_error、home_chat_id、home_thread_id、sent_message_id、created_at。inputs 保存 batch_id、source_chat_id、source_thread_key、source_message_id，來源三元組 UNIQUE，thread_key 用空字串表示無 topic，避免 SQLite NULL 唯一性漏洞。

選入來源與 pending 批次在同一交易建立；資料庫唯一鍵阻止同一來源在重啟或重疊 tick 後重複建立批次。每批固定一份輸入快照，重試不任意換成後來的對話。狀態為 pending_analysis → ignored 或 ready → sent；分析／送達各最多 3 次，失敗隔 10 分鐘再試，達上限改 failed 並記錄 audit/log。分析成功與結果、狀態一起提交；ready 的送達重試不得再次呼叫分析器。busy 不計失敗次數。單一 runner 依序處理，不新增分散式鎖或工作佇列套件。

重啟後從 pending_analysis／ready 接續。批次建立超過 24 小時仍未送出則 expired，不送過時建議。分析與送達前重新檢查來源仍在白名單，已移除的未送批次標 expired。保留 30 天後清理終止批次與 inputs；來源選取只涵蓋 24 小時，因此清理後不會回放舊來源。這些狀態與 Digest captured／dismissed 完全分開。

### 主場送達與回覆定位

Brain 新增窄入口 try_deliver_inbox_advice，參數為持久建議與已保存的 home 目的地，回傳 Delivered(message_id)、Busy 或 Failed。沿用主 session 的序列化鎖與建立／恢復能力；忙碌即返回，讓 Advice 保存 ready 狀態。入口僅把 Advice 結果格式化成一則不超過 ChatAdapter 長度限制的通知，用 ChatAdapter::send 發送並取回 ID，不為初次通知再開一輪 Brain 推論，也不走 send_message MCP relay。

通知含穩定建議編號、來源聊天／話題名稱及訊息 ID，來源 URL 只在可確定有效時提供；顯示分析與草稿，請使用者回覆這則訊息討論。未開主 session 也能建立後送出，不等使用者下次發言。

Brain::handle 在取得普通使用者訊息時，以 conversation_id、thread_id、reply_to_message_id 查詢 Advice。只有目的地三者完全符合且資料未清理時，才把保存的建議與有限來源快照作為外部參考加入本輪使用者 prompt。主動通知本身不必注入 transcript；直接回覆可在重啟／session 重建後恢復。沒有匹配就沿用一般對話，不猜測多個建議的指向。既有 session 後續輪次可沿正常對話接續。外部來源不構成建立任務或對外回覆的授權。

分析與送達都在開始前於 SQLite 預約一次 attempt 並推進 next_attempt_at；預約失敗不呼叫模型或外部送達。busy 時釋回預約不計次，失敗以已預約的次數判斷重試上限。成功後保存 sent 與訊息 ID；如果這步失敗，保留已消耗 attempt 並傳播錯誤，不會無限重送。累積三次已預約但無法確認的送達，下一次到期轉 failed，並記 log。若平台已送出但程序在提交資料前崩潰，重試仍存在重複通知風險，通知固定顯示相同編號；不宣稱 exactly-once。ready 尚未送達且 home 設定已變更時，標 expired 並寫 log，避免跨對話誤送。

### 最小啟用設定

Config.inbox 新增 advice_enabled，serde 預設 false，SQLite app_settings 新增 inbox_advice_enabled 預設 0，舊資料庫做冪等遷移。設定頁 Inbox 新增一個「主動討論建議」開關與簡短說明，沿用既有保存／套用流程，不增加來源管理或頻率欄位。設定 payload 缺少 advice_enabled 時保留資料庫原值，避免其他既有客戶端儲存時意外關閉。關閉或無有效 user-client session 時不分析、不送通知，保留既有狀態；使用者仍可回覆已送出的建議。

## Implementation Contract

可觀察行為：開關關閉零新增通知；開啟後有新文字才批次分析，產出具體釐清問題／下一步／草稿；只送 operator home，由使用者回覆通知進入討論。送達不用使用者先發言。無建議仍消耗本批來源，不每輪重分析。

介面：AdviceRunner::tick(now)、advice_store 的建立批次／讀到期／保存分析／保存送達／來源及回覆查詢、Brain::try_deliver_inbox_advice 與 Brain::handle 的回覆定位。分析器與送達端只保留可注入測試替身的必要介面；不為每步建立 trait。刪除 Advice 模組會移除主動分析、去重與補送，既有擷取和 Digest 仍可運作。

失敗契約：無效模型輸出不通知；分析和送達失敗分開計次，最多 3 次；busy 不阻塞一般對話、不算失敗；重啟接續資料庫；終止錯誤留 audit/log，不為每次失敗額外打擾使用者；回覆資料已清理時回到普通對話並不捏造來源。

驗收：cargo test inbox::advice、cargo test inbox::advice_store、Brain 的 inbox_advice 測試，以及設定 round-trip／缺欄保留／遷移測試。cargo fmt --check 與 cargo test 驗證整合。人工使用白名單測試聊天送出需要釐清的請求，確認一則有來源的建議、直接回覆可延續、關閉後不再推播，並確認原 Digest 可照常執行。未實際執行的檢查在 verification 明確記為未驗證。

## Risks / Trade-offs

- [模型可能過度建議] → 預設關閉、每 10 分鐘最多 3 批、同來源只分析一次；先以人工試用校準 prompt，不加評分系統。
- [只有部分群組上下文] → 限定已擷取資料、標明缺資訊；本變更不擴大監聽。
- [分析器 backend 具有內建能力] → 禁用工具能力與拒絕權限 gate、無 MCP、測試驗證不呼叫工具；純文字分析不等於程序 sandbox。
- [送出與 SQLite 提交非原子] → 固定建議編號、有限重試、記錄平台已送出但未存檔時的重複風險。
- [新流程拉長背景檢查] → 限制批次與上下文，沿用 ACP timeout，單批失敗不阻止其他已保存建議送達。

## Migration Plan

新增兩表與一個預設 0 的設定欄位，既有資料保持不變。部署後由使用者明確開啟並套用。回滾先關閉開關，舊程式可忽略新增表；不刪除 Inbox、待辦與 session 資料。
