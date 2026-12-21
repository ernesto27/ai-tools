use serde::{Serialize, de::DeserializeOwned};
use std::fs::{self, OpenOptions};
use std::io::{self, Write};
use std::path::Path;
use tempfile::NamedTempFile;

pub fn load<T: DeserializeOwned>(path: &Path) -> Result<Option<T>, ()> {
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
        Err(_) => return Err(()),
    };
    let metadata = file.metadata().map_err(|_| ())?;
    if !metadata.is_file() {
        return Err(());
    }
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        if metadata.permissions().mode() & 0o7777 != 0o600 {
            return Err(());
        }
    }
    serde_json::from_reader(file).map(Some).map_err(|_| ())
}

pub fn save<T: Serialize>(path: &Path, value: &T) -> Result<(), ()> {
    let directory = path.parent().ok_or(())?;
    fs::create_dir_all(directory).map_err(|_| ())?;
    let mut file = NamedTempFile::new_in(directory).map_err(|_| ())?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        file.as_file()
            .set_permissions(fs::Permissions::from_mode(0o600))
            .map_err(|_| ())?;
    }
    serde_json::to_writer(file.as_file_mut(), value).map_err(|_| ())?;
    file.flush().map_err(|_| ())?;
    file.as_file().sync_all().map_err(|_| ())?;
    file.persist(path).map_err(|_| ())?;
    Ok(())
}

pub fn clear(path: &Path) -> Result<(), ()> {
    match fs::remove_file(path) {
        Ok(()) => Ok(()),
        Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(()),
        Err(_) => Err(()),
    }
}
