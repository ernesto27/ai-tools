use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};

use crate::factory_processes::{CliActiveAudit, CliActiveRun};
use crate::github_issue_token::GitHubIssueToken;
use crate::jira_credentials::JiraCredentials;
use crate::trello_credentials::TrelloCredentials;

#[derive(serde::Deserialize)]
#[serde(rename_all = "camelCase")]
pub enum FactoryRunMode {
    Run,
    Continue,
}

pub struct FactoryRun {
    repository: PathBuf,
}

#[derive(Debug, serde::Deserialize, serde::Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ScheduledTask {
    pub name: String,
    file_prompt: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    cron: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub config_path: Option<PathBuf>,
    #[serde(skip_deserializing, skip_serializing_if = "Option::is_none")]
    pub profile_id: Option<String>,
}

pub enum ScheduledConfig<'a> {
    Keep,
    Default,
    Profile(&'a Path),
}

pub enum FactoryTaskSource<'a> {
    Jira {
        url: &'a str,
        credentials: Option<&'a JiraCredentials>,
    },
    Trello {
        url: &'a str,
        credentials: &'a TrelloCredentials,
    },
    GitHubIssue {
        url: &'a str,
        token: Option<&'a GitHubIssueToken>,
    },
}

impl FactoryRun {
    pub fn new(repository: impl Into<PathBuf>) -> Self {
        Self {
            repository: repository.into(),
        }
    }

    pub fn start_detached(
        &self,
        mode: FactoryRunMode,
        source: Option<FactoryTaskSource<'_>>,
        image_paths: &[String],
        config_path: Option<&Path>,
        no_verification: bool,
    ) -> Result<(), String> {
        let mut command = Self::detached(self.tracked_command(
            mode,
            source,
            image_paths,
            config_path,
            no_verification,
        ));
        Self::cli_output(&mut command, "start software-factory").map(|_| ())
    }

    fn tracked_command(
        &self,
        mode: FactoryRunMode,
        source: Option<FactoryTaskSource<'_>>,
        image_paths: &[String],
        config_path: Option<&Path>,
        no_verification: bool,
    ) -> Command {
        let mut command = self.command();
        if matches!(mode, FactoryRunMode::Continue) {
            command.arg("continue");
        }
        if no_verification {
            command.arg("--no-verification");
        }
        Self::add_config_path(&mut command, config_path);
        match source {
            Some(FactoryTaskSource::Jira { url, credentials }) => {
                Self::add_jira(&mut command, Some(url));
                if let Some(saved) = credentials.filter(|saved| saved.matches_issue_site(url)) {
                    saved.apply_to(&mut command);
                }
            }
            Some(FactoryTaskSource::Trello { url, credentials }) => {
                command.arg("--trello").arg(url);
                credentials.apply_to(&mut command);
            }
            Some(FactoryTaskSource::GitHubIssue { url, token }) => {
                command.arg("--github-issue").arg(url);
                if let Some(token) = token {
                    token.apply_to(&mut command);
                }
            }
            None => {}
        }
        for path in image_paths {
            command.arg("--image").arg(path);
        }
        command
    }

    pub fn resume_detached(
        &self,
        directory: &Path,
        config_path: Option<&Path>,
    ) -> Result<(), String> {
        let mut command = Self::detached(self.resume_command(directory, config_path));
        Self::cli_output(&mut command, "resume software-factory").map(|_| ())
    }

    fn resume_command(&self, directory: &Path, config_path: Option<&Path>) -> Command {
        let mut command = self.command();
        command.arg("resume").arg(directory);
        Self::add_config_path(&mut command, config_path);
        command
    }

    fn add_config_path(command: &mut Command, config_path: Option<&Path>) {
        if let Some(path) = config_path {
            command.arg("--config").arg(path);
        }
    }

    pub fn start_audit_detached(&self, log_path: &str) -> Result<(), String> {
        Self::cli_output(&mut self.audit_command(log_path), "start audit").map(|_| ())
    }

    /// Waits for the workflow to exit, up to the CLI's 60 second limit.
    pub fn stop(&self, branch: &str) -> Result<(), String> {
        Self::cli_output(&mut self.stop_command(branch), "stop run").map(|_| ())
    }

    /// Waits for the audit to exit, up to the CLI's 60 second limit.
    pub fn stop_audit(&self, log_path: &str) -> Result<(), String> {
        Self::cli_output(&mut self.audit_stop_command(log_path), "stop audit").map(|_| ())
    }

