## 1. 簡易 first-run UI

- [x] 1.1 寫失敗測試：`PAGE_HTML` 含簡易模式相關標記（例如 `simple-setup`／「進階設定」）與三個必填欄位語意（對應設計「觸發：僅 source === template」與需求 First-run simple setup form）。驗證：測試失敗
- [x] 1.2 `source === "template"` 預設簡易表單；`source === "file"` 完整四分類（需求 Existing config keeps full settings form）。驗證：1.1 通過；手動缺檔進設定只見三欄

## 2. 儲存合成 allowed

- [x] 2.1 簡易模式儲存時合成 `allowed[group_id] = { user_ids: [admin_id], require_mention: false }`，其餘沿用範本欄位（對應設計「儲存時合成 allowed」）。驗證：手動三欄儲存後檔案含該 allowed；或測試斷言 `PAGE_HTML` 含合成邏輯且 PUT 最小合法 body 既有測試仍綠
- [x] 2.2 「進階設定」切完整表單，並把三欄值帶入；空 allowlist 時預填 group／admin 一列。驗證：手動切換後可見四分類且列已帶值

