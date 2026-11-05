## 1. 自動格式選擇

- [x] 1.1 依「共用 parser 偵測」及「只在未指定格式時推斷」實作 Reply format defaults to plain and resets every turn：先新增 MCP 缺省粗體格式測試並確認失敗，再加入 MessageFormat::detect 與 pulldown-cmark，測試語法、跳脫、普通文字、明確格式及逐次判斷；驗證 cargo test --lib send_message 及 cargo test --lib chat::format。
- [x] 1.2 [after: 1.1] 保留 send_message is the only path for an agent reply to reach Telegram 的 relay 優先與附件契約，對 Brain::take_reply 串流 fallback 套用共用偵測，先紅後綠驗證粗體、plain、空字串與明確 plain relay；驗證 cargo test --lib brain::tests。

## 2. 文件與驗證

- [x] 2.1 [after: 1.2] README 與工具欄位說明記錄未指定格式偵測及明確 plain 優先；確認不記錄訊息內文的格式選擇紀錄；驗證 cargo test --lib、cargo fmt --check、cargo clippy --lib -- -D warnings 與 spectra validate/analyze，保留測試證據。