    pub fn list_active() -> Result<Vec<CliActiveRun>, String> {
        let stdout = Self::cli_output(
            Self::bin_command().args(["ps", "--json"]),
            "list active runs",
        )?;
        serde_json::from_slice(&stdout)
            .map_err(|error| format!("Could not parse active runs: {error}"))
    }

    pub fn list_active_audits() -> Result<Vec<CliActiveAudit>, String> {
        let stdout = Self::cli_output(
            Self::bin_command().args(["audit", "ps", "--json"]),
            "list active audits",
        )?;
        serde_json::from_slice(&stdout)
            .map_err(|error| format!("Could not parse active audits: {error}"))
    }

    fn detached(mut command: Command) -> Command {
        command.arg("--detach");
        command
    }

    fn audit_command(&self, log_path: &str) -> Command {
        let mut command = self.command();
        command.args(["audit", "--log", log_path, "--detach"]);
        command
    }

    fn stop_command(&self, branch: &str) -> Command {
        let mut command = self.command();
        command
            .args(["stop", "--project"])
            .arg(&self.repository)
            .args(["--branch", branch, "--wait"]);
        command
    }

    fn audit_stop_command(&self, log_path: &str) -> Command {
        let mut command = self.command();
        command.args(["audit", "stop", "--log", log_path, "--wait"]);
        command
    }

    pub fn check_bin() -> bool {
        Self::bin_command()
            .arg("-h")
            .output()
            .map(|output| output.status.success())
            .unwrap_or(false)
    }

    pub fn check_and_update() {
        let Ok(output) = Self::bin_command()
            .arg("check-version")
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

        let _ = Self::bin_command()
            .arg("update")
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status();
    }

    pub fn scheduled_task_create(
        &self,
        name: &str,
        file: &str,
        cron: &str,
        config_path: Option<&Path>,
    ) -> Result<(), String> {
        let config = config_path.map_or(ScheduledConfig::Keep, ScheduledConfig::Profile);
        self.run_scheduled_task("create", name, Some(file), Some(cron), config)
    }

    pub fn scheduled_task_edit(
        &self,
        name: &str,
        file: &str,
        cron: Option<&str>,
        config: ScheduledConfig<'_>,
    ) -> Result<(), String> {
        self.run_scheduled_task("edit", name, Some(file), cron, config)
    }

    pub fn scheduled_task_delete(&self, name: &str) -> Result<(), String> {
        self.run_scheduled_task("delete", name, None, None, ScheduledConfig::Keep)
    }

    pub fn scheduled_task_list(&self) -> Result<Vec<ScheduledTask>, String> {
        let mut command = Self::bin_command();
        command
            .args(["scheduled-task", "list", "--path"])
            .arg(&self.repository);
        let stdout = Self::cli_output(&mut command, "list schedules")?;

        serde_json::from_slice(&stdout)
            .map_err(|error| format!("Could not parse scheduled tasks: {error}"))
    }

    fn run_scheduled_task(
        &self,
        action: &str,
        name: &str,
        file: Option<&str>,
        cron: Option<&str>,
        config: ScheduledConfig<'_>,
    ) -> Result<(), String> {
        let mut command = self.scheduled_task_command(action, name, file, cron, config);
        Self::cli_output(&mut command, &format!("{action} schedule")).map(|_| ())
    }

    fn cli_output(command: &mut Command, operation: &str) -> Result<Vec<u8>, String> {
        let output = command
            .stdin(Stdio::null())
            .output()
            .map_err(|error| format!("Could not start software-factory: {error}"))?;

        if output.status.success() {
            return Ok(output.stdout);
        }

        let stderr = String::from_utf8_lossy(&output.stderr);
        Err(format!(
            "Could not {operation} ({}): {}",
            output.status,
            stderr.trim()
        ))
    }

    fn scheduled_task_command(
        &self,
        action: &str,
        name: &str,
        file: Option<&str>,
        cron: Option<&str>,
        config: ScheduledConfig<'_>,
    ) -> Command {
        let mut command = self.command();
        // Go uses PWD when it resolves to the working directory. Keep the saved
        // repository path as the registry key even when it contains a symlink.
        command
            .env("PWD", &self.repository)
            .args(["scheduled-task", action, "--name", name]);
        if let Some(file) = file {
            command.args(["--file", file]);
        }
        if let Some(cron) = cron {
            command.args(["--cron", cron]);
        }
        match config {
            ScheduledConfig::Keep => {}
            ScheduledConfig::Default => {
                command.arg("--default-config");
            }
            ScheduledConfig::Profile(path) => Self::add_config_path(&mut command, Some(path)),
        }
        command
    }

