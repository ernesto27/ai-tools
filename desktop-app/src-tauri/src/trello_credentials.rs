use serde::{Deserialize, Serialize};
use std::fs::{self, OpenOptions};
use std::io::{self, Write};
use std::path::Path;
use std::process::Command;
use tempfile::NamedTempFile;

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
        let mut options = OpenOptions::new();
        options.read(true);
        #[cfg(unix)]
        {
            use std::os::unix::fs::OpenOptionsExt;
            options.custom_flags(libc::O_NOFOLLOW | libc::O_NONBLOCK);
        }

        let file = match options.open(path) {
            Ok(file) => file,
            Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
            Err(_) => return Err(READ_ERROR.into()),
        };
        let metadata = file.metadata().map_err(|_| READ_ERROR)?;
        if !metadata.is_file() {
            return Err(READ_ERROR.into());
        }
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            if metadata.permissions().mode() & 0o7777 != 0o600 {
                return Err(READ_ERROR.into());
            }
        }
        let pair: Self = serde_json::from_reader(file).map_err(|_| READ_ERROR)?;
        if !pair.is_valid() {
            return Err(READ_ERROR.into());
        }
        Ok(Some(pair))
    }

    pub fn save(mut self, path: &Path) -> Result<(), String> {
        self.api_key = self.api_key.trim().to_owned();
        self.token = self.token.trim().to_owned();
        if !self.is_valid() {
            return Err(INVALID_PAIR_ERROR.into());
        }

        let directory = path.parent().ok_or(WRITE_ERROR)?;
        fs::create_dir_all(directory).map_err(|_| WRITE_ERROR)?;
        let mut file = NamedTempFile::new_in(directory).map_err(|_| WRITE_ERROR)?;
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            file.as_file()
                .set_permissions(fs::Permissions::from_mode(0o600))
                .map_err(|_| WRITE_ERROR)?;
        }
        serde_json::to_writer(file.as_file_mut(), &self).map_err(|_| WRITE_ERROR)?;
        file.flush().map_err(|_| WRITE_ERROR)?;
        file.as_file().sync_all().map_err(|_| WRITE_ERROR)?;
        file.persist(path).map_err(|_| WRITE_ERROR)?;
        Ok(())
    }

    pub fn clear(path: &Path) -> Result<(), String> {
        match fs::remove_file(path) {
            Ok(()) => Ok(()),
            Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(()),
            Err(_) => Err("Could not clear Trello credentials.".into()),
        }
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
