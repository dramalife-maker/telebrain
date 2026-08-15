//! 設定頁視窗：`--tray` 模式下顯示既有 app 殼頁面的原生視窗殼。
//!
//! 標題列關閉會 hide，不結束 process。再次開啟若既有（含隱藏）視窗存在，
//! 則 show／unminimize／set_focus，不新建；目標 URL 與目前不同時先 navigate。

use tauri::{AppHandle, Manager, WebviewUrl, WebviewWindowBuilder, WindowEvent};

const SETTINGS_WINDOW_LABEL: &str = "settings";
const SETTINGS_WINDOW_TITLE: &str = "telebrain";

fn parse_external_url(url: &str) -> Result<tauri::Url, String> {
    url.parse()
        .map_err(|err| format!("設定頁網址格式錯誤 {url:?}：{err}"))
}

/// 顯示設定頁視窗，navigate 到 `url`（既有 app 殼頁面，不是 Tauri
/// 自帶前端資源）；若既有視窗存在則顯示該窗，不新建。
///
/// 呼叫端注意：`WebviewWindowBuilder::build()` 在 Windows 上，若從同步的
/// event handler／command 內呼叫可能 deadlock（WebView2 COM 執行緒模型的
/// 已知限制，見 tauri 文件）；需要從獨立 thread 或非同步情境呼叫。
fn show_settings_window(app: &AppHandle, url: &str) -> Result<(), String> {
    if let Some(existing) = app.get_webview_window(SETTINGS_WINDOW_LABEL) {
        let parsed = parse_external_url(url)?;
        let needs_navigate = match existing.url() {
            Ok(current) => current != parsed,
            Err(_) => true,
        };
        if needs_navigate {
            existing
                .navigate(parsed)
                .map_err(|err| format!("設定頁視窗導向失敗：{err}"))?;
        }
        existing
            .show()
            .map_err(|err| format!("顯示設定頁視窗失敗：{err}"))?;
        existing
            .unminimize()
            .map_err(|err| format!("還原設定頁視窗失敗：{err}"))?;
        existing
            .set_focus()
            .map_err(|err| format!("設定頁視窗取得焦點失敗：{err}"))?;
        return Ok(());
    }
    let parsed = parse_external_url(url)?;
    let window =
        WebviewWindowBuilder::new(app, SETTINGS_WINDOW_LABEL, WebviewUrl::External(parsed))
            .title(SETTINGS_WINDOW_TITLE)
            .inner_size(960.0, 720.0)
            .min_inner_size(800.0, 600.0)
            .build()
            .map_err(|err| format!("建立設定頁視窗失敗：{err}"))?;
    let to_hide = window.clone();
    window.on_window_event(move |event| {
        if let WindowEvent::CloseRequested { api, .. } = event {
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
    fn 既有窗路徑會navigate到目標url() {
        let src = include_str!("window.rs");
        let reuse_start = src.find("get_webview_window").expect("應先找既有窗");
        let reuse_end = src[reuse_start..]
            .find("WebviewWindowBuilder")
            .map(|i| reuse_start + i)
            .expect("既有窗分支應在 Builder 之前結束");
        let reuse = &src[reuse_start..reuse_end];
        assert!(
            reuse.contains(&format!(".{}", "navigate")),
            "既有窗路徑應 navigate"
        );
        assert!(
            reuse.contains("parse_external_url"),
            "既有窗 navigate 目標應來自 parse_external_url"
        );
    }

    #[test]
    fn 既有窗再開改為顯示並聚焦() {
        let src = include_str!("window.rs");
        assert!(
            src.contains("get_webview_window"),
            "再開應先找既有 settings 視窗"
        );
        assert!(
            src.contains(&format!("{}()", "unminimize")),
            "既有窗應 unminimize"
        );
        assert!(src.contains(&format!(".{}()", "show")), "既有窗應 show");
        assert!(
            src.contains(&format!("{}()", "set_focus")),
            "既有窗應 set_focus"
        );
        assert!(
            !src.contains(&format!("{}.{}()", "existing", "close")),
            "既有窗分支不得 close 再建"
        );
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
}
