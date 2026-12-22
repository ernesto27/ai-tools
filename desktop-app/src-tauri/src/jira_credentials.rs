use crate::credential_file;
use serde::{Deserialize, Serialize};
use std::path::Path;
use std::process::Command;

pub const READ_ERROR: &str = "Could not read saved Jira credentials. Check Jira in Settings.";
pub const WRITE_ERROR: &str = "Could not update saved Jira credentials.";
pub const INVALID_FIELDS: &str = "invalidJiraCredentials";

#[derive(Deserialize, Serialize)]
pub struct JiraCredentials {
    site: String,
    email: String,
    token: String,
}

fn https_origin(raw: &str) -> Option<String> {
    let value = raw.trim();
    value.strip_prefix("https://")?;
    let url = tauri::Url::parse(value).ok()?;
    Some(url.origin().ascii_serialization())
}

fn valid_email(email: &str) -> bool {
    let Some((account, domain)) = email.split_once('@') else {
        return false;
    };
    !account.is_empty()
        && !domain.is_empty()
        && !domain.contains('@')
        && !email.chars().any(char::is_whitespace)
        && !email.chars().any(char::is_control)
}

fn valid_token(token: &str) -> bool {
    !token.is_empty() && token.trim() == token && !token.chars().any(char::is_control)
}

impl JiraCredentials {
    pub fn site(&self) -> &str {
        &self.site
    }

    pub fn load(path: &Path) -> Result<Option<Self>, String> {
        let credentials = credential_file::load::<Self>(path).map_err(|_| READ_ERROR)?;
        if credentials.as_ref().is_some_and(|saved| {
            https_origin(&saved.site).as_deref() != Some(saved.site.as_str())
                || !valid_email(&saved.email)
                || !valid_token(&saved.token)
        }) {
            return Err(READ_ERROR.into());
        }
        Ok(credentials)
    }

    pub fn save(mut self, path: &Path) -> Result<String, String> {
        self.site = https_origin(&self.site).ok_or(INVALID_FIELDS)?;
        self.email = self.email.trim().to_owned();
        self.token = self.token.trim().to_owned();
        if !valid_email(&self.email) || !valid_token(&self.token) {
            return Err(INVALID_FIELDS.into());
        }
        credential_file::save(path, &self).map_err(|_| WRITE_ERROR)?;
        Ok(self.site)
    }

    pub fn clear(path: &Path) -> Result<(), String> {
        credential_file::clear(path).map_err(|_| WRITE_ERROR.into())
    }

    pub fn matches_issue_site(&self, issue_url: &str) -> bool {
        https_origin(issue_url).as_deref() == Some(self.site.as_str())
    }

    pub fn apply_to(&self, command: &mut Command) {
        command
            .env("JIRA_EMAIL", &self.email)
            .env("JIRA_API_TOKEN", &self.token);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn credentials(site: &str, email: &str, token: &str) -> JiraCredentials {
        JiraCredentials {
            site: site.into(),
            email: email.into(),
            token: token.into(),
        }
    }

    #[test]
    fn saves_replaces_and_clears_credentials() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("jira-credentials.json");
        assert!(JiraCredentials::load(&path).unwrap().is_none());
        let first = credentials(
            " https://example.atlassian.net/ ",
            " user@example.test ",
            " fake-token ",
        );
        assert_eq!(first.save(&path).unwrap(), "https://example.atlassian.net");

        assert!(
            credentials("https://other.atlassian.net", "invalid", "new-token")
                .save(&path)
                .is_err()
        );
        let saved = JiraCredentials::load(&path).unwrap().unwrap();
        assert_eq!(saved.site(), "https://example.atlassian.net");
        assert_eq!(saved.email, "user@example.test");
        assert_eq!(saved.token, "fake-token");

        credentials(
            "https://other.atlassian.net",
            "next@example.test",
            "new-token",
        )
        .save(&path)
        .unwrap();
        assert_eq!(
            JiraCredentials::load(&path).unwrap().unwrap().site(),
            "https://other.atlassian.net"
        );
        JiraCredentials::clear(&path).unwrap();
        JiraCredentials::clear(&path).unwrap();
        assert!(JiraCredentials::load(&path).unwrap().is_none());
    }

    #[test]
    fn requires_an_https_url_and_matches_only_the_saved_origin() {
        for invalid in [
            "http://example.atlassian.net",
            "example.atlassian.net",
            "https://",
            "https://invalid host",
            "https://example.atlassian.net:bad",
        ] {
            assert_eq!(https_origin(invalid), None, "{invalid}");
        }

        let saved = credentials(
            "https://example.atlassian.net",
            "user@example.test",
            "fake-token",
        );
        assert!(saved.matches_issue_site("https://example.atlassian.net/browse/SF-123?x=1"));
        for url in [
            "https://other.atlassian.net/browse/SF-123",
            "https://example.atlassian.net.evil.test/browse/SF-123",
            "https://example.atlassian.net@other.atlassian.net/browse/SF-123",
            "https://example.atlassian.net:8443/browse/SF-123",
            "http://example.atlassian.net/browse/SF-123",
        ] {
            assert!(!saved.matches_issue_site(url), "{url}");
        }
        assert!(!valid_token("invalid\nvalue"));
        assert!(!valid_email("a@@example.test"));
    }

    #[test]
    fn reports_a_fixed_read_error_for_invalid_data() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("jira-credentials.json");
        std::fs::write(&path, "fake sensitive text").unwrap();
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            std::fs::set_permissions(&path, std::fs::Permissions::from_mode(0o600)).unwrap();
        }
        assert!(matches!(JiraCredentials::load(&path), Err(error) if error == READ_ERROR));
    }
}
