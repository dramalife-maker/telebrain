<tl;dr>

- **何時要想起這則：** 新增或修改簽章、驗證、權限這類安全檢查，而且檢查靠某個預設值或設定值才會啟用時（例如金鑰為空就略過檢查）。
- **不要做：**
  - 只測「檢查會拒絕壞的」，不測「正式版真的有開啟檢查」。
  - 測試自己建立帶設定值的物件，卻不測正式版實際使用的預設值。
  - 驗收安全功能時，只改檢查函式本身做變異。
- **要做：**
  - 直接斷言正式預設值不為空，且等於預期的值。
  - 變異要包含：清空設定值、預設來源不帶設定、忽略錯誤。
  - 測試專用的後門用建置標籤隔開，在正式建置的執行檔裡搜尋變數名稱確認不存在，並用測試建置搜一次確認搜尋方法有效。
- **意圖：** 就算 GitHub 帳號被盜，也換不掉更新檔；這個保護不能因為日後有人改到預設值而無聲消失。

</tl;dr>

## 使用者為何希望這樣改（意圖）

- 類型：可靠性／正確性。
- 就算 GitHub 帳號被盜，也換不掉更新檔。
- 這個保護不能因為日後有人改到預設值而無聲消失。

## 問題描述

- PR #9（合併 56e19905）讓自動更新只接受帶正確簽章的版本。
- pm2 驗收時，pm1 指定的三個變異都轉紅，但另外加的兩個變異全綠：
  - DefaultSource 不帶 PublicKey
  - releasePublicKey 改成空字串
- 任一個發生，正式版就會不驗簽章直接接受更新，而測試不會失敗。
- 當時的程式是對的，缺的是測試，沒有造成事故。

## 原因

- Source.PublicKey 為 nil 代表只驗 SHA256，也就是沒給金鑰時會放行。
- 原有測試自己建立帶金鑰的 Source 來測檢查邏輯，沒有測正式版實際使用的預設來源。

## 解法

- e788447b：
  - 加 `Test_DefaultSource_CarriesThePinnedReleaseKey`（預設來源帶釘住的公鑰，且常數不空白）。
  - 加 `Test_DefaultSource_IgnoresTheTestVariables`（一般建置不讀測試用環境變數）。
  - 測試金鑰只有 updatetest 建置能用，而且只在假 API 是 loopback 時；格式錯誤就回錯誤。
- 169a3781：加 `Test_Enable_RefusesASourceThatCannotBeRead`。e788447b 之後，拿掉 newReleases 的 source.Err 檢查時測試仍是綠的，這個案例補上。

## 避免方法

- 除了測「檢查會拒絕壞的」，還要測「正式版真的有開啟檢查」：直接斷言正式預設值不為空，且等於預期的值。
- 驗收安全功能時，變異要包含：清空設定值、預設來源不帶設定、忽略錯誤。只改檢查函式本身不夠。
- 測試專用的後門用建置標籤隔開，並在正式建置的執行檔裡搜尋變數名稱，確認不存在；同時用測試建置搜一次，確認搜尋方法有效。

## 相關檔案

- `services/desktop/selfupdate/endpoint.go`
- `services/desktop/selfupdate/release_key.go`
- `services/desktop/selfupdate/source.go`
- `services/desktop/selfupdate/default_source_test.go`
- `services/desktop/selfupdate/signature_test.go`
- 規格：release-signature

## 相關筆記

- [2026-11-23 knowledge-gap：暫時關掉防護確認測試會失敗](../2026-11-23/knowledge-gap.md)
- [2026-12-13 defense-layer-needs-own-test：每層防線都要有只靠它擋住的測試](../2026-12-13/defense-layer-needs-own-test.md)
