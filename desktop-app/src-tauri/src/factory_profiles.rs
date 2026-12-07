use std::collections::HashMap;
use std::fmt::Write as _;
use std::fs;
use std::io::ErrorKind;
use std::path::{Path, PathBuf};
use std::sync::{Mutex, MutexGuard};

use serde::Serialize;
use serde_json::Value;

use crate::factory_config::FactoryConfigFile;

static STORE_LOCK: Mutex<()> = Mutex::new(());

#[derive(Serialize)]
pub struct ProfileSummary {
    id: String,
    name: String,
}

impl ProfileSummary {
    fn new(name: String) -> Self {
        Self {
            id: name.clone(),
            name,
        }
    }
}

pub struct ProfileStore {
    directory: PathBuf,
}

impl ProfileStore {
    pub fn new(app_data: &Path, repo: &str) -> Self {
        Self {
            directory: repo_directory(app_data, repo),
        }
    }

    pub fn global(app_data: &Path) -> Self {
        Self {
            directory: app_data.join("factory-profiles").join("global"),
        }
    }

    fn names(&self) -> Result<Vec<String>, String> {
        let entries = match fs::read_dir(&self.directory) {
            Ok(entries) => entries,
            Err(error) if error.kind() == ErrorKind::NotFound => return Ok(Vec::new()),
            Err(error) => return Err(error.to_string()),
        };
        let mut names = Vec::new();
        for entry in entries {
            let entry = entry.map_err(|error| error.to_string())?;
            if !entry
                .file_type()
                .map_err(|error| error.to_string())?
                .is_file()
            {
                continue;
            }
            let filename = entry.file_name();
            let Some(stem) = filename
                .to_str()
                .and_then(|name| name.strip_suffix(".json"))
            else {
                continue;
            };
            if valid_name(stem).is_ok_and(|name| name == stem) {
                names.push(stem.to_owned());
            }
        }
        names.sort_by_cached_key(|name| (name.to_lowercase(), name.clone()));
        Ok(names)
    }

    fn file_path(&self, name: &str) -> PathBuf {
        self.directory.join(format!("{name}.json"))
    }

    fn existing_path(&self, id: &str) -> Result<PathBuf, String> {
        self.names()?
            .into_iter()
            .find(|name| name == id)
            .map(|name| self.file_path(&name))
            .ok_or_else(|| "Factory profile does not exist.".into())
    }

    fn available_name(&self, id: Option<&str>, name: &str) -> Result<String, String> {
        let name = valid_name(name)?;
        let key = name.to_lowercase();
        if self
            .names()?
            .iter()
            .any(|entry| Some(entry.as_str()) != id && entry.to_lowercase() == key)
        {
            return Err("This profile name is already in use.".into());
        }
        Ok(name)
    }

    pub fn list(&self) -> Result<Vec<ProfileSummary>, String> {
        let _guard = lock_store()?;
        Ok(self.names()?.into_iter().map(ProfileSummary::new).collect())
    }

    pub fn load(&self, id: &str) -> Result<Value, String> {
        let _guard = lock_store()?;
        FactoryConfigFile::at(self.existing_path(id)?)
            .load()?
            .ok_or_else(|| "Factory profile does not exist.".into())
    }

    pub fn create(&self, name: &str, config: &Value) -> Result<ProfileSummary, String> {
        let _guard = lock_store()?;
        let name = self.available_name(None, name)?;
        fs::create_dir_all(&self.directory).map_err(|error| error.to_string())?;
        FactoryConfigFile::at(self.file_path(&name)).create(config)?;
        Ok(ProfileSummary::new(name))
    }

    pub fn update(&self, id: &str, config: &Value) -> Result<(), String> {
        let _guard = lock_store()?;
        let path = self.existing_path(id)?;
        FactoryConfigFile::at(path).update(config)
    }

