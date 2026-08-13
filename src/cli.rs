//! CLI 參數解析。純函式，不碰 `std::env`，方便測試。
//!
//! 支援 `--tray`／`--console` flag 與 positional config 路徑並存，三者互不
//! 影響彼此的解析。

use std::path::PathBuf;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct CliArgs {
    /// 明確要求 Windows tray 常駐模式。Windows 上已是預設（見
    /// [`CliArgs::wants_tray`]）；登入自動啟動寫進 registry 的指令仍帶著它。
    pub tray: bool,
    /// 明確要求前景 console 模式（stdout log、Ctrl+C 收工）。
    pub console: bool,
    /// positional 參數指定的設定檔路徑；未提供時由呼叫端決定預設值
    /// （前景模式用 `config.yaml`，tray 模式用 `%APPDATA%\telebrain\config.yaml`）。
    pub config_path: Option<PathBuf>,
}

impl CliArgs {
    /// 是否該走 tray 模式。Windows 上「沒帶 flag」＝ tray，因為安裝後從捷徑
    /// 或開始選單啟動時不會帶任何參數，使用者期待的是 GUI 而不是 console
    /// 視窗；要 console 模式得明確指定 `--console`。
    ///
    /// `--console` 勝過 `--tray`：前者是使用者當下明確的要求，後者可能只是
    /// 沿用登入自動啟動 registry 值裡既有的參數。
    pub fn wants_tray(&self) -> bool {
        !self.console
    }
}

/// 解析命令列參數（不含程式名稱本身，即 `args().skip(1)` 之後的部分）。
pub fn parse(args: impl IntoIterator<Item = String>) -> CliArgs {
    let mut tray = false;
    let mut console = false;
    let mut config_path = None;
    for arg in args {
        if arg == "--tray" {
            tray = true;
        } else if arg == "--console" {
            console = true;
        } else if config_path.is_none() {
            config_path = Some(PathBuf::from(arg));
        }
    }
    CliArgs {
        tray,
        console,
        config_path,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn args(items: &[&str]) -> Vec<String> {
        items.iter().map(|s| s.to_string()).collect()
    }

    #[test]
    fn 無參數時_兩個flag皆關閉且無路徑() {
        let result = parse(args(&[]));
        assert_eq!(
            result,
            CliArgs {
                tray: false,
                console: false,
                config_path: None
            }
        );
    }

    #[test]
    fn 僅tray_flag時_tray開啟且無路徑() {
        let result = parse(args(&["--tray"]));
        assert_eq!(
            result,
            CliArgs {
                tray: true,
                console: false,
                config_path: None
            }
        );
    }

    #[test]
    fn 僅路徑時_兩個flag皆關閉且有路徑() {
        let result = parse(args(&["config.yaml"]));
        assert_eq!(
            result,
            CliArgs {
                tray: false,
                console: false,
                config_path: Some(PathBuf::from("config.yaml"))
            }
        );
    }

    #[test]
    fn tray加路徑時_兩者皆有_且順序不影響結果() {
        let result = parse(args(&["--tray", "my-config.yaml"]));
        assert_eq!(
            result,
            CliArgs {
                tray: true,
                console: false,
                config_path: Some(PathBuf::from("my-config.yaml"))
            }
        );

        let result_reversed = parse(args(&["my-config.yaml", "--tray"]));
        assert_eq!(result_reversed, result);
    }

    #[test]
    fn console_flag加路徑時_兩者皆有_且順序不影響結果() {
        let result = parse(args(&["--console", "my-config.yaml"]));
        assert_eq!(
            result,
            CliArgs {
                tray: false,
                console: true,
                config_path: Some(PathBuf::from("my-config.yaml"))
            }
        );

        let result_reversed = parse(args(&["my-config.yaml", "--console"]));
        assert_eq!(result_reversed, result);
    }

    /// `--console` 不會被當成 positional 路徑吃掉。
    #[test]
    fn console_flag不佔用positional路徑() {
        let result = parse(args(&["--console"]));
        assert_eq!(result.config_path, None);
        assert!(result.console);
    }

    /// Windows 上「沒有 flag」等同 tray 模式；`--console` 才走前景。
    /// 兩個 flag 同時出現時 `--console` 優先——明確要求 console 的意圖
    /// 比 `--tray`（登入自動啟動的 registry 值仍帶著它）更具體。
    #[test]
    fn wants_tray_預設為真_console則為假() {
        assert!(parse(args(&[])).wants_tray());
        assert!(parse(args(&["--tray"])).wants_tray());
        assert!(!parse(args(&["--console"])).wants_tray());
        assert!(!parse(args(&["--tray", "--console"])).wants_tray());
    }
}
