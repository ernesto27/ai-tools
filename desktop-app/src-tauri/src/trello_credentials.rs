use crate::credential_file;
use serde::{Deserialize, Serialize};
use std::path::Path;
use std::process::Command;

const READ_ERROR: &str = "Could not read saved Trello credentials.";
const WRITE_ERROR: &str = "Could not save Trello credentials.";
pub const INVALID_PAIR_ERROR: &str = "Enter both a valid Trello API key and token.";

#[derive(Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct TrelloCredentials {
    api_key: String,
    token: String,
}

impl TrelloCredentials {
    fn is_valid(&self) -> bool {
        [&self.api_key, &self.token].into_iter().all(|value| {
            !value.is_empty() && value.trim() == value && !value.chars().any(char::is_control)
        })
    }

    pub fn load(path: &Path) -> Result<Option<Self>, String> {
        let pair = credential_file::load::<Self>(path).map_err(|_| READ_ERROR)?;
        if pair.as_ref().is_some_and(|pair| !pair.is_valid()) {
            return Err(READ_ERROR.into());
        }
        Ok(pair)
    }

    pub fn save(mut self, path: &Path) -> Result<(), String> {
        self.api_key = self.api_key.trim().to_owned();
        self.token = self.token.trim().to_owned();
        if !self.is_valid() {
            return Err(INVALID_PAIR_ERROR.into());
        }
        credential_file::save(path, &self).map_err(|_| WRITE_ERROR.into())
    }

    pub fn clear(path: &Path) -> Result<(), String> {
        credential_file::clear(path).map_err(|_| "Could not clear Trello credentials.".into())
    }

    pub fn apply_to(&self, command: &mut Command) {
        command
            .env("TRELLO_API_KEY", &self.api_key)
            .env("TRELLO_API_TOKEN", &self.token);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn pair(api_key: &str, token: &str) -> TrelloCredentials {
        TrelloCredentials {
            api_key: api_key.into(),
            token: token.into(),
        }
    }

    #[test]
    fn saves_replaces_and_clears_the_pair() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("trello-credentials.json");
        assert!(TrelloCredentials::load(&path).unwrap().is_none());
        pair(" first ", " token ").save(&path).unwrap();
        assert!(pair("", "other").save(&path).is_err());
        let first = TrelloCredentials::load(&path).unwrap().unwrap();
        assert_eq!((&*first.api_key, &*first.token), ("first", "token"));

        pair("next", "new-token").save(&path).unwrap();
        let next = TrelloCredentials::load(&path).unwrap().unwrap();
        assert_eq!((&*next.api_key, &*next.token), ("next", "new-token"));

        TrelloCredentials::clear(&path).unwrap();
        TrelloCredentials::clear(&path).unwrap();
        assert!(TrelloCredentials::load(&path).unwrap().is_none());
    }

    #[cfg(unix)]
    #[test]
    fn rejects_extra_file_permissions_symlinks_and_malformed_data() {
        use std::fs;
        use std::os::unix::fs::{PermissionsExt, symlink};
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("trello-credentials.json");
        pair("key", "token").save(&path).unwrap();
        let link = directory.path().join("link");
        symlink(&path, &link).unwrap();
        assert!(matches!(TrelloCredentials::load(&link), Err(error) if error == READ_ERROR));

        fs::set_permissions(&path, fs::Permissions::from_mode(0o644)).unwrap();
        assert!(matches!(TrelloCredentials::load(&path), Err(error) if error == READ_ERROR));
        fs::set_permissions(&path, fs::Permissions::from_mode(0o600)).unwrap();
        fs::write(&path, "malformed fake secret").unwrap();
        assert!(matches!(TrelloCredentials::load(&path), Err(error) if error == READ_ERROR));
    }
}
