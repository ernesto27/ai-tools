use std::path::PathBuf;
use std::process::{Command, Stdio};

#[derive(serde::Serialize, serde::Deserialize)]
pub struct Requirement {
    pub name: String,
    pub installed: bool,
}

#[derive(Debug, serde::Serialize, serde::Deserialize)]
pub struct Worktree {
    pub branch: String,
    pub path: String,
}

#[derive(Debug, serde::Serialize)]
#[serde(untagged)]
pub enum WorktreeDeleteError {
    Dirty {
        #[serde(rename = "dirtyWorktreeError")]
        dirty_worktree_error: String,
    },
    Other(String),
}

fn classify_worktree_delete_error(message: String, force: bool) -> WorktreeDeleteError {
    const DIRTY_WORKTREE_DIAGNOSTIC: &str =
        " has uncommitted changes; pass --force to delete it anyway";

    if !force
        && message
            .lines()
            .any(|line| line.trim_end().ends_with(DIRTY_WORKTREE_DIAGNOSTIC))
    {
        WorktreeDeleteError::Dirty {
            dirty_worktree_error: message,
        }
    } else {
        WorktreeDeleteError::Other(message)
    }
}

#[derive(Debug, PartialEq, Eq, serde::Serialize)]
#[serde(tag = "kind", rename_all = "camelCase")]
pub enum CreatePullRequestOutcome {
    Published { url: String },
    NoChanges,
}

pub struct AgentSandboxRun {
    repository: PathBuf,
}

impl AgentSandboxRun {
    pub fn new(repository: impl Into<PathBuf>) -> Self {
        Self {
            repository: repository.into(),
        }
    }

    pub fn help() -> Result<String, String> {
        let mut command = Self::command();
        command.arg("-h");

        let stdout = Self::output(command)?;
        Ok(String::from_utf8_lossy(&stdout).into_owned())
    }

    pub fn check_requirements() -> Result<Vec<Requirement>, String> {
        let mut command = Self::command();
        command.args(["doctor", "--json"]);

        let stdout = Self::output(command)?;
        serde_json::from_slice(&stdout).map_err(|error| error.to_string())
    }

    pub fn list_branches(&self) -> Result<Vec<Worktree>, String> {
        let mut command = Self::command();
        command.current_dir(&self.repository);
        command.args(["worktree-list", "--project", "--json", "--repo"]);
        command.arg(&self.repository);

        parse_worktrees(&Self::output(command)?)
    }

    pub fn delete_worktree(&self, branch: &str, force: bool) -> Result<(), WorktreeDeleteError> {
        Self::output(self.worktree_delete_command(branch, force))
            .map(|_| ())
            .map_err(|message| classify_worktree_delete_error(message, force))
    }

    fn worktree_delete_command(&self, branch: &str, force: bool) -> Command {
        let mut command = Self::command();
        command.current_dir(&self.repository);
        command.args(["worktree-delete", "-b", branch]);
        if force {
            command.arg("--force");
        }
        command
    }

    pub fn create_pull_request(&self, branch: &str) -> Result<CreatePullRequestOutcome, String> {
        let stdout = Self::output(self.create_pull_request_command(branch))?;
        parse_create_pull_request_output(&String::from_utf8_lossy(&stdout))
    }

    fn create_pull_request_command(&self, branch: &str) -> Command {
        let mut command = Self::command();
        command.current_dir(&self.repository);
        command.args(["create-pr", "--repo"]);
        command.arg(&self.repository);
        command.arg(format!("--branch={branch}"));
        command.stdin(Stdio::null());
        command.env("GIT_TERMINAL_PROMPT", "0");
        command
    }

    pub fn check_bin() -> bool {
        Self::command()
            .arg("-h")
            .output()
            .map(|output| output.status.success())
            .unwrap_or(false)
    }

