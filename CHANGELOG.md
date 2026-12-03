# Changelog

本專案所有值得注意的變更都記錄在這裡。格式依循
[Keep a Changelog](https://keepachangelog.com/en/1.0.0/)；版本號取自 git tag。

## [Unreleased]

### Changed

- 更新紀錄的版面加寬、字放大，比較好讀。

- 每則建議的討論改用自己的大腦 session（主控台送出或 Telegram 回覆都一樣）：session 編號存在新資料表 `inbox_advice_sessions`，下一則訊息與重啟後都接續同一段討論；不同建議、建議與主對話可以同時回答，同一則建議的訊息依序回答；`GET /api/inbox/advice/{id}/thread` 的 `busy` 只在那則建議自己的 session 回答時為 true。討論的權限改為與未綁專案的主對話相同，不再限制只能讀專案；原本「討論回合唯讀」與「大腦 agent 要能每個工具都徵詢才可討論」的限制一併取消，cursor 等 agent 也能討論。開新的討論 session 不帶主對話的簡報與記憶。
- 主動建議改為最後活動滿 30 天才清理（終結狀態的建議連同來源與討論一起刪除）：以前看建立時間，正在討論的建議也會被刪；現在記錄一則新的討論訊息（控制台或 Telegram、使用者或大腦）會更新建議的最後更新時間，重複訊息不算。

### Fixed

- 連接器「試推一筆」確認框的參數欄位（下拉與文字框）改用與連接器對話框其他輸入框相同的樣式，不再是瀏覽器原生外觀。

## [0.13.0] - 2026-12-03

### Added

- 連接器參數可設「選項來源」：指定連接器上的一個工具（例如 list_projects）與清單、值、顯示文字的路徑，telebrain 會在連接器存檔後、每個同步週期與手動刷新時抓取並快取選項（最多 200 筆；失敗或超過上限保留舊選項並顯示錯誤）。大腦的 mytodo_type_list 會帶每個參數的選項（value 與 label），只能填其中的 value；GET /api/todo-connectors 每個參數多了 options、options_fetched_at、options_error，新增 POST /api/todo-connectors/{id}/params/{name}/refresh-options。待辦已存的值即使不在選項裡，推送時仍照原值。
- 設定頁「外部同步」新增／編輯連接器改成置中的三步對話框（連線 → 對應欄位 → 試推與儲存）：輸入名稱、網址與金鑰後按「連線並自動設定」，由 AI 選好工具、把欄位對應到待辦的標題／內文／期限等、建議額外參數與選項來源；工具、欄位與狀態值都用下拉選，更新工具與原始參數範本收在「進階」。最後一步可勾選要套用的待辦類型，並帶出 AI 擬好的「給大腦的說明」一併儲存；試推一筆在連接器還沒存時會先存成未啟用。建議失敗時對應欄位留空，仍可手動選。POST /api/todo-connectors/suggest 的回應多了 instruction（依建議參數擬的說明草稿），建議的選項來源工具必須在工具清單內、且不能是建立或更新工具。
- 主控台待辦編輯視窗：參數有快取選項時改成下拉（顯示名稱、儲存值）；待辦已存的值不在選項裡時仍保留並顯示。
- 主控台「排程」分頁改名「自動化」，左側子選單分排程、追蹤事項、外部同步三項，每項顯示一行摘要（排程數、進行中追蹤數、同步是否有錯誤）。追蹤事項可依進行中／已完成／已放棄查看（唯讀，顯示 agent、專案、下次確認時間與完成摘要）；外部同步從設定頁搬到這裡，連接器改成卡片，顯示上次同步結果、套用的待辦類型、參數選項狀態，以及因缺參數或等待重試而卡住的待辦數。網址 `?view=schedule&section=followups|sync` 可直接開啟；舊的 `?view=settings&section=todo-sync` 不再有效。
- 連接器對話框不用先存檔就能試推：AI 建議套用後會自動抓有選項來源的參數的選項（參數預設值變下拉），尚未存檔的來源可按「抓取選項」；新增 POST /api/todo-connectors/options-preview（帶網址、可選的 token 與 id、options_source，回 options 與 options_error，不建立或修改連接器、不寫快取）。「試推一筆」「預覽參數」前會先存目前的內容（新連接器以未啟用建立、既有連接器不改啟用狀態）並重畫參數列；試推確認框列出每個參數（預填預設值、有選項時用下拉）並送出 `params`。POST /api/todo-connectors/{id}/test-push 接受選填的 `params`（非空白值優先，其次連接器預設值）；必填參數仍空白時回 400 並列出缺的顯示名稱，不呼叫外部服務。
- 設定「收件匣 → 監聽的對話」：已監聽的對話排在最上面；搜尋框在畫面上沒有符合時，停止輸入後自動向帳號的完整對話搜尋（新增 GET /settings/api/inbox/search-dialogs?q=，分頁讀最多 1000 個對話，連線內快取 5 分鐘，最多回 50 筆；Telegram 要求等待時會寫出秒數）。仍找不到時可用「用 Chat ID 加入」，輸入 Chat ID、選私訊或群組、可填顯示名稱，加入後立即儲存，失敗會還原。
- 連接器「連線並自動設定」會實際試抓選項來源：建議出選項來源後，若該工具是唯讀（MCP 標示 readOnlyHint，或沒標 destructiveHint、名稱是 list／get／search／find／query／fetch 或以它們加上 _、-、.、大寫字母開頭（listings 不算），且名稱拆成詞後不含 delete／remove／archive／update／create／sync 等寫入動詞），就呼叫一次，只把回傳的結構（路徑、型別、鍵名，不含任何值）交給 AI 挑 list_path／value_path／label_path，實際解析成功才採用並帶回選項；沒標示唯讀、呼叫失敗或解析失敗時保留原路徑。POST /api/todo-connectors/suggest 的每個參數多了 `options`（試抓到的選項）與 `options_note`（沒採用的原因，例如「工具未標示唯讀，未試抓」）；對話框直接用 `options` 填下拉，不再另外抓。
- 抓選項失敗的訊息改成列出回傳裡實際有清單的路徑（最多 5 個、3 層、不含任何值），例如「選項來源的回傳在 projects 找不到清單；回傳裡的清單在：data.items」，對話框把每個路徑做成按鈕，點下就改用該路徑並重新抓取；結構化內容找不到清單時改讀文字內容的 JSON。每次抓選項失敗都寫一筆 WARN 日誌（連接器、參數、工具、錯誤，不含金鑰與回傳內容）。
- GET /api/followups 新增 `status` 查詢參數（active 預設、done、abandoned，其他值回 400），每筆多了 status、agent_type、project、result_summary；GET /api/todo-sync/status 每個連接器多了 `missing_todos` 與 `missing_params`（缺哪些參數、各幾筆待辦）。

### Changed

- 總覽把已完成的待辦取消打勾（含「已完成」群組）時，有開始時間而且不晚於現在（只有日期時以當天 00:00 比較）就回到進行中並保留開始時間，其他情況回到未開始；行事曆的狀態循環與勾選後的復原提示不變。
- 設定頁重排：選單分成 AI（AI 總覽、AI Provider、Agent、大腦）、Telegram（聊天、收件匣）、待辦、系統（連線與連接埠、排程器、日誌），每頁標示「立即生效」或「重啟後生效」；有未套用的變更時選單項目顯示提示點，底部出現「放棄／儲存並套用」提示條（不再有只儲存不套用的按鈕）。新增「AI 總覽」說明 Provider、Agent 與大腦的關係；大腦頁分成「誰當大腦」「對話方式」兩張卡，工作指示改在對話框編輯；所有勾選框靠右對齊。
- 心跳設定從設定頁搬到「自動化」的新子項「心跳」。
- 收件匣設定合併成一頁三個分頁：「監聽的對話」就地勾選、立即儲存（失敗會還原並提示），「摘要與保留」，「帳號連線」。連接與重新登入改在置中對話框；已存 API 金鑰、只是登入失效時，重新登入只問手機號碼與驗證碼，監聽的對話不變，要換金鑰按「更換 API 金鑰」。首次設定精靈第 5 步改為把同一個連接元件內嵌在步驟卡片裡。原本的「收件匣白名單」分頁移除（section=whitelist 會開收件匣）。
- GET /settings/api/user-client/status 多了唯讀欄位 credentials_stored（已存 API 金鑰），不含機密。
- 連接器對話框與更新紀錄視窗右上角的關閉鈕改成同一種 X 圖示（無文字，aria-label 仍為「關閉」）。
- 設定頁「日誌」拿掉和區塊標題重複的「日誌」大標題。
- 外部同步的「類型 → 連接器」下拉選單從主控台移除（類型與連接器的對應改在連接器編輯器勾選）。

### Fixed

- 啟動時傳到 Telegram 的問候改成寫主對話實際使用的大腦：判斷跟 /api/brain 一樣（主對話 session 記錄的 agent 優先，沒有才用設定），並帶 Provider 名稱、agent、模型與稱呼，例如「👋 Power，我回來了。大腦：Codex（agent：claude-code，模型：gpt-5）」；沒有稱呼省略稱呼、沒有模型省略模型、找不到 Provider 只寫 agent。
- 行事曆看不到今天完成的待辦（總覽看得到）：已完成的待辦現在放在完成當天，沒有期限的也會出現，提早完成的不再留在期限那天；未完成的照舊放在期限日期。月格與側欄與總覽列出同樣的已完成待辦。

## [0.12.0] - 2026-12-02

### Fixed

- 設定頁 AI Provider 的模型清單按「刷新目錄」（或 Codex、Cursor、Antigravity 的清單是空的）不再顯示「尚未支援從 CLI 取得模型清單」：現在會執行該 Provider 的指令列出模型（Codex `codex debug models`，不含 Codex 自己隱藏的模型；Cursor `agent --list-models`；Antigravity `agy models`），用該 Provider 的指令與環境變數，30 秒逾時；成功就更新清單（已有模型保留啟用狀態、新模型預設啟用、消失的刪除），失敗或 CLI 沒列出任何模型時保留原清單並說明原因。同一個 Provider 同時刷新只會執行一次。

### Changed

- 設定頁 AI Provider 模型清單的分頁（Claude Code、Cursor、Antigravity、Codex）不再顯示已啟用的模型數；數量只看清單下方的「已啟用 N / M」。
- 控制台空白的日期、時間欄位固定顯示中文提示（日期「年/月/日」、日期時間「年/月/日 --:--」、時間「--:--」），不再因瀏覽器語系出現「yyyy/月/dd」這類英中混雜；聚焦或有值時照常顯示。
- 待辦編輯視窗重新排版：標題下方新增狀態分段按鈕（未開始／進行中／完成／取消）與狀態行（進行中顯示開始時間與已進行時長，完成顯示完成時間與從開始到完成的時長）；開始合併為單一日期時間欄位，期限只留日期；儲存時只送有改的欄位，只改標題不會動到期限的時間。

## [0.11.0] - 2026-12-02

### Fixed

- 主控台與大腦（MCP）同時改同一筆待辦時，後寫的一方不再用舊資料蓋掉對方剛改的欄位：更新現在在同一個交易內讀取現況、只寫有變的欄位（改狀態只寫狀態、開始時間與完成時間）。API 的請求格式、回應與錯誤訊息不變。
- 待辦在主控台改成「進行中」後，後端自動補上的開始時間會立刻顯示（以前要重新整理）；總覽「已完成」區的待辦改回未完成時，會在同一次畫面更新就出現在未完成清單（以前那一列會先消失）。前端現在每個待辦只存一份資料，總覽、月曆、右鍵選單與編輯器都從同一份取欄位，寫入成功後向伺服器讀回最新資料。
- 待辦編輯器漏填開始日期與時間：對已完成或只出現在月曆上的待辦按右鍵「編輯」時，開始日期與時間是空的（資料沒有遺失）。編輯器現在一律先向伺服器讀那一筆再填欄位，讀不到時不打開並顯示原因；總覽「已完成」區的待辦也能叫出右鍵選單。

### Changed

- **資料庫結構**：`app_settings` 由一列的寬表改成 key-value（一個設定一列，key 沿用設定 API 的路徑名，例如 `chat.token`；「已設定使用者帳號」與「下一步清單已收起」這類狀態旗標用 `state.` 開頭的 key）。升級時自動遷移（遷移前照舊備份資料庫），每個值原樣搬到自己的 key，沒有的值讀成預設。設定頁存檔現在只寫有變的設定，不會寫狀態旗標：`PUT /settings/api/config` 帶 `inbox.user_client_configured` 會被忽略（欄位保留，值由帳號登入與停用寫入）。降版時舊版讀不到新結構，請改用遷移前的備份。
- 應用程式圖示換成「泡泡寶寶」（淺藍對話泡泡角色，只用控制台既有的藍色）：系統匣、`telebrain.exe`／`telebrain-desktop.exe`、視窗標題列與工作列都是新圖示。原稿是 `assets/icon.svg` 與 `assets/icon-small.svg`，`make icon` 重新產生含 9 個尺寸的 `assets/icon.ico`。

### Added

- `GET /api/todos/{id}`：讀單筆待辦（任何狀態），欄位與 `GET /api/todos` 的每一筆相同。

## [0.10.1] - 2026-12-01

### Fixed

- Windows 執行檔沒有圖示：`telebrain-desktop.exe` 與 `telebrain.exe` 現在帶 telebrain 圖示（檔案總管、視窗標題列、工作列、Alt+Tab）與版本資訊。

### Changed

- 總覽「下一步」清單的「不再顯示」改由伺服器記住：系統匣視窗、外部瀏覽器、換 port 都一致，存設定與重啟不會讓清單重新出現。以前記在瀏覽器裡的標記不搬過來，升級後需要再按一次。
- 版本字串拿掉 `-go`：控制台右下角與 `GET /api/status` 的 `version` 改為 `<版號>+<commit>`（例如 `0.10.1+abc1234`）。

## [0.10.0] - 2026-12-01

### Removed

- **BREAKING**：不再支援 Kiro。升級時自動遷移（遷移前照舊備份資料庫）：大腦、排程、追蹤事項原本指到 Kiro Agent 的，改指 `claude-code` Agent（沒有可用的就建一個），原本設的模型與 effort 清掉，每一筆改動寫進稽核紀錄；Kiro 的 Provider、Agent、對話 session 與模型清單會刪除。設定 API 不再接受 `kiro`。

### Changed

- **BREAKING**：大腦用 Cursor 或 Antigravity 時，收件匣的分類、主動建議（含重新評估）、建議討論，以及 AI 建議外部同步設定都會被拒絕；這些回合會讀到別人寫的內容，要能讓每個工具都先經過權限閘門（目前只有 Claude Code；Codex 的分類與分析見下方 Added）。設定精靈與 AI Provider 分頁會標示這項限制。一般聊天與用一句話建立排程不受影響。
- **BREAKING**：AI Provider 獨立成一層資料（`providers` 表）。指令、啟動參數搬到 Provider，Agent 只留名稱、所用的 Provider（`provider_id`）、模型、effort、擅長與啟用。升級時自動遷移（遷移前照舊備份資料庫）：沿用預設值的 Agent 接到該種類的預設 Provider，其他每組自訂指令／參數各建一筆（例如「Claude Code (2)」），啟動方式不變。設定 API 新增 `providers`；Agent 帶舊的 `command`、`args`、`profile` 會被當成未知欄位拒絕。

### Added

- 大腦用 Codex 時可以做收件匣分類與主動建議分析（含重新評估）；建議討論與 AI 建議外部同步設定仍不支援。分析回合用唯讀沙盒、停用內建工具、不掛 MCP、不用你的 Codex `config.toml` 與 Provider 自訂參數。**風險**：這些回合不能執行指令、不能改檔，但模型仍可能探測電腦上的檔案是否存在與某行內容，`CODEX_HOME/AGENTS.md` 和技能清單也會送給模型。
- 系統匣版啟動完成後自動打開控制台視窗（點兩下和登入時自動啟動都一樣）；啟動、系統匣選單、再次點兩下叫回、首次設定，開出的視窗一律最大化。
- AI Provider 分頁可編輯指令、參數與環境變數（例如用 `CLAUDE_CONFIG_DIR`、`CODEX_HOME` 分帳號）。環境變數的值是機密：讀回只顯示遮罩、不寫進 log。Agent 編輯器改成依名稱選 Provider。
- 首次設定啟動後多一步「收件匣」（可跳過）：附 API ID 與 Hash 申請教學、登入個人 Telegram 帳號（含兩步驟驗證）、勾選要監聽的聊天與主動建議開關；儲存立即生效。設定的「收件匣規則」按「用精靈設定」可再打開。
- 登入個人帳號後直接開始收訊，不用重新啟動 bot。
- 首次設定改成一次一個步驟的精靈（選擇 AI Provider → Bot token → 找聊天 → 啟動），中途關掉可以接著做（bot token 不保存）；選了未安裝的 Provider 按下一步會先確認。
- 首次啟動時 MCP port 被占用會自動改用 8765–8865 之間可用的 port，完成畫面顯示實際網址；之後啟動遇到 port 被占用，設定頁指出該 port 並可一鍵改用空的。
- 完成畫面與總覽多了「下一步」清單：跟 bot 說一句話（大腦回覆後自動打勾，失敗時顯示原因與登入步驟）、連接收件匣、註冊專案、開機自動啟動。
- 設定的「模型」區改為「AI Provider」區：每個 Provider 一個分頁，有安裝狀態、重新檢查、安裝與登入教學、限制、模型清單，並可用它建立 agent；大腦的「預設 Agent」改為下拉選單。
- 首次設定多一步「選大腦」：列出 Claude Code、Cursor、Antigravity、Codex 與是否已安裝；未安裝的附安裝與登入步驟（可複製指令與官方連結，telebrain 不代為安裝）；選到已安裝的會自動做一次連線握手（只確認能啟動，不送訊息），失敗不擋下一步；Codex 標示收件匣功能受限。
- 控制台可查看版本更新紀錄：點右下角版本標示開啟，目前版本預設展開；更新版本後版本標示出現提示紅點，開過一次即消失。
- 控制台改由後端即時推送變更（SSE），取代每 3 秒輪詢；斷線時頁首提示並改為 30 秒保底輪詢，編輯中的表單不會被覆蓋。

### Fixed

- **安全性**：agent 指令是 `.cmd`／`.bat`（經過 cmd.exe）時，模型名稱或 effort 裡藏的指令以前會在本機執行；大腦用排程或追蹤工具就能填模型名稱。現在這類啟動只要有任何參數含不安全字元就拒絕啟動；模型與 effort 在存設定、建立或修改排程、建立追蹤時也會檢查（英數字與 `. _ : / - [ ]`，最多 128 字元）。Codex 不再用 `-C` 傳專案路徑（改用行程的工作目錄）。**可能影響**：指令是 `.cmd` 的 Provider，自訂參數若含空白、引號等字元會被拒絕啟動；批次檔啟動的 Codex 不支援網路路徑（`\\主機\...`）的專案。
- **安全性**：用 npm 安裝的 Codex（`codex.cmd`）時，傳給它的訊息（含收件匣裡別人寫的內容）以前放在命令列參數，會經過 cmd.exe，訊息裡藏的指令可能在本機執行，多行訊息也會被截斷。現在一律由標準輸入傳給 Codex。
- 回覆主動建議而目前的 AI Provider 不支援建議討論時，聊天室收到白話訊息（帶 Provider 名稱，說明建議討論目前只支援 Claude Code），不再是內部錯誤文字；從控制台討論窗送出時，討論窗也顯示同一句話。
- 系統匣版：從系統匣開啟視窗或再點兩下程式時，視窗保留原本的頁面，不再跳到狀態頁並重新載入（首次設定做到一半時，已貼上的 bot token 不會不見）。
- 首次設定精靈：拿掉「進階設定」按鈕，精靈進行中上方分頁停用；按「儲存並啟動」後先向 Telegram 確認 bot token 和主場聊天，通過才儲存設定（有問題就什麼都不存、留在啟動步驟顯示原因，重新整理後也一樣；服務不再直接結束），啟動完成才進收件匣步驟。`GET /api/status` 多了 `startup_complete`。
- 建議討論回合在任何對話都改為唯讀：只能讀、搜尋已註冊專案內的一般檔案和使用大腦自己的工具；綁定專案的對話以前仍可執行指令、抓網址、改檔案。Claude Code 在含收件匣內容的回合改為每個操作都先徵詢（以前讀工作目錄、唯讀指令、使用者設定檔允許的操作都不經過 telebrain）。傳送檔案（send_file）以資料夾連結解析後的位置判斷是否在專案內，專案內指向專案內的連結現在可以傳送。
- 建議討論回合讀取或搜尋不到機密檔了：資料庫、登入 session、`.env`、`logs` 與 `webview` 底下的檔案，即使位於已註冊的專案資料夾；搜尋範圍含這些檔案時整個搜尋會被拒絕。同時修正：專案內指向專案外的資料夾連結（junction）不再被當成專案內。
- 系統匣版 `telebrain-desktop.exe` 點兩下可以啟動了（之前約 5 秒後就默默結束）；系統匣模式無法啟動時（含命令列寫錯）會跳錯誤視窗說明原因。
- 啟動還沒完成時按系統匣的「結束」或在前景模式按 Ctrl+C，現在算正常結束：不跳錯誤視窗、以 0 結束；真正的啟動失敗照舊回報。
- 待辦清單更新後，鍵盤焦點留在原本那筆待辦的同一個按鈕；該待辦不在清單上時移到清單，不再跳回頁面開頭。
- 首次設定的「偵測」按鈕可以用了（之前缺少偵測 API）。
- 同一話題 24 小時內最多 5 則未結案建議整組重新判斷，新訊息由模型指定歸屬，不再對同一件事另開一則建議；新事項立即另開。

### Removed

- 移除「收件匣待辦目的地」設定與 mcp_agent 目的地：收件匣確認加入的待辦一律寫入本地待辦；要同步到外部工具請用待辦同步連結器。升級時資料庫會刪除 `app_settings` 的五個 `inbox_todo_*` 欄位（`inbox.todo_destination`、`todo_mcp_name`、`todo_mcp_url`、`todo_mcp_token`、`todo_instruction`），設定 API 收到這些鍵會當成未知欄位拒絕；待辦清單 API 也不再回 `external_destination`。

## [0.9.0] - 2026-11-19

### Added

- 待辦：新增標題、類型、開始與完成時間、來源欄位；轉為進行中時自動填入開始時間；控制台以對話框檢視與編輯待辦，總覽與行事曆列顯示待辦編號，待辦列提供右鍵選單。
- 設定頁管理待辦類型；行事曆可依待辦類型篩選。
- 外部同步：設定連接器（含參數、每筆待辦的值與類型說明），依排程把待辦推送到外部服務；儲存前先讀取連接器的工具清單，可請大腦依工具清單建議連接器設定；連接器編輯改在右側抽屜分五步完成。
- 待辦工具的回覆改為固定確認卡片。
- 總覽可查看選定日完成的待辦。
- 收件匣：操作者回覆後重新評估已送出的建議；後續訊息併入未結的建議並略過重複事項；已產生建議的訊息不再出現在摘要候選；對方後續訊息更新建議時通知主聊天；Telegram 建議通知可直接加入待辦；可一次略過所有過期項目。

### Changed

- 移除連接器編輯器中的 notion-reporter 預設。
- 行事曆圖例移到月曆上方、月份按鈕貼齊月份標題；待辦編輯欄位與設定頁輸入框樣式一致；待辦列控制項與標題第一行對齊。

### Fixed

- 只有允許名單內的使用者可以按 bot 按鈕。
- 設定 API 只接受 loopback host 的請求。
- 對方的訊息不再能壓下建議；建議重新評估的水位改為儲存而非解析。
- 大腦在討論中略過建議時確實生效。
- 排程詳情重新載入同一筆時不再先清空內容。
- 按鈕 hover 時文字保持可讀。

## [0.8.1] - 2026-11-16

### Fixed

- 啟動在綁定 MCP port 之後失敗（Telegram、大腦或上線招呼訊息起不來）而退回設定模式時，先釋放 MCP port；修正設定後套用不再誤報「port 已被其他程式佔用」。

## [0.8.0] - 2026-11-16

### Changed

- **破壞性**：控制台改為每日主控台，以上方分頁切換總覽、行事曆、排程、收件匣、脈絡與設定；舊的單頁控制面板移除，前端拆成 `src/static/` 下的靜態檔案。桌面版與瀏覽器共用同一個入口。
- 設定頁改為先讀後改：聊天、收件匣白名單、大腦、Agent 與模型分組列出，密鑰欄位預設鎖定。
- 資料工具改為「脈絡」頁。
- 未指定回覆格式時自動偵測 Markdown。
- claude-code 預設只預先授權 MCP 工具。

### Added

- 總覽：一週總覽、狀態行事曆、進行中待辦，以及收件匣入口。
- 行事曆：每日行事曆與並排議程。
- 排程頁：清單加詳情雙欄，可依狀態篩選；一句話建立排程；可編輯重複規則與類型；暫停、恢復、刪除，並顯示上次執行與失敗原因。
- 收件匣頁與待處理數量徽章：摘要候選會保存下來，提供收件匣 API。
- 收件匣建議討論：可在控制台和大腦討論建議，大腦可提出草稿，討論紀錄會保存。
- 討論建議時，所有大腦都會被告知可唯讀讀取已啟用的專案；claude-code 大腦的讀檔請求會以權限閘限制在這些專案內。
- 主動討論建議。
- 首次設定時自動偵測管理員與主聊天。
- 載入中、可重試的失敗與連線狀態提示；手機寬度可點進清單項目。
- Antigravity（agy）agent profile，以 ACP worker 執行。
- 心跳：定時喚醒主對話的 agent，依 brain 工作目錄根目錄的 `HEARTBEAT.md` 清單行動；回覆 `HEARTBEAT_OK` 時不發訊息。設定頁「大腦」分頁可設定啟用、間隔（分鐘）與活動時段。
- 心跳清單 MCP 工具 `heartbeat_list`／`heartbeat_add`／`heartbeat_remove`：在聊天裡增刪 `HEARTBEAT.md` 項目（只動 `- ` 項目、寫暫存檔再 rename）；預設 briefing 補上使用時機說明。
- 傳送檔案失敗時通知使用者。

### Security

- 收件匣的請求分類器不再擁有工具權限。
- 討論建議的讀檔權限閘拒絕可能展開到專案外的 glob（絕對路徑、`..`、大括號）。
- 控制面板防範注入的標題與誤點。

### Fixed

- 分類器嚴格解析「是／否」回答，無法解析時換新 session 重試，仍失敗則回報錯誤。
- 大腦回覆後，控制台討論的「思考中」提示會消失。
- 設定打錯字時不再誤放行 General 話題。
- 啟動失敗後保留待套用的設定。
- Windows 上啟動 agent CLI 時清除 Git Bash 的 shell 環境變數。
- 收件匣顯示來源名稱，並指定建議使用的語言。
- 以新 process group 啟動時重新啟用 Ctrl+C。
- Telegram Bot API HTTP 逾時拉長為 300 秒，大檔上傳下載不再逾時。

## [0.7.0] - 2026-10-07

### Added

- Inbox 確認後的待辦可送往可設定的 todo destination（`mcp_agent` 目的地）。

### Security

- `mcp_agent` 目的地改以 Auto 模式搭配權限閘，只放行目的地 MCP 的工具（以工具前綴比對）；被拒的請求會記錄 log（title 截斷並跳脫控制字元）。
- Inbox 文字以不可信標記包住後再交給 agent。

### Fixed

- 正常模式套用設定時，等舊的 MCP listener 釋放後才重綁同一個 port，不再誤報「port 已被其他程式佔用」而退回設定模式。
- 設定頁「檢查連接埠」一律以 `127.0.0.1` 判斷，與實際綁定和儲存驗證一致。

## [0.6.0] - 2026-10-05

### Added

- Telegram 文件上傳：文件存入 agent session cwd，並記錄下載、清除過期暫存檔。
- MTProto 超大文件 fallback；update stream 閒置停滯時自動重連 receive loop。
- `/agent` 切換前先產生摘要。
- 同一 session 內，非指令訊息改為並行派送。
- 桌面排程範本目錄與套用流程。
- ACP prompt 閒置逾時，並可重開已失效的 brain session。
- Session 模式由 Ask/Plan 改為 Auto/Bypass。
- Inbox：確認動作後顯示 toast/alert 與狀態按鈕；排程 digest 走完整 secretary pipeline。
- Settings：排程 agent model 下拉選單、桌面列表顯示 schedule id、user-client 登入後提醒套用。
- Brain briefing 加入「回覆保持簡潔」。

### Changed

- `format=markdown` 改以 richMessage 送出，不再用 MarkdownV2。
- Inbox update pump 與持久化分離（backpressure）；JSONL 依訊息身分去重。

### Fixed

- MCP 工具接受數字型 `chat_id` / `thread_id`。
- MCP followup / schedule 在僅有一個 active session 時回退使用其 thread。
- Inbox digest classifier 改用絕對 ACP cwd。

## [0.5.0] - 2026-09-07

### Added

- 延後執行的 MCP followup（`followup_add`／`list`／`cancel`／`complete`）：非阻塞派工後大腦可以先結束這一輪，由短暫的 agent 稍後輪詢；進度送到 Telegram，完成時以靜音通知回報原本的大腦 session（包含任務 topic）。followup 與 `schedules` 分開儲存。
- 大腦 briefing 改存在 SQLite 並可編輯，設定頁提供重新載入內建預設模板的按鈕。
- 上線招呼與 briefing 可設定對操作者的稱呼（`{{operator}}`），上線招呼附帶問候表情符號。
- Telegram 個人帳號（MTProto）登入與長期收件匣接收；登入後保存 API 憑證，收件匣資料放在 `.brain` 底下（並遷移舊路徑）。
- 收件匣與聊天允許名單可加上選填的顯示名稱。
- `richMessage` 傳送支援 Rich Markdown 輸入；新增可摺疊、文字等更豐富的區塊；優先使用 Markdown，區塊無效時退回。
- ACP session 逾時，逾時時在 Windows 上清除整個行程樹。
- 啟動時清除超過 7 天的每日日誌檔。
- 派工失敗時提示 agent 登入過期，並記錄 ACP stderr。

### Changed

- 收件匣的私訊與群組允許名單合併成同一張表。
- 預設大腦 briefing 區分 `schedule_add`（定時提醒）與 `followup_add`（派工後的進度追蹤），並要求大腦結束這一輪，而不是在迴圈裡輪詢狀態。

### Fixed

- 套用並重啟前的預檢不再把自己佔用的 MCP port 當成衝突。
- `send_message` 的格式允許清單重新接受 `html`。
- 設定頁切換到模型分頁時，模型目錄會載入全部卡片。
- 設定頁的儲存與清單操作固定在置頂標頭。

## [0.4.0] - 2026-09-02

### Added

- 排程詳情抽屜，可編輯提示詞、標題、領域、聊天與 agent 欄位。
- 內建 MCP 日期時間工具：`datetime_now`、`datetime_convert`、`datetime_add`。
- 模型目錄獨立成設定分頁，可從供應商更新模型清單，並以 SQLite 快取各 profile 的模型。
- Session 分頁，可唯讀瀏覽 `sessions` 資料表。
- 桌面版專案目錄與記憶管理工具。
- `send_file` 轉送，以及以專案為範圍的文件傳送 MCP。
- 允許的聊天可加上選填的顯示名稱。
- 長時間回合中，Telegram 佔位訊息顯示大致的即時狀態。
- 狀態頁顯示版本與運行時間；首次執行改為三個欄位的表單。
- 透過 MCP 與 `/remember` 就地更新長期記憶（每則上限 1200 字）。
- 以 bypass 模式啟動時注入 CLI 的略過權限旗標。
- 轉寄的 Telegram 文字加上 FYR 來源標示。

### Changed

- **破壞性**：執行設定改存在 SQLite 資料庫（`app_settings`、`chat_allowed`、`agents` 資料表），不再使用 `config.yaml`。CLI／系統匣的位置參數改為資料庫路徑而非設定檔路徑（前景模式預設為目前目錄下的 `telebrain.db`；系統匣模式預設為 `%APPDATA%\telebrain\telebrain.db`）。第一次開啟資料庫且尚無設定資料時，會把資料庫路徑旁現有的 `config.yaml` 匯入一次；之後 telebrain 只讀 SQLite，YAML 檔可以刪除。
- `GET`／`PUT /settings/api/config` 改為讀寫資料庫而非設定檔：`source` 改為 `store` 或 `template`（原為 `file`／`template`），`config` 物件不再有 `database` 欄位，儲存時也不再寫入 `.bak` 備份檔。
- 開啟 ACP session 時套用 SQLite 中的 agent 設定；啟動指令與參數綁定到 CLI profile。
- 設定頁不再顯示 `mcp.token` 與略過權限的開關；專案清單改為可展開編輯的摘要清單。
- 日誌分頁改名為「日誌」；系統匣改用章魚 app 圖示。
- 閒置的 streamable HTTP MCP session 會在記憶體中恢復。

### Fixed

- 排程抽屜：內容捲動時標題保持固定；儲存與關閉按鈕固定在右上角。
- 在 Windows 上正確解析供應商模型清單的 CLI 輸出；更新時使用設定的指令；`list_models` 啟動時隱藏主控台視窗。
- 專案設定分頁的版面可隨寬度調整；系統匣在視窗隱藏後能重新顯示設定視窗。

## [0.3.0] - 2026-08-14

### Changed

- 桌面視窗改為包含狀態與日誌畫面的 app 外殼，不再只有設定表單。系統匣與設定模式的視窗改為開啟 `/?view=status` 或 `/?view=settings`，不再只開 `/settings`。
- 從標題列關閉桌面視窗時改為隱藏到系統匣，而不是關閉；系統匣的「結束」仍是唯一的正常關閉方式。
- 系統匣選單移除「用文字編輯器開啟 `config.yaml`」與「在檔案總管開啟日誌資料夾」兩項，兩者都改在 app 外殼內操作。左鍵點系統匣圖示開啟視窗；選單只在右鍵出現。
- 設定檔不存在或無法讀取時，`GET /settings/api/config` 改回傳 `ok: true` 與可填寫的範本，而不是 `ok: false`，讓全新安裝、沒有 YAML 時設定表單仍可使用。

## [0.2.0] - 2026-08-13

### Changed

- **破壞性（Windows）**：不帶參數啟動時改為系統匣模式。前景主控台模式需加上新的 `--console` 旗標。安裝的捷徑不帶參數，先前的預設會把使用者帶到一個要求他們打開設定頁的主控台視窗，而不是圖形介面。`--tray` 仍可使用。
- 系統匣模式的視窗、系統匣與事件迴圈改用 Tauri v2，取代 `tao`＋`tray-icon`＋`muda`。進入設定模式（設定缺漏或無效、port 衝突，或 Telegram token 無效等執行期啟動失敗）時，自動開啟並聚焦原生設定視窗，而不是顯示 `MessageBoxW` 對話框。系統匣選單新增「開啟設定頁」。
- Windows 打包由 Inno Setup 改為 Tauri／NSIS 打包（`scripts/package.ps1`）。覆蓋安裝在舊的 Inno 安裝版本上不會原地升級，必須先手動移除舊版。

### Fixed

- `App::build` 成功之後的執行期啟動失敗（例如 Telegram token 無效）現在會退回設定模式，而不是結束整個行程。
- NSIS 安裝程式改用 `assets/icon.ico`，不再使用 Tauri 預設圖示（`installerIcon` 與 app 圖示是不同欄位，先前從未設定）。解除安裝程式仍使用預設圖示：釘選的 tauri-cli 2.10.1 不認得 `uninstallerIcon`，需要先升級 CLI。

[Unreleased]: https://github.com/dramalife-maker/telebrain/compare/v0.9.0...main
[0.9.0]: https://github.com/dramalife-maker/telebrain/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/dramalife-maker/telebrain/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/dramalife-maker/telebrain/compare/v0.7.0...v0.8.0