    pub fn install_bin() -> Result<(), String> {
        let output = Command::new("bash")
            .args([
                "-o",
                "pipefail",
                "-c",
                "curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/install.sh | bash",
            ])
            .output()
            .map_err(|error| format!("Could not start installer: {error}"))?;

        if !output.status.success() {
            return Err(format!(
                "software-factory installation failed: {}",
                String::from_utf8_lossy(&output.stderr)
            ));
        }

        Ok(())
    }

    fn bin_command() -> Command {
        Command::new("software-factory")
    }

    fn command(&self) -> Command {
        let mut command = Self::bin_command();
        command.current_dir(&self.repository);
        command
    }

    fn add_jira(command: &mut Command, jira_url: Option<&str>) {
        if let Some(url) = jira_url.map(str::trim).filter(|url| !url.is_empty()) {
            command.arg("--jira").arg(url);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::ffi::OsStr;

    #[test]
    fn runs_cli_from_selected_repository() {
        let repository = tempfile::tempdir().unwrap();
        let command = FactoryRun::new(repository.path()).command();

        assert_eq!(command.get_program(), OsStr::new("software-factory"));
        assert_eq!(command.get_current_dir(), Some(repository.path()));
        assert_eq!(command.get_args().count(), 0);
    }

    #[test]
    fn builds_run_and_continue_args_with_optional_images() {
        let repository = tempfile::tempdir().unwrap();
        let factory = FactoryRun::new(repository.path());
        let images = [
            String::from("/tmp/design review.png"),
            String::from("/tmp/a,b.jpg"),
        ];
        let jira_url = "https://jira.example/ABC-1";

        let run = factory.tracked_command(FactoryRunMode::Run, None, &images, None, true);
        assert_eq!(run.get_current_dir(), Some(repository.path()));
        assert_eq!(
            run.get_args().collect::<Vec<_>>(),
            [
                "--no-verification",
                "--image",
                "/tmp/design review.png",
                "--image",
                "/tmp/a,b.jpg"
            ]
        );

        let continuing = factory.tracked_command(
            FactoryRunMode::Continue,
            Some(FactoryTaskSource::Jira {
                url: jira_url,
                credentials: None,
            }),
            &images,
            None,
            true,
        );
        assert_eq!(
            continuing.get_args().collect::<Vec<_>>(),
            [
                "continue",
                "--no-verification",
                "--jira",
                jira_url,
                "--image",
                "/tmp/design review.png",
                "--image",
                "/tmp/a,b.jpg"
            ]
        );

        let unchecked_run =
            factory.tracked_command(FactoryRunMode::Run, None, &images, None, false);
        assert_eq!(
            unchecked_run.get_args().collect::<Vec<_>>(),
            [
                "--image",
                "/tmp/design review.png",
                "--image",
                "/tmp/a,b.jpg"
            ]
        );

        let unchecked_continuing = factory.tracked_command(
            FactoryRunMode::Continue,
            Some(FactoryTaskSource::Jira {
                url: jira_url,
                credentials: None,
            }),
            &images,
            None,
            false,
        );
        assert_eq!(
            unchecked_continuing.get_args().collect::<Vec<_>>(),
            [
                "continue",
                "--jira",
                jira_url,
                "--image",
                "/tmp/design review.png",
                "--image",
                "/tmp/a,b.jpg"
            ]
        );

        let run_without_images =
            factory.tracked_command(FactoryRunMode::Run, None, &[], None, false);
        assert_eq!(run_without_images.get_args().count(), 0);

        let continue_without_images =
            factory.tracked_command(FactoryRunMode::Continue, None, &[], None, false);
        assert_eq!(
            continue_without_images.get_args().collect::<Vec<_>>(),
            ["continue"]
        );
    }

    #[test]
    fn passes_saved_jira_credentials_only_for_a_matching_site() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("jira-credentials.json");
        let input: JiraCredentials = serde_json::from_value(serde_json::json!({
            "site": "https://example.atlassian.net",
            "email": "user@example.test",
            "token": "fake-token"
        }))
        .unwrap();
        input.save(&path).unwrap();
        let saved = JiraCredentials::load(&path).unwrap().unwrap();
        let factory = FactoryRun::new(directory.path());
        let matching = "https://example.atlassian.net/browse/SF-123";

        for (mode, prefix) in [
            (FactoryRunMode::Run, &[][..]),
            (FactoryRunMode::Continue, &["continue"][..]),
        ] {
            let command = FactoryRun::detached(factory.tracked_command(
                mode,
                Some(FactoryTaskSource::Jira {
                    url: matching,
                    credentials: Some(&saved),
                }),
                &[],
                None,
                false,
            ));

            let expected = prefix
                .iter()
                .copied()
                .chain(["--jira", matching, "--detach"]);
            assert_eq!(
                command.get_args().collect::<Vec<_>>(),
                expected.collect::<Vec<_>>()
            );
            let envs = command.get_envs().collect::<Vec<_>>();
            assert!(envs.contains(&(
                OsStr::new("JIRA_EMAIL"),
                Some(OsStr::new("user@example.test"))
            )));
            assert!(envs.contains(&(OsStr::new("JIRA_API_TOKEN"), Some(OsStr::new("fake-token")))));
        }

        let other_site = Some(FactoryTaskSource::Jira {
            url: "https://other.atlassian.net/browse/SF-123",
            credentials: Some(&saved),
        });
        let no_credentials = Some(FactoryTaskSource::Jira {
            url: matching,
            credentials: None,
        });
        let sources = [other_site, no_credentials, None];
        for source in sources {
            let command = factory.tracked_command(FactoryRunMode::Run, source, &[], None, false);
            assert_eq!(command.get_envs().count(), 0);
        }
        assert_eq!(
            factory
                .resume_command(directory.path(), None)
                .get_envs()
                .count(),
            0
        );
    }

    #[test]
    fn applies_trello_url_and_credentials_only_to_the_trello_command() {
        let directory = tempfile::tempdir().unwrap();
        let factory = FactoryRun::new(directory.path());
        let pair: TrelloCredentials =
            serde_json::from_str(r#"{"apiKey":"fake-key","token":"fake-token"}"#).unwrap();
        let url = "https://trello.com/c/Ab12Cd34";
        for (mode, prefix, no_verification, verification_args) in [
            (
                FactoryRunMode::Run,
                &[][..],
                true,
                &["--no-verification"][..],
            ),
            (FactoryRunMode::Run, &[][..], false, &[][..]),
            (
                FactoryRunMode::Continue,
                &["continue"][..],
                true,
                &["--no-verification"][..],
            ),
            (FactoryRunMode::Continue, &["continue"][..], false, &[][..]),
        ] {
            let command = factory.tracked_command(
                mode,
                Some(FactoryTaskSource::Trello {
                    url,
                    credentials: &pair,
                }),
                &[],
                None,
                no_verification,
            );
            assert_eq!(
                command.get_args().collect::<Vec<_>>(),
                [prefix, verification_args, &["--trello", url]].concat()
            );
            assert_eq!(
                command.get_envs().collect::<Vec<_>>(),
                [
                    (OsStr::new("TRELLO_API_KEY"), Some(OsStr::new("fake-key"))),
                    (
                        OsStr::new("TRELLO_API_TOKEN"),
                        Some(OsStr::new("fake-token"))
                    ),
                ]
            );
        }
        let local = factory.tracked_command(FactoryRunMode::Run, None, &[], None, false);
        assert_eq!(local.get_envs().count(), 0);
    }

    #[test]
    fn github_issue_launches_pass_one_url_and_only_apply_a_saved_token() {
        use std::ffi::OsStr;

        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("github-issue-token.json");
        GitHubIssueToken::save(&path, "fake-token").unwrap();
        let token = GitHubIssueToken::load(&path).unwrap().unwrap();
        let workflow = FactoryRun::new(directory.path());
        let url = "https://github.com/owner/repo/issues/123?source=desktop#issue-123";

        for (mode, prefix, token) in [
            (FactoryRunMode::Run, &[][..], Some(&token)),
            (FactoryRunMode::Continue, &["continue"][..], Some(&token)),
            (FactoryRunMode::Run, &[][..], None),
            (FactoryRunMode::Continue, &["continue"][..], None),
        ] {
            let cmd = workflow.tracked_command(
                mode,
                Some(FactoryTaskSource::GitHubIssue { url, token }),
                &[],
                None,
                false,
            );
            let expected: Vec<_> = prefix
                .iter()
                .copied()
                .chain(["--github-issue", url])
                .map(OsStr::new)
                .collect();
            assert_eq!(cmd.get_args().collect::<Vec<_>>(), expected);
            assert_eq!(
                cmd.get_envs()
                    .find(|(key, _)| *key == OsStr::new("GITHUB_ISSUE_TOKEN")),
                token.map(|_| (
                    OsStr::new("GITHUB_ISSUE_TOKEN"),
                    Some(OsStr::new("fake-token"))
                )),
            );
        }

        for cmd in [
            workflow.tracked_command(FactoryRunMode::Run, None, &[], None, false),
            workflow.resume_command(directory.path(), None),
        ] {
            assert!(
                !cmd.get_args()
                    .any(|arg| arg == OsStr::new("--github-issue"))
            );
            assert!(
                !cmd.get_envs()
                    .any(|(key, _)| key == OsStr::new("GITHUB_ISSUE_TOKEN"))
            );
        }
    }

    #[test]
    fn profile_commands_use_the_same_config_argument_in_each_mode() {
        let repo = tempfile::tempdir().unwrap();
        let factory = FactoryRun::new(repo.path());
        let config = repo.path().join("profile config.json");
        let run_directory = repo.path().join("logs/run");
        let run = factory.tracked_command(FactoryRunMode::Run, None, &[], Some(&config), false);
        let continuation =
            factory.tracked_command(FactoryRunMode::Continue, None, &[], Some(&config), true);
        let resume = factory.resume_command(&run_directory, Some(&config));

        assert_eq!(
            run.get_args().collect::<Vec<_>>(),
            vec![OsStr::new("--config"), config.as_os_str()]
        );
        assert_eq!(
            continuation.get_args().collect::<Vec<_>>(),
            vec![
                OsStr::new("continue"),
                OsStr::new("--no-verification"),
                OsStr::new("--config"),
                config.as_os_str()
            ]
        );
        assert_eq!(
            resume.get_args().collect::<Vec<_>>(),
            vec![
                OsStr::new("resume"),
                run_directory.as_os_str(),
                OsStr::new("--config"),
                config.as_os_str()
            ]
        );
        let checked_run =
            factory.tracked_command(FactoryRunMode::Run, None, &[], Some(&config), true);
        let unchecked_continuation =
            factory.tracked_command(FactoryRunMode::Continue, None, &[], Some(&config), false);
        assert_eq!(
            checked_run.get_args().collect::<Vec<_>>(),
            vec![
                OsStr::new("--no-verification"),
                OsStr::new("--config"),
                config.as_os_str()
            ]
        );
        assert_eq!(
            unchecked_continuation.get_args().collect::<Vec<_>>(),
            vec![
                OsStr::new("continue"),
                OsStr::new("--config"),
                config.as_os_str()
            ]
        );
        for command in [
            run,
            continuation,
            resume,
            checked_run,
            unchecked_continuation,
        ] {
            assert_eq!(command.get_current_dir(), Some(repo.path()));
        }
    }

    #[test]
    fn lifecycle_commands_use_detach_and_cli_stop() {
        let repository = tempfile::tempdir().unwrap();
        let factory = FactoryRun::new(repository.path());
        let log = "/logs/run-1/01-implementation.log";

        let audit = factory.audit_command(log);
        assert_eq!(
            audit.get_args().collect::<Vec<_>>(),
            ["audit", "--log", log, "--detach"]
        );
        let stop = factory.stop_command("feature/a b");
        assert_eq!(
            stop.get_args().collect::<Vec<_>>(),
            [
                OsStr::new("stop"),
                OsStr::new("--project"),
                repository.path().as_os_str(),
                OsStr::new("--branch"),
                OsStr::new("feature/a b"),
                OsStr::new("--wait")
            ]
        );
        let audit_stop = factory.audit_stop_command(log);
        assert_eq!(
            audit_stop.get_args().collect::<Vec<_>>(),
            ["audit", "stop", "--log", log, "--wait"]
        );
        let run_directory = repository.path().join("logs/run");
        let resume = FactoryRun::detached(factory.resume_command(&run_directory, None));
        assert_eq!(
            resume.get_args().collect::<Vec<_>>(),
            [
                OsStr::new("resume"),
                run_directory.as_os_str(),
                OsStr::new("--detach")
            ]
        );
        let run = FactoryRun::detached(factory.tracked_command(
            FactoryRunMode::Continue,
            None,
            &[],
            None,
            true,
        ));
        assert_eq!(
            run.get_args().collect::<Vec<_>>(),
            ["continue", "--no-verification", "--detach"]
        );
        for command in [audit, stop, audit_stop, resume, run] {
            assert_eq!(command.get_current_dir(), Some(repository.path()));
        }
    }

    #[test]
    fn builds_scheduled_task_arguments() {
        let factory = FactoryRun::new(".");
        let cases = [
            (
                "create",
                "weekday",
                Some("task.txt"),
                Some("30 8 * * 1-5"),
                &[
                    "scheduled-task",
                    "create",
                    "--name",
                    "weekday",
                    "--file",
                    "task.txt",
                    "--cron",
                    "30 8 * * 1-5",
                ][..],
            ),
            (
                "edit",
                "-weekday morning",
                Some("-task prompt.txt"),
                None,
                &[
                    "scheduled-task",
                    "edit",
                    "--name",
                    "-weekday morning",
                    "--file",
                    "-task prompt.txt",
                ][..],
            ),
            (
                "delete",
                "weekday",
                None,
                None,
                &["scheduled-task", "delete", "--name", "weekday"][..],
            ),
        ];

        for (action, name, file, cron, expected) in cases {
            let command =
                factory.scheduled_task_command(action, name, file, cron, ScheduledConfig::Keep);
            let actual = command.get_args().collect::<Vec<_>>();
            assert_eq!(actual.as_slice(), expected, "{action}");
        }
    }

    #[test]
    fn scheduled_configs_are_passed_as_individual_arguments() {
        let factory = FactoryRun::new(".");
        let path = Path::new("/configs/Quick review's.json");
        for action in ["create", "edit"] {
            let command = factory.scheduled_task_command(
                action,
                "weekday",
                Some("task.txt"),
                Some("30 8 * * 1-5"),
                ScheduledConfig::Profile(path),
            );
            let args = command.get_args().collect::<Vec<_>>();
            assert_eq!(
                &args[args.len() - 2..],
                &[OsStr::new("--config"), path.as_os_str()]
            );
        }
        let command = factory.scheduled_task_command(
            "edit",
            "weekday",
            Some("task.txt"),
            None,
            ScheduledConfig::Default,
        );
        assert_eq!(
            command.get_args().last(),
            Some(OsStr::new("--default-config"))
        );
    }

    #[test]
    fn scheduled_tasks_preserve_cli_json_fields() {
        let json = serde_json::json!([
            {"name": "weekday", "filePrompt": "task.txt", "cron": "30 8 * * 1-5", "configPath": "/configs/Quick review.json"},
            {"name": "legacy", "filePrompt": "old.txt"}
        ]);
        let tasks: Vec<ScheduledTask> = serde_json::from_value(json.clone()).unwrap();

        assert_eq!(tasks[0].cron.as_deref(), Some("30 8 * * 1-5"));
        assert_eq!(tasks[1].cron, None);
        assert_eq!(
            tasks[0].config_path.as_deref(),
            Some(Path::new("/configs/Quick review.json"))
        );
        assert_eq!(tasks[1].config_path, None);
        assert_eq!(tasks[0].profile_id, None);
        assert_eq!(serde_json::to_value(tasks).unwrap(), json);
    }

    #[test]
    fn scheduled_task_writes_use_the_saved_repository_path() {
        let repository = tempfile::tempdir().unwrap();
        let command = FactoryRun::new(repository.path()).scheduled_task_command(
            "delete",
            "weekday",
            None,
            None,
            ScheduledConfig::Keep,
        );

        assert_eq!(command.get_current_dir(), Some(repository.path()));
        assert_eq!(
            command
                .get_envs()
                .find(|(key, _)| *key == OsStr::new("PWD")),
            Some((OsStr::new("PWD"), Some(repository.path().as_os_str())))
        );
    }

    #[test]
    fn trims_jira_url_and_preserves_it_as_one_argument() {
        let mut command = Command::new("software-factory");
        command.arg("continue");
        FactoryRun::add_jira(&mut command, Some("  https://jira.example/ABC-1?q=a b  "));

        assert_eq!(
            command.get_args().collect::<Vec<_>>(),
            ["continue", "--jira", "https://jira.example/ABC-1?q=a b"]
        );
    }

    #[test]
    fn omits_missing_or_blank_jira_url() {
        for url in [None, Some(""), Some(" \t\n ")] {
            let mut command = Command::new("software-factory");
            FactoryRun::add_jira(&mut command, url);

            assert_eq!(command.get_args().count(), 0);
        }
    }
}