    pub fn rename(&self, id: &str, name: &str) -> Result<ProfileSummary, String> {
        let _guard = lock_store()?;
        let source = self.existing_path(id)?;
        let name = self.available_name(Some(id), name)?;
        if name == id {
            return Ok(ProfileSummary::new(name));
        }

        let destination = self.file_path(&name);
        match fs::symlink_metadata(&destination) {
            // Case-only renames can resolve to the source on a case-insensitive filesystem.
            Ok(metadata) if metadata.is_file() && name.to_lowercase() == id.to_lowercase() => {}
            Ok(_) => return Err("This profile name is already in use.".into()),
            Err(error) if error.kind() == ErrorKind::NotFound => {}
            Err(error) => return Err(error.to_string()),
        }
        fs::rename(source, destination).map_err(|error| error.to_string())?;
        Ok(ProfileSummary::new(name))
    }

    pub fn with_saved_profile<T>(
        &self,
        id: &str,
        operation: impl FnOnce(&Path) -> Result<T, String>,
    ) -> Result<T, String> {
        // Keep the profile in place until the CLI finishes saving its reference.
        let _guard = lock_store()?;
        operation(&self.existing_path(id)?)
    }

    pub fn profile_paths(&self) -> Result<HashMap<PathBuf, String>, String> {
        let _guard = lock_store()?;
        Ok(self
            .names()?
            .into_iter()
            .map(|id| (self.file_path(&id), id))
            .collect())
    }

    pub fn delete<E: From<String>>(
        &self,
        id: &str,
        check_references: impl FnOnce(&Path) -> Result<(), E>,
    ) -> Result<(), E> {
        let _guard = lock_store()?;
        let path = self.existing_path(id)?;
        check_references(&path)?;
        fs::remove_file(path).map_err(|error| E::from(error.to_string()))
    }
}

fn lock_store() -> Result<MutexGuard<'static, ()>, String> {
    STORE_LOCK
        .lock()
        .map_err(|_| "Could not lock factory profiles.".into())
}

fn repo_directory(app_data: &Path, repo: &str) -> PathBuf {
    let mut encoded = String::new();
    for byte in repo.bytes() {
        match byte {
            b'a'..=b'z' | b'0'..=b'9' => encoded.push(char::from(byte)),
            b'/' => encoded.push('-'),
            _ => write!(&mut encoded, "~{byte:02x}").expect("writing to a String cannot fail"),
        }
    }
    let mut directory = app_data.join("factory-profiles");
    for segment in encoded.as_bytes().chunks(96) {
        let segment = std::str::from_utf8(segment).expect("encoded paths use ASCII");
        directory.push(format!("repo{segment}"));
    }
    directory
}

