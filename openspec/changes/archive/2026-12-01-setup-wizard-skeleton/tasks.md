## 0. 畫面配置（擁有者確認後才做第 1 節以後）

- [x] 0.1 依現有控制台設計系統（`docs/design/frontend.md`、`.impeccable/` 與現有 CSS），畫出精靈各步驟、完成畫面、總覽頁「下一步」清單、設定頁大腦區塊入口的畫面配置（HTML 原型或截圖皆可，放暫存位置、不進版控）。回報 pm1，由 pm1 轉擁有者確認；擁有者確認或修改後再繼續。第一版已交（`%TEMP%\telebrain-wizard-prototype\`）；第二版依擁有者決定修改：第一步改名「選擇 AI Provider」、加畫設定頁「AI Provider」區（取代「模型」區，每個 Provider 一個分頁：安裝狀態、重新檢查、教學、限制、模型清單）、步驟列先 4 步、開機自動啟動改成系統匣右鍵的文字教學。第三版：拿掉「從大腦頁換 Provider」三張，改畫「AI Provider 分頁 → 用這個 Provider 建立 Agent → Agent 區出現未存的新 Agent」，以及大腦區改為選 Agent 加上連到 AI Provider 的提示。

## 1. 後端

- [x] 1.0 補實作 Requirement「Setup chat detection endpoint」（`settings-web-ui` 既有主規格，Go 版缺）：`POST /settings/api/setup/detect`，同 settings API 的同源檢查；執行模式回 409 且不呼叫 Telegram；token 為遮罩值時用已存的 token；驗證 token 格式後呼叫 `getMe`，再呼叫 `getUpdates`（`limit` 100、`timeout` 0、`allowed_updates` `["message"]`、不帶 `offset`）；回傳 bot username 與看過的聊天（依 chat id 去重保留最新、排除頻道、新到舊），每筆含 `chat_id`、`kind`、`title`、`from_id`、`from_name`、`last_at`；token 不得出現在回應與 log；Telegram 請求 10 秒逾時。這項不依賴 0.1，可先做。驗證：單元測試涵蓋執行模式 409、遮罩 token、去重與排序、排除頻道、逾時、token 不出現在 log；契約測試以假 Bot API 驗證設定模式偵測成功。
- [x] 1.0b 落實 Requirement「Runtime polling names its update types」：正式 polling 的 `getUpdates` 固定帶 `allowed_updates` `["message","callback_query"]`（隨 1.0 一併實作，已有單元與契約測試；確認後打勾）。
- [x] 1.1 [after: 0.1] 落實 Requirement「Free MCP port on first start」：精靈的儲存並啟動（`source` 為 template 的那次存檔）在 MCP port 綁不到時，依序試 8765–8865 綁定，取第一個可用的寫入設定；全滿則拒絕並回明確訊息。設定模式因 port 衝突啟動時，狀態 API 帶出被占用的 port；新增一個設定 API 動作：寫入範圍內第一個可用 port 並 apply。綁定測試的方式可注入。驗證：單元測試涵蓋「預設可用」「8765 被占 → 8766」「全滿 → 拒絕」「設定模式一鍵換 port」，只用 loopback 與暫存資料庫。
- [x] 1.2 [after: 0.1] 為 Requirement「Completion view and next steps checklist」提供伺服器狀態：大腦是否已送出過至少一次回覆、最近一次大腦回合是否失敗與原因（可擴充 `GET /api/brain` 或狀態 API）、收件匣是否已連線且白名單非空、已註冊專案數、開機自動啟動值是否存在。現況變化要發對應的即時事件，讓清單不用重新整理。驗證：單元測試涵蓋每個欄位的真假兩種情況。

## 2. 前端

- [x] 2.1 [after: 0.1, 1.1] 落實 Requirement「Setup wizard steps and resume」：依確認過的畫面配置重整精靈；沿用 `setup-wizard-brain-step` 的大腦步驟；收件匣步驟先保留位置，由 `setup-wizard-inbox-step` 填入，在那之前直接進完成畫面。中斷續填只存非機密欄位，bot token 不存。所選大腦未安裝時，按下一步要跳確認框（說明啟動後無法對話，確認才繼續）。驗證：`scripts/test-views.cjs` 涵蓋步驟順序、未安裝大腦的確認框（取消留在原步驟、確認才前進）、續填（token 為空、其餘保留）、私聊當 home 的 allowed 內容、port 被換時完成畫面顯示實際網址。
- [x] 2.2 [after: 1.2, 2.1] 落實 Requirement「Completion view and next steps checklist」：完成畫面與總覽頁共用同一份清單，伺服器狀態即時打勾，「不再顯示」記在瀏覽器；必做項目失敗時顯示原因與所選大腦的登入教學；開機自動啟動項目顯示系統匣右鍵的文字教學。落實 Requirement「Brain section chooses an agent」：大腦區的「預設 Agent」由文字框（`views/index.html` 的 `f-brain.agent`）改成已設定 Agent 的下拉選單，不放 Provider 選擇器，加一行連到 AI Provider 區的提示；已存的 brain.agent 不在清單時仍顯示為選取值並標示「未設定」。驗證：test-views 涵蓋即時打勾、失敗顯示登入教學、不再顯示後重新整理仍隱藏、大腦區下拉與提示連結、brain.agent 不在清單的情況；調整既有用到 `f-brain.agent` 的情境。
- [x] 2.3 設定模式 port 衝突時的頁面訊息與「改用空的 port」按鈕。驗證：test-views 情境。
- [x] 2.4 [after: 0.1] 落實 Requirement「AI Provider settings section」：設定頁導覽的「模型」區改為「AI Provider」區，每個 Provider 一個分頁，含安裝狀態（`GET /settings/api/setup/agents`）、重新檢查（握手 API）、安裝與登入教學、限制說明、原有模型清單（行為不變）。已安裝的 Provider 不顯示安裝步驟，登入說明預設收合；未安裝才顯示安裝步驟。教學資料（`BRAIN_GUIDES`）拆出「登入步驟」欄位，供 2.2 失敗時只顯示登入教學。落實 Requirement「Create an agent from an AI Provider」：每個分頁加「用這個 Provider 建立 Agent」，跳到 Agent 區並新增一筆未存的 Agent，profile 已帶好，名稱預填 profile id（重名時加 `-2`、`-3`），照現有儲存並套用；未安裝的 Provider 也能建立，但顯示「裝好前無法執行」提示；Agent 編輯器的「Profile」欄位標籤改為「AI Provider」（值仍是 id）。資料與 API 不改。驗證：test-views 涵蓋分頁內容、重新檢查、模型清單行為維持（沿用既有情境）、建立 Agent 後 Agent 區出現帶好 profile 的未存列且大腦不變、精靈與 AI Provider 區共用同一份教學資料。
- [x] 2.5 （擁有者 2026-11-30 實測後決定）移除精靈裡的「進階設定」按鈕：進入進階設定後就回不到精靈。完成第一次設定後，設定頁照常可用。驗證：test-views 確認精靈各步驟都沒有進階設定的入口，並調整既有用到這個按鈕的情境；`scripts/test-views.cjs` 通過。
- [x] 2.6 （擁有者 2026-11-30 實測後決定）精靈進行中（設定還沒存過，`source` 是 template），最上方的導覽分頁（總覽、行事曆等）一律停用，以灰色顯示並提示「完成設定後可用」。點了不會離開精靈，網址直接帶 `view` 也一樣會回到精靈。第一次設定完成後恢復正常。驗證：test-views 涵蓋精靈中點分頁不會離開、網址帶 view 會回到精靈、完成後分頁可以使用。
- [x] 2.7 （擁有者 2026-11-30 實測後決定；做法經五號讀碼後由 pm1 定案）按下「儲存並啟動」後停在第 4 步，顯示「啟動中…」，等服務真的啟動完成才進下一步：

- [x] 2.8 [after: 2.7] 驗證通過才存檔：現在是先 PUT 存設定、再 apply 時驗證，所以驗證被拒時設定已經存進資料庫。重新整理或重開視窗後，`source` 會變成 store，頁面就變成一般設定頁，回不到精靈第 4 步。改成精靈先用待存的設定驗證 getMe 與 preflight（可以新增設定模式專用的驗證 API，或讓 apply 接受未存的設定並在驗證通過後才寫入），通過了才寫進資料庫並 apply；失敗時什麼都不存，停在第 4 步顯示原因。驗證：單元測試確認驗證失敗時資料庫的設定沒有變化；test-views 確認失敗後重新整理仍回到精靈第 4 步，而且非機密欄位都還在。

- [x] 2.9 [after: 2.8] （擁有者 2026-12-01 決定修）落實 Requirement「Reopening the window keeps the current page」（`specs/go-desktop-shell`）：精靈進行中，從系統匣按「開啟視窗」或再點兩下 exe，目前會把視窗從 `?view=settings` 導到 `?view=status` 並重新載入，還沒存的 bot token 會不見。改成：視窗裡已經有頁面時，只顯示視窗並拉到最前面，不換頁、不重新載入；視窗還沒載入過頁面時，才依模式載入（設定模式開設定頁，執行模式開狀態頁）。仍然要維持 desktop-window-on-start 的最大化行為。驗證：單元測試涵蓋「已有頁面時重開不導頁」「沒有頁面時依模式載入」「重開後仍是最大化」；pm2 驗收時實際開窗確認（在 token 欄位輸入文字、關到系統匣、從系統匣重開，文字還在）。

## 3. 契約測試與文件

- [x] 3.1 契約測試新增：預設 port 被占用時，從精靈存檔後以範圍內下一個 port 啟動。README、AGENTS.md 更新第一次使用說明。

## 4. 整體驗證

- [x] 4.1 [after: 2.2, 2.3, 2.4, 3.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試第一到十一批加新測試，以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者用空資料夾放新建的 `telebrain-desktop.exe` 點兩下，從選大腦走到完成畫面，中途關掉再開能續填；到 Telegram 跟 bot 說話後清單自動打勾。
