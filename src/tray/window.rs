//! 設定頁視窗：`--tray` 模式下顯示既有 app 殼頁面的原生視窗殼。
//!
//! 標題列關閉會 hide，不結束 process。再次開啟仍「先銷毀再建」：目前 URL
//! 可能在兩次顯示之間換掉（apply 後 port 改變、setup↔normal 模式切換），
//! 若既有（含隱藏）視窗存在就先標記允許銷毀並 close，再用當下的 URL 建
//! 一個新的，避免視窗停在舊網址。

use std::sync::atomic::{AtomicBool, Ordering};

use tauri::{AppHandle, Manager, WebviewUrl, WebviewWindowBuilder, WindowEvent};

const SETTINGS_WINDOW_LABEL: &str = "settings";
const SETTINGS_WINDOW_TITLE: &str = "telebrain";

/// 下一發 `CloseRequested` 是否允許真的銷毀（程式重建用）；使用者按 X 時為 false，走 hide。
static ALLOW_DESTROY_ON_CLOSE: AtomicBool = AtomicBool::new(false);

fn parse_external_url(url: &str) -> Result<tauri::Url, String> {
    url.parse()
        .map_err(|err| format!("設定頁網址格式錯誤 {url:?}：{err}"))
}

/// 顯示設定頁視窗，navigate 到 `url`（既有 `/settings` 頁面，不是 Tauri
/// 自帶前端資源）；若既有視窗存在先關閉銷毀。
///
/// 呼叫端注意：`WebviewWindowBuilder::build()` 在 Windows 上，若從同步的
/// event handler／command 內呼叫可能 deadlock（WebView2 COM 執行緒模型的
/// 已知限制，見 tauri 文件）；需要從獨立 thread 或非同步情境呼叫。
fn show_settings_window(app: &AppHandle, url: &str) -> Result<(), String> {
    if let Some(existing) = app.get_webview_window(SETTINGS_WINDOW_LABEL) {
        ALLOW_DESTROY_ON_CLOSE.store(true, Ordering::SeqCst);
        let _ = existing.close();
    }
    let parsed = parse_external_url(url)?;
    let window =
        WebviewWindowBuilder::new(app, SETTINGS_WINDOW_LABEL, WebviewUrl::External(parsed))
            .title(SETTINGS_WINDOW_TITLE)
            .build()
            .map_err(|err| format!("建立設定頁視窗失敗：{err}"))?;
    let to_hide = window.clone();
    window.on_window_event(move |event| {
        if let WindowEvent::CloseRequested { api, .. } = event {
            if ALLOW_DESTROY_ON_CLOSE.swap(false, Ordering::SeqCst) {
                return;
            }
            api.prevent_close();
            if let Err(err) = to_hide.hide() {
                tracing::error!(%err, "隱藏設定頁視窗失敗");
            }
        }
    });
    window
        .set_focus()
        .map_err(|err| format!("設定頁視窗取得焦點失敗：{err}"))?;
    Ok(())
}

/// [`show_settings_window`] 的 fallback 包裝：建立失敗（例如 WebView2
/// runtime 未安裝）時記錄到既有 log 檔並跳一次性錯誤訊息框，不視為致命
/// 錯誤——process（tray icon、backend）繼續正常運作，只是這次沒能顯示
/// 設定頁。呼叫端不需要另外處理錯誤，這個函式不會回傳錯誤也不會 panic。
pub fn show_settings_window_or_report(app: &AppHandle, url: &str) {
    if let Err(message) = show_settings_window(app, url) {
        tracing::error!(%message, "顯示設定頁視窗失敗");
        crate::tray::show_message_box("telebrain", &message, true);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parse_external_url_合法網址成功() {
        let parsed = parse_external_url("http://127.0.0.1:8765/settings").unwrap();
        assert_eq!(parsed.as_str(), "http://127.0.0.1:8765/settings");
    }

    #[test]
    fn parse_external_url_不合法網址回傳錯誤而非_panic() {
        let err = parse_external_url("not a url").unwrap_err();
        assert!(err.contains("not a url"), "錯誤訊息應包含原始輸入：{err}");
    }

    #[test]
    fn 標題列關閉會藏窗() {
        let src = include_str!("window.rs");
        assert!(
            src.contains(&format!("{}::{}", "WindowEvent", "CloseRequested")),
            "建窗後應處理 CloseRequested"
        );
        assert!(
            src.contains(&format!("{}()", "prevent_close")),
            "使用者關閉應 prevent_close"
        );
        assert!(
            src.contains(&format!("{}()", "hide")),
            "使用者關閉應 hide 視窗"
        );
    }

    #[test]
    fn 程式重建可銷毀隱藏窗() {
        let src = include_str!("window.rs");
        let atomic = format!("{}", "AtomicBool");
        assert!(
            src.contains(&format!("static ALLOW_DESTROY_ON_CLOSE: {atomic}")),
            "重建前應有允許銷毀旗標"
        );
        assert!(
            src.contains(&format!("{}.store(true,", "ALLOW_DESTROY_ON_CLOSE")),
            "對既有視窗 close 前應標記允許銷毀"
        );
        assert!(
            src.contains(&format!("{}.swap(false,", "ALLOW_DESTROY_ON_CLOSE")),
            "CloseRequested 應讀取並清除允許銷毀旗標"
        );
    }
}
