## Context

- 擁有者判斷：`outgoing := message.Out || senderID == operator.UserID`（services/userclient/mapping.go:92），可靠。
- @ 判斷：Telegram `mentioned` 旗標或內文含 `@<username>`（mapping.go:113-117），存在 `Observed.MentionsOperator`；`RepliesToOperator` 用於擷取（domain/inbox/capture.go:33），兩者都沒進 `Record`（domain/inbox/record.go:26-39）。
- 紀錄存在每個聊天的 JSONL 檔，新增選填欄位不需要 migration。
- 快照行：`FormatLine`（domain/inbox/advice_snapshot.go:72）格式 `[date] from sender (ID: n, inbound|outbound): text`。

## Decisions

### 設定

- 擁有者已同意新增這個 app_settings 鍵。

- `inbox.owner_aliases`：字串陣列，預設空；儲存時去空白、去重複（不分大小寫）、最多 10 個、每個 2–20 字，違反就拒絕儲存並指出哪一個。
- 設定頁收件匣區：「別人怎麼稱呼你」，以逗號分隔輸入；說明文字：「群組裡提到這些稱呼的訊息也會收進來。請只列夠獨特的稱呼，像『老闆』這種常見詞可能收進很多不相干的訊息。」

### 收訊與紀錄

- 稱呼比對在 `domain.ShouldCapture`（user client 讀不到設定）：非 outgoing 訊息文字（小寫比對）含任一稱呼時，記下第一個命中的稱呼。
- 擷取規則：群組的對方訊息在 @擁有者、回覆擁有者或命中稱呼時擷取。
- 回覆擁有者的判法（Telegram 的 `mentioned` 旗標同時涵蓋 @ 與回覆）：有旗標、確實回覆某則訊息（話題根不算）、內文沒有 @帳號或名稱提及 → 回覆；其餘有旗標的 → @。
- 同名判斷不算該行自己的發言者。
- 擁有者顯示名稱要 user client 連上過一次才有；之前 prompt 只列 @帳號與稱呼。
- 設定欄位接受半形逗號、「，」、「、」分隔。
- `Record.ToOwner *ToOwner`（JSON `to_owner`，`omitempty`）：`{"kind":"mention"|"reply"|"alias","alias":"..."}`；優先序 mention > reply > alias；outgoing 不寫。
- 擁有者顯示名稱：user client 取自身資料時一併保存 first/last name（`operator` 結構），供 prompt 使用。

### 快照標記

- `FormatLine` 在 `(ID: n, inbound)` 後加：`（@你）`、`（回覆你）`、`（提到你：<稱呼>）`；稱呼經 `sanitizeUntrustedField`。
- 同名判斷：建快照時收集同一聊天在快照與其上下文中 inbound 紀錄的 `from` 名字；若有任一名字（小寫）包含命中的稱呼，該行改標 `（提到「<稱呼>」，群組裡有同名的人）`。
- 標記計入每行長度預算。

### Prompt

- 共同區塊（初次分析、重新評估、自動代問；重新評估既有的 outbound 說明與日期保留，不重複）：
  - `outbound` 行是擁有者本人（建議的對象），`inbound` 行是對方。
  - 擁有者的顯示名稱、@帳號、稱呼清單（消毒後）。
  - `（@你）`、`（回覆你）` 是 Telegram 確認的；`（提到你：…）` 是文字比對，`（…群組裡有同名的人）` 要看上下文判斷；沒有標記但文字提到這些名字時，也只能當參考。
  - `Today is YYYY-MM-DD (Asia/Taipei).`（初次分析、自動代問新增）。
- 擁有者名稱與稱呼屬於擁有者的設定，放在 untrusted 區塊之外；仍去角括號。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - 設定測試：預設空、正規化、上限、拒絕過長或過多。
  - 擷取測試：群組對方訊息含稱呼被擷取、不含不擷取、大小寫不敏感、outgoing 不判斷。
  - 紀錄測試：`to_owner` 三種與優先序；舊紀錄（無欄位）照常讀。
  - 快照測試：三種標記、同名標記、舊紀錄無標記。
  - prompt 測試：三種 prompt 含 outbound 說明、名稱、稱呼、標記說明、日期。
  - 畫面測試：設定欄位。
  - 契約測試（`GOWORK=off`），含白名單群組只提稱呼的訊息被擷取。