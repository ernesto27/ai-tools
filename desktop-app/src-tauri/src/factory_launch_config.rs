use std::io::Write;

use serde::Deserialize;
use serde_json::{Map, Value};
use tempfile::NamedTempFile;

#[derive(Deserialize)]
#[serde(tag = "source", rename_all = "camelCase")]
pub enum LaunchConfiguration {
    Repository { config: Value },
    Global { id: String, inputs: Option<Value> },
}

pub enum LaunchMode {
    Run,
    Continue,
    Resume,
}

fn section<'a>(
    parent: &'a mut Map<String, Value>,
    name: &str,
) -> Result<&'a mut Map<String, Value>, String> {
    parent
        .entry(name.to_owned())
        .or_insert_with(|| Value::Object(Map::new()))
        .as_object_mut()
        .ok_or_else(|| format!("{name} must be a JSON object."))
}

pub fn snapshot(
    mut config: Value,
    inputs: Option<Value>,
    branch: &str,
    mode: LaunchMode,
) -> Result<NamedTempFile, String> {
    let root = config
        .as_object_mut()
        .ok_or("Factory configuration must be a JSON object.")?;
    let overrides = match (&mode, inputs) {
        (LaunchMode::Resume, None) => None,
        (LaunchMode::Run | LaunchMode::Continue, Some(Value::Object(values))) => Some(values),
        _ => return Err("Invalid factory launch inputs.".into()),
    };
    if let Some(values) = &overrides {
        for key in ["taskFolder", "jiraUrl", "trelloUrl"] {
            match values.get(key) {
                Some(Value::String(value)) if !value.trim().is_empty() => {
                    root.insert(key.into(), Value::String(value.clone()));
                }
                Some(Value::String(_)) | None => {
                    root.remove(key);
                }
                _ => return Err(format!("Invalid {key} input.")),
            }
        }
    }
    let sandbox = section(root, "agentSandbox")?;
    if let Some(values) = &overrides {
        let run = section(sandbox, "run")?;
        match values.get("task") {
            Some(Value::String(task)) if !task.trim().is_empty() => {
                run.insert("query".into(), Value::String(task.clone()));
            }
            Some(Value::String(_)) | None => {
                run.remove("query");
            }
            _ => return Err("Invalid task input.".into()),
        }
        match values.get("file") {
            Some(Value::Array(files)) if files.iter().all(Value::is_string) => {
                if files.is_empty() {
                    run.remove("filePrompt");
                } else {
                    run.insert("filePrompt".into(), Value::Array(files.clone()));
                }
            }
            None => {
                run.remove("filePrompt");
            }
            _ => return Err("Invalid task file input.".into()),
        }
        if matches!(mode, LaunchMode::Run) {
            run.remove("branch");
        }
    }
    if matches!(mode, LaunchMode::Run) {
        sandbox.insert("branch".into(), Value::String(branch.into()));
    } else {
        section(sandbox, "resume")?.insert("branch".into(), Value::String(branch.into()));
    }
    let mut file = tempfile::Builder::new()
        .prefix("soft-factory-")
        .suffix(".json")
        .tempfile()
        .map_err(|error| format!("Could not create launch configuration: {error}"))?;
    serde_json::to_writer_pretty(file.as_file_mut(), &config).map_err(|error| error.to_string())?;
    file.as_file_mut()
        .write_all(b"\n")
        .map_err(|error| error.to_string())?;
    Ok(file)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;
    use std::fs;

    fn read(file: &NamedTempFile) -> Value {
        serde_json::from_slice(&fs::read(file.path()).unwrap()).unwrap()
    }

    #[test]
    fn snapshots_from_one_profile_keep_independent_tasks_and_branches() {
        let saved = json!({
            "agentSandbox": {"agent": "codex", "run": {"reviewers": ["alice"], "branch": "old"}},
            "stages": {"codeReview": {"effort": "high"}},
            "jiraUrl": "https://jira.example/OLD-1",
            "unknown": {"keep": true}
        });
        let (run, continued) = std::thread::scope(|scope| {
            let run = scope.spawn(|| snapshot(
                saved.clone(),
                Some(json!({"task": "one", "file": [], "reviewers": ["bob"], "unknown": "ignored"})),
                "feature/one",
                LaunchMode::Run,
            ).unwrap());
            let continued = snapshot(
                saved.clone(),
                Some(json!({"task": "", "file": ["task.txt"]})),
                "feature/two",
                LaunchMode::Continue,
            )
            .unwrap();
            (run.join().unwrap(), continued)
        });
        let resumed = snapshot(saved.clone(), None, "feature/two", LaunchMode::Resume).unwrap();
        let run_config = read(&run);
        assert_eq!(run_config["agentSandbox"]["branch"], "feature/one");
        assert_eq!(run_config["agentSandbox"]["run"]["query"], "one");
        assert!(run_config.pointer("/agentSandbox/run/branch").is_none());
        assert!(run_config.get("jiraUrl").is_none());
        assert_eq!(
            run_config["agentSandbox"]["run"]["reviewers"],
            json!(["alice"])
        );
        assert_eq!(run_config["unknown"], saved["unknown"]);
        assert_eq!(run_config["stages"], saved["stages"]);
        let continue_config = read(&continued);
        assert_eq!(
            continue_config["agentSandbox"]["resume"]["branch"],
            "feature/two"
        );
        assert_eq!(
            continue_config["agentSandbox"]["run"]["filePrompt"],
            json!(["task.txt"])
        );
        let mut expected_resume = saved.clone();
        expected_resume["agentSandbox"]["resume"] = json!({"branch": "feature/two"});
        assert_eq!(read(&resumed), expected_resume);
        let path = run.path().to_owned();
        assert_ne!(path, continued.path());
        drop(run);
        assert!(!path.exists());
        assert!(continued.path().exists());
    }

    #[test]
    fn invalid_config_or_run_input_cannot_create_a_snapshot() {
        assert!(snapshot(json!([]), None, "main", LaunchMode::Resume).is_err());
        assert!(
            snapshot(
                json!({"agentSandbox": []}),
                None,
                "main",
                LaunchMode::Resume
            )
            .is_err()
        );
        assert!(
            snapshot(
                json!({}),
                Some(json!({"file": [1]})),
                "main",
                LaunchMode::Run
            )
            .is_err()
        );
        assert!(snapshot(json!({}), None, "main", LaunchMode::Continue).is_err());
        assert!(snapshot(json!({}), Some(json!({})), "main", LaunchMode::Resume).is_err());
    }
}
