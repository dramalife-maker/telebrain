# 給 AI 的工具輸出要用檢查端同一個值，並用結構化格式

- 日期：2026-12-08
- 類型：design

## 發生什麼

AI 用 `send_file` 傳專案檔時，要先知道專案的絕對路徑。可是 `project_list` 只回名稱和描述，路徑也是設定裡存的原值（可能是相對路徑或含 `~`）；`send_file` 檢查用的則是 `project.ResolvePath` 解析後的路徑。AI 只能猜，常常傳不出去。

project-list-path 的第一版改成純文字「名稱 [唯讀|可寫] 絕對路徑 — 描述」。驗收進行到一半，擁有者決定改成 JSON：`{"projects":[{name,path,writable,description}]}`，空清單時附 hint，和 `mytodo_type_list` 一致。驗收中斷時，暫存區和暫存資料夾要先清乾淨，等重新回報再從頭驗。

驗收時的變異：把 path 改回 `entry.Path`，`Test_ProjectList_ShowsTheResolvedPath` 會失敗。

## 規則

- 工具輸出裡給 AI 拿去呼叫另一個工具的值（路徑、id），必須和那個工具檢查時用的是同一個函式算出來的值，並用測試鎖住。
- 給 AI 讀的清單類工具一律回 JSON，欄位固定，不用自然語言排版。
- 規格在驗收途中改掉時：先 `git reset` 暫存區、刪掉暫存建置資料夾，確認工作樹的檔案沒有被變異改到，再等新的回報。
