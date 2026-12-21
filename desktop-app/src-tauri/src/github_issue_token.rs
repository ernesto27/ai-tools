use crate::credential_file;
use serde::{Deserialize, Serialize};
use std::path::Path;
use std::process::Command;

const READ_ERROR: &str = "Could not read the saved GitHub issue token.";
const WRITE_ERROR: &str = "Could not save the GitHub issue token.";
const INVALID_TOKEN: &str = "Enter a valid GitHub issue token.";

#[derive(Deserialize, Serialize)]
pub struct GitHubIssueToken {
    token: String,
}

impl GitHubIssueToken {
    fn is_valid(&self) -> bool {
        !self.token.is_empty() && self.token.bytes().all(|byte| byte.is_ascii_graphic())
    }

    pub fn load(path: &Path) -> Result<Option<Self>, String> {
        let token = credential_file::load::<Self>(path).map_err(|_| READ_ERROR)?;
        if token.as_ref().is_some_and(|token| !token.is_valid()) {
            return Err(READ_ERROR.into());
        }
        Ok(token)
    }

    pub fn save(path: &Path, value: &str) -> Result<(), String> {
        let token = Self {
            token: value.trim().to_owned(),
        };
        if !token.is_valid() {
            return Err(INVALID_TOKEN.into());
        }
        credential_file::save(path, &token).map_err(|_| WRITE_ERROR.into())
    }

    pub fn clear(path: &Path) -> Result<(), String> {
        credential_file::clear(path).map_err(|_| "Could not clear the GitHub issue token.".into())
    }

    pub fn apply_to(&self, command: &mut Command) {
        command.env("GITHUB_ISSUE_TOKEN", &self.token);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn saves_replaces_and_clears_token() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("github-issue-token.json");
        assert!(GitHubIssueToken::load(&path).unwrap().is_none());

        GitHubIssueToken::save(&path, " first-token ").unwrap();
        for value in ["", "   ", "invalid token", "invalid\ntoken", "token\0"] {
            assert_eq!(
                GitHubIssueToken::save(&path, value),
                Err(INVALID_TOKEN.into())
            );
        }
        let saved = GitHubIssueToken::load(&path).unwrap().unwrap();
        assert_eq!(saved.token, "first-token");

        GitHubIssueToken::save(&path, "replacement-token").unwrap();
        let saved = GitHubIssueToken::load(&path).unwrap().unwrap();
        assert_eq!(saved.token, "replacement-token");

        GitHubIssueToken::clear(&path).unwrap();
        GitHubIssueToken::clear(&path).unwrap();
        assert!(GitHubIssueToken::load(&path).unwrap().is_none());
    }

    #[test]
    fn rejects_corrupt_storage_without_exposing_contents() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("github-issue-token.json");
        GitHubIssueToken::save(&path, "fake-token").unwrap();
        std::fs::write(&path, "not-json-fake-token").unwrap();
        assert!(matches!(GitHubIssueToken::load(&path), Err(error) if error == READ_ERROR));
    }

    #[cfg(unix)]
    #[test]
    fn rejects_symlinks_and_insecure_permissions() {
        use std::fs::{self, Permissions};
        use std::os::unix::fs::{PermissionsExt, symlink};

        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("github-issue-token.json");
        GitHubIssueToken::save(&path, "fake-token").unwrap();
        assert_eq!(
            fs::metadata(&path).unwrap().permissions().mode() & 0o7777,
            0o600
        );
        let link = directory.path().join("link");
        symlink(&path, &link).unwrap();
        assert!(matches!(GitHubIssueToken::load(&link), Err(error) if error == READ_ERROR));
        fs::set_permissions(&path, Permissions::from_mode(0o644)).unwrap();
        assert!(matches!(GitHubIssueToken::load(&path), Err(error) if error == READ_ERROR));
    }
}
