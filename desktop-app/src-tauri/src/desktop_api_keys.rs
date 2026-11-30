use serde::{Deserialize, Serialize};
use std::fs::{self, OpenOptions};
use std::io::{self, Write};
use std::path::Path;
use std::process::Command;
use tempfile::NamedTempFile;

const READ_ERROR: &str = "Could not read desktop API keys.";
const WRITE_ERROR: &str = "Could not save desktop API keys.";

#[derive(Clone, Copy, Debug, Default, Deserialize, Serialize, PartialEq, Eq)]
pub struct ProviderFlags {
    pub codex: bool,
    pub claude: bool,
}

impl ProviderFlags {
    pub fn any(self) -> bool {
        self.codex || self.claude
    }
}

#[derive(Clone, Copy, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Provider {
    Codex,
    Claude,
}

#[derive(Default, Deserialize, Serialize, PartialEq, Eq)]
#[serde(default)]
pub struct Credentials {
    #[serde(skip_serializing_if = "Option::is_none")]
    codex: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    claude: Option<String>,
}

impl Credentials {
    pub fn read(path: &Path) -> Result<Self, String> {
        let mut options = OpenOptions::new();
        options.read(true);
        #[cfg(unix)]
        {
            use std::os::unix::fs::OpenOptionsExt;
            options.custom_flags(libc::O_NOFOLLOW | libc::O_NONBLOCK);
        }

        let file = match options.open(path) {
            Ok(file) => file,
            Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(Self::default()),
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
        #[derive(Deserialize)]
        struct CredentialFile {
            #[serde(flatten)]
            credentials: Credentials,
        }
        let CredentialFile { credentials } =
            serde_json::from_reader(file).map_err(|_| READ_ERROR)?;
        for key in [credentials.codex.as_deref(), credentials.claude.as_deref()]
            .into_iter()
            .flatten()
        {
            if !valid_key(key) || key != key.trim() {
                return Err(READ_ERROR.into());
            }
        }
        Ok(credentials)
    }

    pub fn status(&self) -> ProviderFlags {
        ProviderFlags {
            codex: self.codex.is_some(),
            claude: self.claude.is_some(),
        }
    }

    pub fn update(
        path: &Path,
        provider: Provider,
        value: Option<String>,
    ) -> Result<ProviderFlags, String> {
        let value = value
            .map(|key| {
                let key = key.trim();
                valid_key(key)
                    .then(|| key.to_owned())
                    .ok_or("Enter a valid API key.")
            })
            .transpose()?;
        let mut credentials = Self::read(path)?;
        let slot = match provider {
            Provider::Codex => &mut credentials.codex,
            Provider::Claude => &mut credentials.claude,
        };
        if *slot != value {
            *slot = value;
            credentials.write(path)?;
        }
        Ok(credentials.status())
    }

    fn write(&self, path: &Path) -> Result<(), String> {
        let parent = path.parent().ok_or(WRITE_ERROR)?;
        fs::create_dir_all(parent).map_err(|_| WRITE_ERROR)?;
        let mut temporary = NamedTempFile::new_in(parent).map_err(|_| WRITE_ERROR)?;
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            temporary
                .as_file()
                .set_permissions(fs::Permissions::from_mode(0o600))
                .map_err(|_| WRITE_ERROR)?;
        }
        serde_json::to_writer_pretty(&mut temporary, self).map_err(|_| WRITE_ERROR)?;
        temporary.write_all(b"\n").map_err(|_| WRITE_ERROR)?;
        temporary.as_file().sync_all().map_err(|_| WRITE_ERROR)?;
        temporary.persist(path).map_err(|_| WRITE_ERROR)?;
        Ok(())
    }

    pub fn apply(&self, command: &mut Command, preferences: ProviderFlags) {
        if let (true, Some(key)) = (preferences.codex, self.codex.as_deref()) {
            command.env("SOFT_FACTORY_CODEX_API_KEY", key);
        }
        if let (true, Some(key)) = (preferences.claude, self.claude.as_deref()) {
            command.env("SOFT_FACTORY_CLAUDE_API_KEY", key);
        }
    }
}

fn valid_key(value: &str) -> bool {
    !value.is_empty() && !value.chars().any(char::is_control)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn stores_replaces_and_clears_each_provider_independently() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("credentials.json");
        assert!(
            !Credentials::update(&path, Provider::Codex, None)
                .unwrap()
                .any()
        );
        assert!(!path.exists());

        Credentials::update(&path, Provider::Codex, Some("  example-codex  ".into())).unwrap();
        Credentials::update(&path, Provider::Claude, Some("example-claude".into())).unwrap();
        Credentials::update(&path, Provider::Codex, Some("replacement".into())).unwrap();
        let credentials = Credentials::read(&path).unwrap();
        assert_eq!(credentials.codex.as_deref(), Some("replacement"));
        assert_eq!(credentials.claude.as_deref(), Some("example-claude"));

        let status = Credentials::update(&path, Provider::Codex, None).unwrap();
        assert!(!status.codex);
        assert!(status.claude);
        assert_eq!(
            serde_json::to_value(status).unwrap(),
            serde_json::json!({
                "codex": false,
                "claude": true
            })
        );

        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            assert_eq!(
                fs::metadata(&path).unwrap().permissions().mode() & 0o7777,
                0o600
            );
        }
    }

    #[test]
    fn invalid_input_and_malformed_files_do_not_replace_data() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("credentials.json");
        Credentials::update(&path, Provider::Codex, Some("example".into())).unwrap();
        let original = fs::read(&path).unwrap();
        for key in [" ", "prefix\0suffix", "one\ntwo"] {
            assert!(Credentials::update(&path, Provider::Codex, Some(key.into())).is_err());
            assert_eq!(fs::read(&path).unwrap(), original);
        }
        for malformed in ["invalid credential sentinel", "[]"] {
            fs::write(&path, malformed).unwrap();
            assert_eq!(
                Credentials::update(&path, Provider::Codex, None).unwrap_err(),
                READ_ERROR
            );
            assert_eq!(fs::read_to_string(&path).unwrap(), malformed);
        }
    }

    #[cfg(unix)]
    #[test]
    fn rejects_permissive_files_and_symbolic_links() {
        use std::os::unix::fs::{PermissionsExt, symlink};

        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("credentials.json");
        Credentials::update(&path, Provider::Codex, Some("example".into())).unwrap();
        let alias = directory.path().join("alias");
        symlink(&path, &alias).unwrap();
        assert!(Credentials::read(&alias).is_err());
        fs::set_permissions(&path, fs::Permissions::from_mode(0o644)).unwrap();
        assert!(Credentials::read(&path).is_err());
    }
}
