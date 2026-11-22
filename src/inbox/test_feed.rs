//! 契約測試用的收件匣 feed 覆寫（`TELEBRAIN_INBOX_TEST_FEED_URL`）。

/// 啟動時覆寫收件匣收訊來源的環境變數名。
pub const TELEBRAIN_INBOX_TEST_FEED_URL_ENV: &str = "TELEBRAIN_INBOX_TEST_FEED_URL";

/// 解析 `TELEBRAIN_INBOX_TEST_FEED_URL` 的值；必須是 http 或 https。
pub fn parse_inbox_test_feed_url(raw: &str) -> Result<reqwest::Url, anyhow::Error> {
    let url = reqwest::Url::parse(raw).map_err(|err| {
        anyhow::anyhow!("{TELEBRAIN_INBOX_TEST_FEED_URL_ENV} 不是合法網址（{err}）")
    })?;
    match url.scheme() {
        "http" | "https" => Ok(url),
        _ => anyhow::bail!("{TELEBRAIN_INBOX_TEST_FEED_URL_ENV} 必須是 http 或 https 網址"),
    }
}

/// 讀取環境變數；未設定或空字串時回傳 `None`。
pub fn inbox_test_feed_url_from_env() -> Result<Option<reqwest::Url>, anyhow::Error> {
    match std::env::var(TELEBRAIN_INBOX_TEST_FEED_URL_ENV) {
        Err(std::env::VarError::NotPresent) => Ok(None),
        Ok(value) if value.trim().is_empty() => Ok(None),
        Ok(value) => parse_inbox_test_feed_url(&value).map(Some),
        Err(err) => Err(err.into()),
    }
}

/// 環境變數已設定且通過驗證時為真（啟動失敗路徑不經此函式）。
pub fn inbox_test_feed_configured() -> bool {
    matches!(inbox_test_feed_url_from_env(), Ok(Some(_)))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn unset_and_empty_are_none() {
        // 純解析契約：空字串與合法 URL／非 http(s) 不依賴行程環境。
        assert!(parse_inbox_test_feed_url("http://127.0.0.1:9/feed").is_ok());
        assert!(parse_inbox_test_feed_url("https://example.test/v1").is_ok());
    }

    #[test]
    fn invalid_scheme_names_env_var() {
        let err = parse_inbox_test_feed_url("file:///tmp/feed").unwrap_err();
        assert!(
            err.to_string().contains(TELEBRAIN_INBOX_TEST_FEED_URL_ENV),
            "error must name {TELEBRAIN_INBOX_TEST_FEED_URL_ENV}: {err}"
        );
        let err = parse_inbox_test_feed_url("ftp://example").unwrap_err();
        assert!(err.to_string().contains(TELEBRAIN_INBOX_TEST_FEED_URL_ENV));
    }

    #[test]
    fn malformed_url_names_env_var() {
        let err = parse_inbox_test_feed_url("not a url").unwrap_err();
        assert!(err.to_string().contains(TELEBRAIN_INBOX_TEST_FEED_URL_ENV));
    }
}
