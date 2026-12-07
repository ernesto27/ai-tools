use std::io::Read;
use std::process::{Command, Output, Stdio};
use std::sync::Mutex;
use std::thread::{self, JoinHandle};
use std::time::{Duration, Instant};

const LIST_TIMEOUT: Duration = Duration::from_secs(10);
const POLL_INTERVAL: Duration = Duration::from_millis(25);

#[derive(Default)]
pub struct PiModels {
    cached: Mutex<Option<Vec<String>>>,
}

impl PiModels {
    pub fn list(&self) -> Result<Vec<String>, String> {
        self.list_with(|| load_models(pi_command(), LIST_TIMEOUT))
    }

    fn list_with(
        &self,
        load: impl FnOnce() -> Result<Vec<String>, String>,
    ) -> Result<Vec<String>, String> {
        // Holding the lock while loading makes concurrent fields share one Pi run.
        let mut cached = self
            .cached
            .lock()
            .map_err(|_| "Pi model cache is unavailable.".to_string())?;
        if let Some(models) = cached.as_ref() {
            return Ok(models.clone());
        }
        let models = load()?;
        if !models.is_empty() {
            *cached = Some(models.clone());
        }
        Ok(models)
    }
}

fn pi_command() -> Command {
    let mut command = Command::new("pi");
    command.arg("--list-models");
    command
}

fn load_models(command: Command, timeout: Duration) -> Result<Vec<String>, String> {
    let output = run_with_timeout(command, timeout)?;
    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        return Err(format!(
            "pi --list-models failed ({}): {}",
            output.status,
            stderr.trim()
        ));
    }
    Ok(parse_models(&output.stdout))
}

fn run_with_timeout(mut command: Command, timeout: Duration) -> Result<Output, String> {
    let mut child = command
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|err| format!("Could not run pi --list-models: {err}"))?;
    let stdout = read_in_background(child.stdout.take());
    let stderr = read_in_background(child.stderr.take());
    let deadline = Instant::now() + timeout;
    loop {
        match child.try_wait() {
            Ok(Some(status)) => {
                return Ok(Output {
                    status,
                    stdout: collect(stdout),
                    stderr: collect(stderr),
                });
            }
            Ok(None) if Instant::now() >= deadline => {
                let _ = child.kill();
                let _ = child.wait();
                return Err(format!(
                    "pi --list-models did not finish within {timeout:?}."
                ));
            }
            Ok(None) => thread::sleep(POLL_INTERVAL),
            Err(err) => {
                let _ = child.kill();
                let _ = child.wait();
                return Err(format!("Could not wait for pi --list-models: {err}"));
            }
        }
    }
}

fn read_in_background<R: Read + Send + 'static>(pipe: Option<R>) -> JoinHandle<Vec<u8>> {
    thread::spawn(move || {
        let mut bytes = Vec::new();
        if let Some(mut pipe) = pipe {
            let _ = pipe.read_to_end(&mut bytes);
        }
        bytes
    })
}

fn collect(reader: JoinHandle<Vec<u8>>) -> Vec<u8> {
    reader.join().unwrap_or_default()
}

fn parse_models(stdout: &[u8]) -> Vec<String> {
    let text = String::from_utf8_lossy(stdout);
    let mut lines = text.lines();
    let has_header = lines.by_ref().any(|line| {
        let mut columns = line.split_whitespace();
        columns.next() == Some("provider") && columns.next() == Some("model")
    });
    if !has_header {
        return Vec::new();
    }
    lines
        .filter_map(|line| {
            let mut columns = line.split_whitespace();
            Some(format!("{}/{}", columns.next()?, columns.next()?))
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::cell::Cell;

    const TABLE: &[u8] =
        b"provider    model                       context  max-out  thinking  images\n\
anthropic   claude-opus-5-5             1M       128K     yes       yes   \n\
openrouter  anthropic/claude-opus-4-8   1M       128K     yes       yes   \n\
\n";

    #[test]
    fn parses_provider_and_model_columns_in_order() {
        assert_eq!(
            parse_models(TABLE),
            vec![
                "anthropic/claude-opus-5-5",
                "openrouter/anthropic/claude-opus-4-8"
            ]
        );
    }

    #[test]
    fn returns_no_models_without_a_header() {
        let output =
            b"No models available. Use /login to log into a provider.\n  docs/providers.md\n";
        assert!(parse_models(output).is_empty());
        assert!(parse_models(b"").is_empty());
    }

    #[test]
    fn ignores_lines_before_the_header() {
        let mut output = b"Warning: catalog refreshed\n".to_vec();
        output.extend_from_slice(TABLE);
        assert_eq!(parse_models(&output).len(), 2);
    }

    #[test]
    fn caches_non_empty_results() {
        let models = PiModels::default();
        let calls = Cell::new(0);
        let load = || {
            calls.set(calls.get() + 1);
            Ok(vec!["anthropic/claude-opus-5-5".to_string()])
        };
        assert_eq!(
            models.list_with(load).unwrap(),
            vec!["anthropic/claude-opus-5-5"]
        );
        assert_eq!(
            models.list_with(load).unwrap(),
            vec!["anthropic/claude-opus-5-5"]
        );
        assert_eq!(calls.get(), 1);
    }

    #[test]
    fn retries_after_errors_and_empty_results() {
        let models = PiModels::default();
        assert!(models.list_with(|| Err("boom".to_string())).is_err());
        assert!(models.list_with(|| Ok(Vec::new())).unwrap().is_empty());
        let loaded = models.list_with(|| Ok(vec!["fixture/model".to_string()]));
        assert_eq!(loaded.unwrap(), vec!["fixture/model"]);
    }

    #[cfg(unix)]
    fn shell(script: &str) -> Command {
        let mut command = Command::new("sh");
        command.args(["-c", script]);
        command
    }

    #[cfg(unix)]
    #[test]
    fn loads_models_from_a_successful_process() {
        let script = "printf 'provider model context\\nfixture vendor/one 128K\\n'";
        let models = load_models(shell(script), Duration::from_secs(5)).unwrap();
        assert_eq!(models, vec!["fixture/vendor/one"]);
    }

    #[cfg(unix)]
    #[test]
    fn reports_non_zero_exit_with_stderr() {
        let error =
            load_models(shell("echo bad auth >&2; exit 3"), Duration::from_secs(5)).unwrap_err();
        assert!(error.starts_with("pi --list-models failed ("), "{error}");
        assert!(error.ends_with("bad auth"), "{error}");
    }

    #[test]
    fn reports_a_missing_program() {
        let command = Command::new("pi-models-test-missing-binary");
        let error = load_models(command, Duration::from_secs(5)).unwrap_err();
        assert!(
            error.starts_with("Could not run pi --list-models:"),
            "{error}"
        );
    }

    #[cfg(unix)]
    #[test]
    fn kills_a_process_that_exceeds_the_timeout() {
        let started = Instant::now();
        let error = load_models(shell("sleep 5"), Duration::from_millis(200)).unwrap_err();
        assert_eq!(error, "pi --list-models did not finish within 200ms.");
        assert!(started.elapsed() < Duration::from_secs(3));
    }
}
