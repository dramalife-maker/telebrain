## Context

Advice 保存來源 ID，但通知組字未沿用 InboxRecord.chat_title／thread_title。ReceiveHub 已發布個人帳號的現有 MTProto client 與聊天室快照，名稱解析器的 topic 分支目前固定失敗。prompt 全英文且未指定輸出語言。

## Goals / Non-Goals

範圍：真實來源名稱、名稱保存與有限查詢、通知長度、繁中分析／依對話語言的草稿，以及連結資訊界線。
不包含：讓分析器開啟連結、改變工具權限、重跑已完成建議、改變批次／重試政策、增加管理面板、即時監控改名、通知或待辦流程重構。

## Decisions

### 名稱沿用與持久保存

SelectedBatch 從擷取記錄帶入非空來源名稱，inbox_advice_batches 新增 nullable source_chat_title／source_thread_title，既有 DB 使用 ensure_column 冪等遷移。建立批次後保存名稱，送達前僅對缺少的名稱補齊；重啟後沿用保存值。來源 ID 保持作為定址、去重及回覆關聯，不由模型生成名稱。替代方案是只在送達時即時查詢，但名稱會隨連線狀態消失且重啟後不可重現。

### 共用收訊連線與話題快取

AdviceRunner 以 builder 注入既有 ReceiveHub，沿用 dialog_title 的聊天室快照，缺 topic 時用 live_client clone 和原 session 的 peer_ref 呼叫 grammers 的 messages.GetForumTopicsById；只查指定 chat／topic，5 秒逾時，選取符合 ID 的非刪除、非 title_missing、非空 title。成功值存 ReceiveHub topic cache，既有同步 TitleResolver 只讀 cache，不在同步分類器內加 network block。斷線／缺 peer／失敗不影響 Advice 工作結果；不重開帳號連線。替代方案是另建 Telegram client 或在通知內保留裸 ID，前者重複 session，後者無法解決需求。

### 顯示與語言契約

來源有名稱用「聊天室 › 話題」，沒有 topic 只顯示聊天室；缺任何名稱才以該項 ID 加「名稱暫時無法取得」。標題只用可信來源資料，顯示時折疊換行並限長，整則通知不超過 adapter 上限，截斷不破壞保存的完整建議。prompt 明確要求 summary／facts／questions／next_step 使用繁體中文，reply_draft 沿用原對話語言；專有名詞保留原文。連結只有已擷取文字資訊，不宣稱讀過其內容。保留 JSON 欄名、skip 規則與唯讀限制，不用語言偵測器或第二次翻譯呼叫。

## Implementation Contract

可見結果：正常顯示來源名稱；未知名稱明確 fallback；私聊不顯示假話題；摘要等分析說明以繁中呈現，草稿配合原對話。已完成的舊通知不回頭改寫。

介面：AdviceBatchRecord／SelectedBatch 帶 nullable title；advice_store 的名稱更新方法；ReceiveHub 的 topic cache getter 及有 timeout 的 topic lookup；AdviceRunner 的可選 source hub builder。原 new() 呼叫保持相容。

驗收：失敗測試先證明現有 prompt 缺語言、通知遺失已擷取名稱，。另測試舊表補欄與冪等遷移；測試名稱經 DB 重載仍顯示、空名稱 fallback、無 topic、Unicode 與極長名稱長度、話題查詢請求／回應篩選／cache／無連線。cargo fmt --check、cargo check --all-targets、cargo test --lib --bins。模型語言輸出與真實 Telegram topic lookup 需要人工驗證，不以 mock 冒充實機結果。

## Risks / Trade-offs

- [無 live client 或 peer 不可存取] → 5 秒 timeout 與明確 fallback，允許後續未送批次補齊。
- [名稱改名] → 保存建議生成當時的名稱，topic cache 隨接收快照重置，不加入改名訂閱。
- [模型不遵循語言] → 明確 prompt 與人工驗收，不宣稱單元測試能證明真實模型永遠遵循。
