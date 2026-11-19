## 1. 建議端點

- [x] 1.1 符合「AI-suggested connector settings」：新增 `POST /api/todo-connectors/suggest`，沿用 `POST /api/todo-connectors/tools` 的 url 驗證與 token 規則讀取工具清單（不呼叫任何工具），以設定的大腦 agent 開不掛 MCP、拒絕權限的獨立 ACP session 分析（工具清單放在不可信區塊、單筆 2000 字與總長 16000 字截斷），驗證輸出（工具名稱在清單內、範本通過既有驗證、JSON 形狀正確），成功 200 且不寫入資料、分析失敗 502、逾時 120 秒 504。分析器以 trait 注入以便測試。驗證：src/settings/tests.rs 以本機假 MCP server 與假分析器涵蓋四個 scenario 與逾時（修改前失敗），另測 prompt 含不可信區塊與截斷；`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新 warning。

## 2. 設定頁

- [x] 2.1 [after: 1.1] 符合「AI fill in the connector editor」：連接器編輯器新增 `讓 AI 幫我填`（網址空白提示、已有內容先確認覆蓋、分析中停用並顯示 `AI 分析中…`、填入不儲存、標示 `需要你填寫`、顯示 notes 與試推提示、錯誤時保留原值）。驗證：scripts/test-control-panel.cjs 新增測試涵蓋三個 scenario（mock API，修改前失敗）；既有測試與 hover 對比測試全過；`node scripts/test-control-panel.cjs` 連跑兩次 exit 0。