    pub fn check_and_update() {
        let Ok(output) = Self::command()
            .arg("version-check")
            .stdin(Stdio::null())
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .output()
        else {
            return;
        };

        if !output.status.success() {
            return;
        }

        let newer = serde_json::from_slice::<serde_json::Value>(&output.stdout)
            .ok()
            .and_then(|value| value.get("newer").and_then(|newer| newer.as_bool()));
        if newer != Some(true) {
            return;
        }

        let _ = Self::command()
            .arg("update")
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status();
    }

    pub fn install_bin() -> Result<(), String> {
        let output = Command::new("bash")
            .args([
                "-o",
                "pipefail",
                "-c",
                "curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/agent-sandbox/install.sh | bash",
            ])
            .output()
            .map_err(|error| format!("Could not start installer: {error}"))?;

        if !output.status.success() {
            return Err(format!(
                "agent-sandbox installation failed: {}",
                String::from_utf8_lossy(&output.stderr)
            ));
        }

        Ok(())
    }

    fn command() -> Command {
        Command::new("agent-sandbox")
    }

    fn output(mut command: Command) -> Result<Vec<u8>, String> {
        let output = command
            .output()
            .map_err(|error| format!("could not run agent-sandbox: {error}"))?;

        if !output.status.success() {
            return Err(String::from_utf8_lossy(&output.stderr).into_owned());
        }

        Ok(output.stdout)
    }
}

fn parse_create_pull_request_output(output: &str) -> Result<CreatePullRequestOutcome, String> {
    const URL_PREFIXES: &[&str] = &[
        "Pull request ready for review: ",
        "Existing pull request: ",
        "Existing pull request (draft): ",
    ];

    for line in output.lines().rev().map(str::trim_end) {
        if let Some(url) = URL_PREFIXES
            .iter()
            .find_map(|prefix| line.strip_prefix(prefix))
        {
            return Ok(CreatePullRequestOutcome::Published {
                url: url.to_owned(),
            });
        }
        if line.starts_with("No changes to review against ")
            && line.ends_with(". Skipping pull request creation.")
        {
            return Ok(CreatePullRequestOutcome::NoChanges);
        }
    }

    Err("agent-sandbox did not return a recognized pull request result.".to_owned())
}

fn parse_worktrees(bytes: &[u8]) -> Result<Vec<Worktree>, String> {
    let worktrees: Option<Vec<Worktree>> =
        serde_json::from_slice(bytes).map_err(|error| error.to_string())?;
    Ok(worktrees.unwrap_or_default())
}

#[cfg(test)]
mod worktree_tests {
    use super::{AgentSandboxRun, classify_worktree_delete_error, parse_worktrees};

    #[test]
    fn adds_force_only_for_the_explicit_retry() {
        use std::ffi::OsStr;
        use std::path::Path;

        let runner = AgentSandboxRun::new("repo with spaces");
        let branch = "feature/árbol";
        for force in [false, true] {
            let command = runner.worktree_delete_command(branch, force);
            let mut expected = vec!["worktree-delete", "-b", branch];
            if force {
                expected.push("--force");
            }
            assert_eq!(command.get_program(), OsStr::new("agent-sandbox"));
            assert_eq!(
                command.get_current_dir(),
                Some(Path::new("repo with spaces"))
            );
            assert!(command.get_args().eq(expected.into_iter().map(OsStr::new)));
        }
    }

    #[test]
    fn only_tags_the_dirty_worktree_refusal_from_a_normal_delete() {
        let dirty = concat!(
            "Error: The operation failed.\r\n\r\nCause:\r\n",
            "/tmp/árbol with spaces has uncommitted changes; pass --force to delete it anyway \t\r\n",
        );

        let ipc_error = |message: &str, force| {
            serde_json::to_value(classify_worktree_delete_error(message.to_owned(), force)).unwrap()
        };

        assert_eq!(
            ipc_error(dirty, false),
            serde_json::json!({ "dirtyWorktreeError": dirty })
        );
        assert_eq!(ipc_error(dirty, true), serde_json::json!(dirty));

        for message in [
            "git worktree remove: worktree is locked",
            "could not run agent-sandbox: executable missing",
            "uncommitted changes",
            "try --force",
        ] {
            assert_eq!(ipc_error(message, false), serde_json::json!(message));
        }
    }

