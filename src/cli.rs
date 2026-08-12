//! CLI 參數解析。純函式，不碰 `std::env`，方便測試。
//!
//! 支援 `--tray` flag 與 positional config 路徑並存，兩者互不影響彼此的解析。

use std::path::PathBuf;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct CliArgs {
    /// 是否以 Windows tray 常駐模式啟動。
    pub tray: bool,
    /// positional 參數指定的設定檔路徑；未提供時由呼叫端決定預設值
    /// （前景模式用 `config.yaml`，tray 模式用 `%APPDATA%\telebrain\config.yaml`）。
    pub config_path: Option<PathBuf>,
}

/// 解析命令列參數（不含程式名稱本身，即 `args().skip(1)` 之後的部分）。
pub fn parse(args: impl IntoIterator<Item = String>) -> CliArgs {
    let mut tray = false;
    let mut config_path = None;
    for arg in args {
        if arg == "--tray" {
            tray = true;
        } else if config_path.is_none() {
            config_path = Some(PathBuf::from(arg));
        }
    }
    CliArgs { tray, config_path }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn args(items: &[&str]) -> Vec<String> {
        items.iter().map(|s| s.to_string()).collect()
    }

    #[test]
    fn 無參數時_tray關閉且無路徑() {
        let result = parse(args(&[]));
        assert_eq!(
            result,
            CliArgs {
                tray: false,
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
                config_path: None
            }
        );
    }

    #[test]
    fn 僅路徑時_tray關閉且有路徑() {
        let result = parse(args(&["config.yaml"]));
        assert_eq!(
            result,
            CliArgs {
                tray: false,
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
                config_path: Some(PathBuf::from("my-config.yaml"))
            }
        );

        let result_reversed = parse(args(&["my-config.yaml", "--tray"]));
        assert_eq!(result_reversed, result);
    }
}
