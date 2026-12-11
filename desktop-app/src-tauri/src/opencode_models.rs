use std::process::Command;
use std::sync::Mutex;

#[derive(Default)]
pub struct OpencodeModels {
    cached: Mutex<Option<Vec<String>>>,
}

impl OpencodeModels {
    pub fn list(&self) -> Result<Vec<String>, String> {
        self.list_with(Self::load)
    }

    fn list_with(
        &self,
        load: impl FnOnce() -> Result<Vec<String>, String>,
    ) -> Result<Vec<String>, String> {
        let mut cached = self
            .cached
            .lock()
            .map_err(|_| "OpenCode model cache is unavailable.".to_string())?;

        if let Some(models) = cached.as_ref() {
            return Ok(models.clone());
        }

        let models = load()?;
        if !models.is_empty() {
            *cached = Some(models.clone());
        }

        Ok(models)
    }

    fn load() -> Result<Vec<String>, String> {
        let output = opencode_command()
            .output()
            .map_err(|err| format!("Could not run opencode models: {err}"))?;

        if !output.status.success() {
            let stderr = String::from_utf8_lossy(&output.stderr);
            return Err(format!(
                "opencode models failed ({}): {}",
                output.status,
                stderr.trim()
            ));
        }

        let stdout = String::from_utf8_lossy(&output.stdout);
        let models = stdout
            .lines()
            .map(str::trim)
            .filter(|line| !line.is_empty())
            .map(str::to_owned)
            .collect();

        Ok(models)
    }
}

fn opencode_command() -> Command {
    let mut command = Command::new("opencode");
    command.arg("models");
    command
}

#[cfg(test)]
mod tests {
    use super::OpencodeModels;
    use std::cell::Cell;

    #[test]
    fn caches_non_empty_results() {
        let cache = OpencodeModels::default();
        let calls = Cell::new(0);
        let load = || {
            calls.set(calls.get() + 1);
            Ok(vec!["fixture/model".to_string()])
        };

        assert_eq!(cache.list_with(load).unwrap(), vec!["fixture/model"]);
        assert_eq!(cache.list_with(load).unwrap(), vec!["fixture/model"]);
        assert_eq!(calls.get(), 1);
    }

    #[test]
    fn retries_after_errors_and_empty_results() {
        let cache = OpencodeModels::default();

        assert!(
            cache
                .list_with(|| Err("lookup failed".to_string()))
                .is_err()
        );
        assert!(cache.list_with(|| Ok(Vec::new())).unwrap().is_empty());
        assert_eq!(
            cache
                .list_with(|| Ok(vec!["fixture/model".to_string()]))
                .unwrap(),
            vec!["fixture/model"],
        );
    }
}