fn valid_name(input: &str) -> Result<String, String> {
    let name = input.trim();
    let reserved_base = name
        .split('.')
        .next()
        .unwrap_or("")
        .trim_end()
        .to_ascii_uppercase();
    let device_name = matches!(
        reserved_base.as_str(),
        "CON" | "PRN" | "AUX" | "NUL" | "CONIN$" | "CONOUT$"
    ) || ["COM", "LPT"].iter().any(|prefix| {
        reserved_base.strip_prefix(*prefix).is_some_and(|suffix| {
            matches!(
                suffix,
                "1" | "2" | "3" | "4" | "5" | "6" | "7" | "8" | "9" | "¹" | "²" | "³"
            )
        })
    });
    if name.is_empty()
        || name.chars().count() > 80
        || name.len() > 240
        || name.ends_with('.')
        || device_name
        || name
            .chars()
            .any(|c| c.is_control() || "<>:\"/\\|?*".contains(c))
    {
        return Err(
            "Enter a profile name with 1 to 80 characters that can be used as a filename.".into(),
        );
    }
    if matches!(
        name.to_lowercase().as_str(),
        "repository default" | "predeterminado del repositorio"
    ) {
        return Err("This profile name is already in use.".into());
    }
    Ok(name.to_owned())
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn global_profiles_persist_and_ignore_the_repository_store() {
        let root = tempfile::tempdir().unwrap();
        let global = ProfileStore::global(root.path());
        let legacy = ProfileStore::new(root.path(), "/project");
        let initial = json!({"agentSandbox": {"agent": "codex"}});
        legacy.create("Legacy", &initial).unwrap();
        assert!(global.list().unwrap().is_empty());
        assert!(global.load("Legacy").is_err());
        assert_eq!(
            global.create(" Quick review ", &initial).unwrap().id,
            "Quick review"
        );
        assert!(global.create("quick REVIEW", &initial).is_err());
        assert!(global.update("Quick review", &json!([])).is_err());
        assert_eq!(global.load("Quick review").unwrap(), initial);
        global.create("alternate", &initial).unwrap();
        assert_eq!(
            global.rename("Quick review", "Review").unwrap().id,
            "Review"
        );
        assert_eq!(global.rename("Review", "review").unwrap().id, "review");
        assert!(global.load("Quick review").is_err());
        let changed = json!({"agentSandbox": {"agent": "codex", "effort": "high"}});
        global.update("review", &changed).unwrap();
        let reopened = ProfileStore::global(root.path());
        let names: Vec<_> = reopened
            .list()
            .unwrap()
            .into_iter()
            .map(|profile| profile.id)
            .collect();
        assert_eq!(names, ["alternate", "review"]);
        assert_eq!(reopened.load("review").unwrap(), changed);
        reopened.delete("review", |_| Ok::<(), String>(())).unwrap();
        reopened
            .delete("alternate", |_| Ok::<(), String>(()))
            .unwrap();
        assert!(global.list().unwrap().is_empty());
        assert_eq!(legacy.load("Legacy").unwrap(), initial);
    }

    #[test]
    fn validates_portable_profile_names() {
        for invalid in [
            "../escape",
            "a\\b",
            "a:b",
            "a\0b",
            "Trailing.",
            " ",
            "COM1",
            "lpt².backup",
            "Repository DEFAULT",
            "Predeterminado del repositorio",
        ] {
            assert!(valid_name(invalid).is_err(), "{invalid:?}");
        }
        assert!(valid_name(&"a".repeat(80)).is_ok());
        assert!(valid_name(&"a".repeat(81)).is_err());
        assert!(valid_name(&"界".repeat(80)).is_ok());
        assert!(valid_name(&"🖍".repeat(61)).is_err());
        assert_eq!(valid_name("  Ágil  2  ").unwrap(), "Ágil  2");
    }

    #[test]
    fn encodes_registered_paths_without_losing_distinctions() {
        let data = Path::new("/data");
        assert_eq!(
            repo_directory(data, "/home/ernesto/my-repo"),
            data.join("factory-profiles/repo-home-ernesto-my~2drepo"),
        );
        assert_ne!(
            repo_directory(data, "/some/repo"),
            repo_directory(data, "/some-repo")
        );
        assert_ne!(
            repo_directory(data, "/home/Ernesto"),
            repo_directory(data, "/home/ernesto")
        );
        assert_eq!(
            repo_directory(data, &format!("/{}", "a".repeat(110))),
            data.join("factory-profiles")
                .join(format!("repo-{}", "a".repeat(95)))
                .join(format!("repo{}", "a".repeat(15))),
        );
    }

    #[test]
    fn malformed_profile_is_reported_and_left_intact() {
        let temp = tempfile::tempdir().unwrap();
        let store = ProfileStore::global(temp.path());
        fs::create_dir_all(&store.directory).unwrap();
        let path = store.directory.join("Broken.json");
        fs::write(&path, "{broken").unwrap();
        assert_eq!(store.list().unwrap()[0].name, "Broken");
        assert!(store.load("Broken").is_err());
        assert_eq!(fs::read_to_string(path).unwrap(), "{broken");
    }

    #[test]
    fn blocked_delete_leaves_profile_available() {
        let fixture = tempfile::tempdir().unwrap();
        let config = json!({"agentSandbox": {"agent": "codex"}});
        let store = ProfileStore::global(fixture.path());
        store.create("Review", &config).unwrap();
        let failure = store.delete("Review", |_| Err("Referenced".to_owned()));
        assert_eq!(failure.unwrap_err(), "Referenced");
        assert_eq!(store.load("Review").unwrap(), config);
    }
}