    #[test]
    fn preserves_exact_branches_and_paths() {
        let entries = parse_worktrees(
            r#"[{"branch":"feature/a","path":"/tmp/project space/árbol"},{"branch":"other","path":"/tmp/other"}]"#.as_bytes(),
        )
        .unwrap();
        assert_eq!(entries.len(), 2);
        assert_eq!(entries[0].branch, "feature/a");
        assert_eq!(entries[0].path, "/tmp/project space/árbol");
        let value = serde_json::to_value(&entries).unwrap();
        assert_eq!(value[1]["branch"], "other");
        assert_eq!(value[1]["path"], "/tmp/other");
    }

    #[test]
    fn supports_empty_output() {
        assert!(parse_worktrees(b"null").unwrap().is_empty());
        assert!(parse_worktrees(b"[]").unwrap().is_empty());
    }

    #[test]
    fn rejects_malformed_or_wrongly_typed_output() {
        for bytes in [
            &b"invalid"[..],
            &br#"{}"#[..],
            &br#"[{"path":"/tmp/no-branch"}]"#[..],
            &br#"[{"branch":"missing-path"}]"#[..],
            &br#"[{"branch":"null-path","path":null}]"#[..],
            &br#"[{"branch":"a","path":42}]"#[..],
        ] {
            assert!(parse_worktrees(bytes).is_err());
        }
    }
}

#[cfg(test)]
mod create_pull_request_tests {
    use std::ffi::OsStr;
    use std::path::Path;

    use super::{AgentSandboxRun, CreatePullRequestOutcome, parse_create_pull_request_output};

    #[test]
    fn passes_repository_and_branch_as_literal_arguments() {
        let runner = AgentSandboxRun::new("/tmp/repo with spaces");
        let command = runner.create_pull_request_command("feature/árbol");
        assert_eq!(command.get_program(), OsStr::new("agent-sandbox"));
        assert_eq!(
            command.get_current_dir(),
            Some(Path::new("/tmp/repo with spaces"))
        );
        assert!(
            command.get_args().eq([
                "create-pr",
                "--repo",
                "/tmp/repo with spaces",
                "--branch=feature/árbol",
            ]
            .into_iter()
            .map(OsStr::new))
        );
    }

    #[test]
    fn reads_created_and_existing_links_after_git_output() {
        let url = "https://github.com/owner/repo/pull/42";
        for prefix in [
            "Pull request ready for review: ",
            "Existing pull request: ",
            "Existing pull request (draft): ",
        ] {
            let output = format!("Git progress\r\n{prefix}{url}\t\r\n");
            assert_eq!(
                parse_create_pull_request_output(&output),
                Ok(CreatePullRequestOutcome::Published {
                    url: url.to_owned()
                }),
            );
        }
    }

    #[test]
    fn distinguishes_no_changes_from_unrecognized_output() {
        assert_eq!(
            parse_create_pull_request_output(
                "No changes to review against main. Skipping pull request creation.\n"
            ),
            Ok(CreatePullRequestOutcome::NoChanges),
        );
        for output in [
            "",
            "https://github.com/owner/repo/pull/42\n",
            "Git progress\n",
        ] {
            assert!(parse_create_pull_request_output(output).is_err());
        }
    }

    #[test]
    fn serializes_the_frontend_result_contract() {
        assert_eq!(
            serde_json::to_value(CreatePullRequestOutcome::NoChanges).unwrap(),
            serde_json::json!({ "kind": "noChanges" }),
        );
        assert_eq!(
            serde_json::to_value(CreatePullRequestOutcome::Published {
                url: "https://github.com/owner/repo/pull/42".to_owned(),
            })
            .unwrap(),
            serde_json::json!({
                "kind": "published",
                "url": "https://github.com/owner/repo/pull/42",
            }),
        );
    }
}
