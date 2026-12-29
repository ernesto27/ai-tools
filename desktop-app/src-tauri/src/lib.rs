use tauri::Manager;
mod agent_question;
mod agent_sandbox_run;
mod credential_file;
mod custom_prompts;
mod desktop_updates;
mod docker;
mod factory_config;
mod factory_launch_config;
mod factory_processes;
mod factory_profiles;
mod factory_run;
mod git;
mod github_issue_token;
mod jira_credentials;
mod opencode_models;
mod pi_models;
mod stage_log;
mod trello_credentials;

use agent_question::AgentQuestions;
use agent_sandbox_run::{
    AgentSandboxRun, CreatePullRequestOutcome, Requirement, Worktree, WorktreeDeleteError,
};
use custom_prompts::CustomPrompt;
use desktop_updates::{DesktopUpdates, check_desktop_update, install_desktop_update};
use docker::{Docker, Image};
use factory_config::FactoryConfigFile;
use factory_launch_config::{LaunchConfiguration, LaunchMode};
use factory_processes::{ActiveProcesses, AuditOutcome, RunOutcome, TrackedMode};
use factory_profiles::{ProfileStore, ProfileSummary};
use factory_run::{FactoryRun, FactoryRunMode, FactoryTaskSource, ScheduledConfig, ScheduledTask};
use github_issue_token::GitHubIssueToken;
use jira_credentials::{INVALID_FIELDS, JiraCredentials, READ_ERROR, WRITE_ERROR};
use opencode_models::OpencodeModels;
use pi_models::PiModels;
use std::collections::HashMap;
use std::fs;
use std::path::Path;
use trello_credentials::{INVALID_PAIR_ERROR, TrelloCredentials};

// Learn more about Tauri commands at https://tauri.app/develop/calling-rust/
#[tauri::command]
fn greet(name: &str) -> String {
    format!("Hello, {}! You've been greeted from Rust!", name)
}

#[derive(serde::Serialize)]
#[serde(rename_all = "camelCase")]
struct FolderInfo {
    is_git: bool,
    has_config: bool,
}

#[derive(serde::Serialize, serde::Deserialize)]
struct SavedRepo {
    name: String,
    path: String,
}

#[tauri::command]
fn inspect_folder(path: String) -> FolderInfo {
    let root = std::path::Path::new(&path)
        .ancestors()
        .find(|dir| dir.join(".git").exists());
    FolderInfo {
        is_git: root.is_some(),
        has_config: std::path::Path::new(&path)
            .join("software-factory.json")
            .is_file(),
    }
}

#[tauri::command]
fn save_repo(app: tauri::AppHandle, path: String) -> Result<(), String> {
    let file = repos_file(&app)?;
    let mut repos = read_repos(&file)?;

    if repos.iter().any(|r| r.path == path) {
        return Err("This repository is already added.".to_string());
    }

    let name = std::path::Path::new(&path)
        .file_name()
        .map(|n| n.to_string_lossy().into_owned())
        .unwrap_or_else(|| path.clone());
    repos.push(SavedRepo { name, path });

    let text = serde_json::to_string_pretty(&repos).map_err(|e| e.to_string())?;
    std::fs::write(&file, text).map_err(|e| e.to_string())
}

#[tauri::command]
async fn sandbox_help() -> Result<String, String> {
    AgentSandboxRun::help()
}

#[tauri::command]
async fn check_requirements() -> Result<Vec<Requirement>, String> {
    AgentSandboxRun::check_requirements()
}

fn repos_file(app: &tauri::AppHandle) -> Result<std::path::PathBuf, String> {
    let dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    std::fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    Ok(dir.join("repos.json"))
}

fn read_repos(file: &std::path::Path) -> Result<Vec<SavedRepo>, String> {
    match std::fs::read_to_string(file) {
        Ok(text) => serde_json::from_str(&text).map_err(|e| e.to_string()),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(Vec::new()),
        Err(e) => Err(e.to_string()),
    }
}

#[tauri::command]
fn list_repos(app: tauri::AppHandle) -> Result<Vec<SavedRepo>, String> {
    read_repos(&repos_file(&app)?)
}

fn remove_saved_repo(repos: &mut Vec<SavedRepo>, path: &str) -> bool {
    let previous_len = repos.len();
    repos.retain(|repo| repo.path != path);
    repos.len() != previous_len
}

fn remove_repo_from_file(file: &std::path::Path, path: &str) -> Result<(), String> {
    let mut repos = read_repos(file)?;
    if !remove_saved_repo(&mut repos, path) {
        return Ok(());
    }
    let text = serde_json::to_string_pretty(&repos).map_err(|e| e.to_string())?;
    std::fs::write(file, text).map_err(|e| e.to_string())
}

#[tauri::command]
fn remove_repo(app: tauri::AppHandle, path: String) -> Result<(), String> {
    remove_repo_from_file(&repos_file(&app)?, &path)
}

#[tauri::command]
async fn list_branches(path: String) -> Result<Vec<Worktree>, String> {
    AgentSandboxRun::new(path).list_branches()
}

#[tauri::command]
async fn delete_worktree(
    path: String,
    branch: String,
    force: Option<bool>,
) -> Result<(), WorktreeDeleteError> {
    tauri::async_runtime::spawn_blocking(move || {
        AgentSandboxRun::new(path).delete_worktree(&branch, force.unwrap_or(false))
    })
    .await
    .map_err(|error| {
        WorktreeDeleteError::Other(format!("Could not wait for worktree deletion: {error}"))
    })?
}

#[tauri::command]
async fn agent_sandbox_create_pr(
    path: String,
    branch: String,
) -> Result<CreatePullRequestOutcome, String> {
    tauri::async_runtime::spawn_blocking(move || {
        AgentSandboxRun::new(path).create_pull_request(&branch)
    })
    .await
    .map_err(|error| format!("Could not wait for agent-sandbox create-pr: {error}"))?
}

#[tauri::command]
async fn create_factory_config(path: String, config: serde_json::Value) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || FactoryConfigFile::new(&path).create(&config))
        .await
        .map_err(|error| format!("Could not save configuration: {error}"))?
}

#[tauri::command]
fn load_factory_config(path: String) -> Result<Option<serde_json::Value>, String> {
    FactoryConfigFile::new(&path).load()
}

#[tauri::command]
async fn update_factory_config(path: String, config: serde_json::Value) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || FactoryConfigFile::new(&path).update(&config))
        .await
        .map_err(|error| format!("Could not save configuration: {error}"))?
}

fn jira_credentials_path(app: &tauri::AppHandle) -> Result<std::path::PathBuf, String> {
    app.path()
        .app_data_dir()
        .map(|directory| directory.join("jira-credentials.json"))
        .map_err(|_| "Could not locate desktop app data.".into())
}

#[tauri::command]
async fn get_jira_credentials_status(app: tauri::AppHandle) -> Result<Option<String>, String> {
    let path = jira_credentials_path(&app)?;
    tauri::async_runtime::spawn_blocking(move || {
        JiraCredentials::load(&path).map(|saved| saved.map(|value| value.site().to_owned()))
    })
    .await
    .map_err(|_| READ_ERROR.to_string())?
}

#[tauri::command]
async fn save_jira_credentials(
    app: tauri::AppHandle,
    credentials: serde_json::Value,
) -> Result<Option<String>, String> {
    let path = jira_credentials_path(&app)?;
    tauri::async_runtime::spawn_blocking(move || match credentials {
        serde_json::Value::Null => JiraCredentials::clear(&path).map(|()| None),
        value => {
            // Deserialization errors can include the submitted value.
            let input: JiraCredentials =
                serde_json::from_value(value).map_err(|_| INVALID_FIELDS)?;
            input.save(&path).map(Some)
        }
    })
    .await
    .map_err(|_| WRITE_ERROR.to_string())?
}

fn trello_credentials_path(app: &tauri::AppHandle) -> Result<std::path::PathBuf, String> {
    app.path()
        .app_data_dir()
        .map(|directory| directory.join("trello-credentials.json"))
        .map_err(|_| "Could not locate desktop app data.".into())
}

#[tauri::command]
async fn get_trello_credentials_status(app: tauri::AppHandle) -> Result<bool, String> {
    let path = trello_credentials_path(&app)?;
    tauri::async_runtime::spawn_blocking(move || {
        TrelloCredentials::load(&path).map(|pair| pair.is_some())
    })
    .await
    .map_err(|_| "Could not read saved Trello credentials.".to_string())?
}

#[tauri::command]
async fn save_trello_credentials(
    app: tauri::AppHandle,
    credentials: serde_json::Value,
) -> Result<bool, String> {
    let path = trello_credentials_path(&app)?;
    tauri::async_runtime::spawn_blocking(move || match credentials {
        serde_json::Value::Null => TrelloCredentials::clear(&path).map(|()| false),
        value => {
            // Deserialization errors can contain the submitted value.
            let pair: TrelloCredentials =
                serde_json::from_value(value).map_err(|_| INVALID_PAIR_ERROR)?;
            pair.save(&path).map(|()| true)
        }
    })
    .await
    .map_err(|_| "Could not save Trello credentials.".to_string())?
}

fn github_issue_token_path(app: &tauri::AppHandle) -> Result<std::path::PathBuf, String> {
    app.path()
        .app_data_dir()
        .map(|directory| directory.join("github-issue-token.json"))
        .map_err(|_| "Could not locate desktop app data.".into())
}

#[tauri::command]
async fn get_github_issue_token_status(app: tauri::AppHandle) -> Result<bool, String> {
    let path = github_issue_token_path(&app)?;
    tauri::async_runtime::spawn_blocking(move || {
        GitHubIssueToken::load(&path).map(|token| token.is_some())
    })
    .await
    .map_err(|_| "Could not read the saved GitHub issue token.".to_string())?
}

#[tauri::command]
async fn save_github_issue_token(
    app: tauri::AppHandle,
    token: serde_json::Value,
) -> Result<bool, String> {
    let path = github_issue_token_path(&app)?;
    tauri::async_runtime::spawn_blocking(move || match token {
        serde_json::Value::String(value) => GitHubIssueToken::save(&path, &value).map(|()| true),
        serde_json::Value::Null => GitHubIssueToken::clear(&path).map(|()| false),
        _ => Err("Enter a valid GitHub issue token.".into()),
    })
    .await
    .map_err(|_| "Could not update the GitHub issue token.".to_string())?
}

fn repo_profiles(app: &tauri::AppHandle, path: &str) -> Result<ProfileStore, String> {
    let repos = read_repos(&repos_file(app)?)?;
    if !Path::new(path).is_absolute() || !repos.iter().any(|repo| repo.path == path) {
        return Err("Repository is not registered.".into());
    }
    let app_data = app
        .path()
        .app_data_dir()
        .map_err(|error| error.to_string())?;
    Ok(ProfileStore::new(&app_data, path))
}

fn prepare_factory_configuration(
    app: &tauri::AppHandle,
    path: &str,
    branch: &str,
    mode: LaunchMode,
    configuration: LaunchConfiguration,
) -> Result<Option<tempfile::NamedTempFile>, String> {
    let repos = read_repos(&repos_file(app)?)?;
    if !Path::new(path).is_absolute() || !repos.iter().any(|repo| repo.path == path) {
        return Err("Repository is not registered.".into());
    }
    match configuration {
        LaunchConfiguration::Repository { config } => {
            FactoryConfigFile::new(path).update(&config)?;
            Ok(None)
        }
        LaunchConfiguration::Global { id, inputs } => {
            let config = global_profiles(app)?.load(&id)?;
            factory_launch_config::snapshot(config, inputs, branch, mode).map(Some)
        }
    }
}

/// Configuration preparation failures happen before the CLI starts. Report them
/// separately so the desktop does not adopt another run's log directory.
#[derive(Debug, serde::Serialize)]
#[serde(untagged)]
enum FactoryLaunchError {
    Profile {
        #[serde(rename = "profileError")]
        profile_error: String,
    },
    Run(String),
}

/// Prepares the launch configuration, then starts the CLI. The snapshot is
/// deleted after `--detach` returns; the detached child has already loaded it.
fn launch_with_profile(
    prepare: impl FnOnce() -> Result<Option<tempfile::NamedTempFile>, String>,
    launch: impl FnOnce(Option<&Path>) -> Result<(), String>,
) -> Result<(), FactoryLaunchError> {
    let snapshot =
        prepare().map_err(|profile_error| FactoryLaunchError::Profile { profile_error })?;
    launch(snapshot.as_ref().map(tempfile::NamedTempFile::path)).map_err(FactoryLaunchError::Run)
}

/// The CLI allows two runs on one branch, but `stop --branch` then refuses to
/// choose. Check before preparing configuration, which can rewrite it.
fn ensure_branch_idle(path: &str, branch: &str) -> Result<(), String> {
    let project = Path::new(path)
        .canonicalize()
        .map_err(|error| format!("Could not resolve {path}: {error}"))?;
    if FactoryRun::list_active()?
        .iter()
        .any(|run| run.project == project && run.branch == branch)
    {
        return Err(format!("A workflow is already running on branch {branch}."));
    }
    Ok(())
}

#[tauri::command]
async fn list_factory_profiles(
    app: tauri::AppHandle,
    path: String,
) -> Result<Vec<ProfileSummary>, String> {
    tauri::async_runtime::spawn_blocking(move || repo_profiles(&app, &path)?.list())
        .await
        .map_err(|error| error.to_string())?
}

fn global_profiles(app: &tauri::AppHandle) -> Result<ProfileStore, String> {
    let directory = app
        .path()
        .app_data_dir()
        .map_err(|error| error.to_string())?;
    Ok(ProfileStore::global(&directory))
}

#[tauri::command]
async fn list_global_factory_profiles(
    app: tauri::AppHandle,
) -> Result<Vec<ProfileSummary>, String> {
    tauri::async_runtime::spawn_blocking(move || global_profiles(&app)?.list())
        .await
        .map_err(|error| error.to_string())?
}

#[tauri::command]
async fn load_global_factory_profile(
    app: tauri::AppHandle,
    id: String,
) -> Result<serde_json::Value, String> {
    tauri::async_runtime::spawn_blocking(move || global_profiles(&app)?.load(&id))
        .await
        .map_err(|error| error.to_string())?
}

#[tauri::command]
async fn create_global_factory_profile(
    app: tauri::AppHandle,
    name: String,
    config: serde_json::Value,
) -> Result<ProfileSummary, String> {
    tauri::async_runtime::spawn_blocking(move || global_profiles(&app)?.create(&name, &config))
        .await
        .map_err(|error| error.to_string())?
}

#[tauri::command]
async fn update_global_factory_profile(
    app: tauri::AppHandle,
    id: String,
    config: serde_json::Value,
) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || global_profiles(&app)?.update(&id, &config))
        .await
        .map_err(|error| error.to_string())?
}

#[tauri::command]
async fn rename_global_factory_profile(
    app: tauri::AppHandle,
    id: String,
    name: String,
) -> Result<ProfileSummary, String> {
    tauri::async_runtime::spawn_blocking(move || global_profiles(&app)?.rename(&id, &name))
        .await
        .map_err(|error| error.to_string())?
}

#[derive(serde::Serialize)]
#[serde(untagged)]
enum DeleteFactoryProfileError {
    Referenced { schedules: Vec<String> },
    Other(String),
}

impl From<String> for DeleteFactoryProfileError {
    fn from(message: String) -> Self {
        Self::Other(message)
    }
}

fn profile_schedule_references(home: &Path, profile: &Path) -> Option<Vec<String>> {
    // Software Factory atomically replaces this registry when schedules change.
    let registry = home.join(".config/software-factory/scheduled-tasks/cron.json");
    let contents = fs::read(registry).ok()?;
    let tasks: HashMap<String, Vec<ScheduledTask>> = serde_json::from_slice(&contents).ok()?;
    let canonical = profile.canonicalize().ok();
    let mut names: Vec<_> = tasks
        .into_values()
        .flatten()
        .filter_map(|task| {
            let path = task.config_path?;
            let matches = path == profile
                || (path.is_absolute()
                    && canonical.as_ref().is_some_and(|expected| {
                        path.canonicalize().is_ok_and(|actual| actual == *expected)
                    }));
            matches.then_some(task.name)
        })
        .collect();
    names.sort();
    names.dedup();
    Some(names)
}

#[tauri::command]
async fn delete_global_factory_profile(
    app: tauri::AppHandle,
    id: String,
) -> Result<(), DeleteFactoryProfileError> {
    tauri::async_runtime::spawn_blocking(move || {
        let store = global_profiles(&app)?;
        store.delete(&id, |profile| {
            let references = app
                .path()
                .home_dir()
                .ok()
                .and_then(|home| profile_schedule_references(&home, profile))
                .unwrap_or_default();
            if references.is_empty() {
                Ok(())
            } else {
                Err(DeleteFactoryProfileError::Referenced {
                    schedules: references,
                })
            }
        })
    })
    .await
    .map_err(|error| DeleteFactoryProfileError::Other(error.to_string()))?
}

#[tauri::command]
async fn agent_sandbox_check_bin() -> bool {
    AgentSandboxRun::check_bin()
}

#[tauri::command]
async fn agent_sandbox_check_and_update() {
    let _ = tauri::async_runtime::spawn_blocking(AgentSandboxRun::check_and_update).await;
}

#[tauri::command]
async fn agent_sandbox_install_bin() -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(AgentSandboxRun::install_bin)
        .await
        .map_err(|error| format!("Could not wait for agent-sandbox installation: {error}"))?
}

#[tauri::command]
async fn software_factory_check_bin() -> bool {
    FactoryRun::check_bin()
}

#[tauri::command]
async fn software_factory_check_and_update() {
    let _ = tauri::async_runtime::spawn_blocking(FactoryRun::check_and_update).await;
}

#[tauri::command]
async fn software_factory_install_bin() -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(FactoryRun::install_bin)
        .await
        .map_err(|error| format!("Could not wait for software-factory installation: {error}"))?
}

#[tauri::command]
async fn list_opencode_models(app: tauri::AppHandle) -> Result<Vec<String>, String> {
    tauri::async_runtime::spawn_blocking(move || app.state::<OpencodeModels>().list())
        .await
        .map_err(|err| format!("Could not complete OpenCode model lookup: {err}"))?
}

#[tauri::command]
async fn start_factory_run(
    app: tauri::AppHandle,
    path: String,
    jira_url: Option<String>,
    trello_url: Option<String>,
    github_issue_url: Option<String>,
    mode: FactoryRunMode,
    image_paths: Option<Vec<String>>,
    configuration: LaunchConfiguration,
    branch: String,
    no_verification: Option<bool>,
) -> Result<(), FactoryLaunchError> {
    tauri::async_runtime::spawn_blocking(move || {
        ensure_branch_idle(&path, &branch).map_err(FactoryLaunchError::Run)?;
        let workflow = FactoryRun::new(path.clone());

        let launch_mode = match &mode {
            FactoryRunMode::Run => LaunchMode::Run,
            FactoryRunMode::Continue => LaunchMode::Continue,
        };
        launch_with_profile(
            || prepare_factory_configuration(&app, &path, &branch, launch_mode, configuration),
            |config_path| {
                let jira = jira_url
                    .as_deref()
                    .map(str::trim)
                    .filter(|url| !url.is_empty());
                let trello = trello_url
                    .as_deref()
                    .map(str::trim)
                    .filter(|url| !url.is_empty());
                let github = github_issue_url
                    .as_deref()
                    .map(str::trim)
                    .filter(|url| !url.is_empty());
                if [jira, trello, github].into_iter().flatten().count() > 1 {
                    return Err("Choose one task source.".into());
                }
                let jira_credentials = if jira.is_some() {
                    JiraCredentials::load(&jira_credentials_path(&app)?)?
                } else {
                    None
                };
                let credentials = if trello.is_some() {
                    Some(
                        TrelloCredentials::load(&trello_credentials_path(&app)?)?.ok_or(
                            "Save your Trello API key and token in Settings before launching.",
                        )?,
                    )
                } else {
                    None
                };
                let github_token = if github.is_some() {
                    GitHubIssueToken::load(&github_issue_token_path(&app)?)?
                } else {
                    None
                };
                let source = match (jira, trello.zip(credentials.as_ref()), github) {
                    (Some(url), _, _) => Some(FactoryTaskSource::Jira {
                        url,
                        credentials: jira_credentials.as_ref(),
                    }),
                    (_, Some((url, credentials)), _) => {
                        Some(FactoryTaskSource::Trello { url, credentials })
                    }
                    (_, _, Some(url)) => Some(FactoryTaskSource::GitHubIssue {
                        url,
                        token: github_token.as_ref(),
                    }),
                    _ => None,
                };
                workflow.start_detached(
                    mode,
                    source,
                    image_paths.as_deref().unwrap_or_default(),
                    config_path,
                    no_verification.unwrap_or_default(),
                )
            },
        )
    })
    .await
    .map_err(|error| {
        FactoryLaunchError::Run(format!("Could not wait for software-factory: {error}"))
    })?
}

#[tauri::command]
fn supports_factory_stop() -> bool {
    cfg!(unix)
}

/// Returns once the workflow has exited, or with the CLI's 60 second timeout.
#[tauri::command]
async fn stop_factory_run(path: String, branch: String) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || FactoryRun::new(path).stop(&branch))
        .await
        .map_err(|error| format!("Could not wait for stop: {error}"))?
}

#[tauri::command]
async fn list_active_factory_processes(app: tauri::AppHandle) -> Result<ActiveProcesses, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let repos = read_repos(&repos_file(&app)?)?;
        Ok(factory_processes::match_active(
            &repos,
            FactoryRun::list_active()?,
            FactoryRun::list_active_audits()?,
        ))
    })
    .await
    .map_err(|error| format!("Could not list active processes: {error}"))?
}

#[tauri::command]
async fn finish_factory_run(
    app: tauri::AppHandle,
    path: String,
    branch: String,
    run_id: String,
    mode: TrackedMode,
    stage_baseline: usize,
    stop_requested: bool,
) -> Result<RunOutcome, String> {
    let home = app
        .path()
        .home_dir()
        .map_err(|error| format!("Could not resolve home directory: {error}"))?;
    tauri::async_runtime::spawn_blocking(move || {
        let stages =
            stage_log::StageLog::new(&home, Path::new(&path))?.run_stages(&branch, &run_id)?;
        Ok(factory_processes::run_outcome(
            &stages,
            stage_baseline,
            mode,
            stop_requested,
        ))
    })
    .await
    .map_err(|error| format!("Could not read run outcome: {error}"))?
}

#[tauri::command]
async fn list_branch_runs(
    app: tauri::AppHandle,
    path: String,
    branch: String,
) -> Result<Vec<stage_log::RunEntry>, String> {
    let home = app
        .path()
        .home_dir()
        .map_err(|error| format!("Could not resolve home directory: {error}"))?;

    tauri::async_runtime::spawn_blocking(move || {
        let logs = stage_log::StageLog::new(&home, std::path::Path::new(&path))?;
        logs.list_run_entries(&branch)
    })
    .await
    .map_err(|error| format!("Could not load runs: {error}"))?
}

#[tauri::command]
async fn load_run_detail(
    app: tauri::AppHandle,
    path: String,
    branch: String,
    run_id: String,
) -> Result<stage_log::RunDetail, String> {
    let home = app
        .path()
        .home_dir()
        .map_err(|error| format!("Could not resolve home directory: {error}"))?;

    tauri::async_runtime::spawn_blocking(move || {
        let logs = stage_log::StageLog::new(&home, std::path::Path::new(&path))?;
        logs.load_run_detail(&branch, &run_id)
    })
    .await
    .map_err(|error| format!("Could not load run detail: {error}"))?
}

#[tauri::command]
async fn ask_agent(
    questions: tauri::State<'_, AgentQuestions>,
    path: String,
    branch: String,
    agent: String,
    request_id: String,
    question: agent_question::Question,
) -> Result<String, String> {
    let agent = agent_question::HostAgent::parse(&agent)?;
    let prompt = agent_question::build_prompt(&question)?;
    let cancelled = questions.start(&request_id);
    let result = tauri::async_runtime::spawn_blocking(move || {
        let worktrees = AgentSandboxRun::new(path).list_branches()?;
        let worktree = agent_question::find_worktree(&worktrees, &branch)?;
        agent_question::ask(agent, &worktree, &prompt, &cancelled)
    })
    .await
    .map_err(|error| format!("Could not ask the agent: {error}"));
    questions.finish(&request_id);
    result?
}

#[tauri::command]
fn cancel_agent_question(questions: tauri::State<'_, AgentQuestions>, request_id: String) {
    questions.cancel(&request_id);
}

#[tauri::command]
async fn load_git_diff(path: String, branch: String) -> Result<Vec<git::ChangedFile>, String> {
    tauri::async_runtime::spawn_blocking(move || git::diff(Path::new(&path), &branch))
        .await
        .map_err(|error| format!("Could not load Git changes: {error}"))?
}

#[tauri::command]
async fn resume_factory_run(
    app: tauri::AppHandle,
    path: String,
    branch: String,
    run_id: String,
    configuration: LaunchConfiguration,
) -> Result<(), FactoryLaunchError> {
    let home = app.path().home_dir().map_err(|error| {
        FactoryLaunchError::Run(format!("Could not resolve home directory: {error}"))
    })?;

    tauri::async_runtime::spawn_blocking(move || {
        ensure_branch_idle(&path, &branch).map_err(FactoryLaunchError::Run)?;
        let logs = stage_log::StageLog::new(&home, std::path::Path::new(&path))
            .map_err(FactoryLaunchError::Run)?;
        let directory = logs
            .run_directory(&branch, &run_id)
            .map_err(FactoryLaunchError::Run)?;
        let workflow = FactoryRun::new(path.clone());

        launch_with_profile(
            || {
                prepare_factory_configuration(
                    &app,
                    &path,
                    &branch,
                    LaunchMode::Resume,
                    configuration,
                )
            },
            |config_path| workflow.resume_detached(&directory, config_path),
        )
    })
    .await
    .map_err(|error| FactoryLaunchError::Run(format!("Could not wait for resume: {error}")))?
}

#[tauri::command]
async fn start_factory_audit(path: String, log_path: String) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || {
        FactoryRun::new(path).start_audit_detached(&log_path)
    })
    .await
    .map_err(|error| format!("Could not wait for audit: {error}"))?
}

/// Returns once the audit has exited, or with the CLI's 60 second timeout.
#[tauri::command]
async fn stop_factory_audit(path: String, log_path: String) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || FactoryRun::new(path).stop_audit(&log_path))
        .await
        .map_err(|error| format!("Could not wait for audit stop: {error}"))?
}

#[tauri::command]
async fn finish_factory_audit(
    log_path: String,
    since: u64,
    stop_requested: bool,
) -> Result<AuditOutcome, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let since = std::time::UNIX_EPOCH + std::time::Duration::from_millis(since);
        factory_processes::audit_outcome(Path::new(&log_path), since, stop_requested)
    })
    .await
    .map_err(|error| format!("Could not read audit outcome: {error}"))
}

#[derive(Debug, serde::Serialize, serde::Deserialize)]
struct Skill {
    name: String,
}

#[tauri::command]
async fn list_skills(path: String) -> Result<Vec<Skill>, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let root = Path::new(&path);
        let mut skills: Vec<Skill> = Vec::new();
        let mut seen = std::collections::HashSet::new();

        for relative in [".agents/skills", ".claude/skills"] {
            let folder = root.join(relative);

            if !folder.is_dir() {
                continue;
            }

            for entry in fs::read_dir(&folder).map_err(|e| e.to_string())? {
                let entry = entry.map_err(|e| e.to_string())?;
                let skill_path = entry.path();

                if skill_path.is_dir() {
                    let name = entry.file_name().to_string_lossy().into_owned();
                    if seen.insert(name.clone()) {
                        skills.push(Skill { name });
                    }
                }
            }
        }

        Ok(skills)
    })
    .await
    .map_err(|error| format!("Could not load skills: {error}"))?
}

#[tauri::command]
async fn list_custom_prompts(path: String) -> Result<Vec<CustomPrompt>, String> {
    tauri::async_runtime::spawn_blocking(move || custom_prompts::list(Path::new(&path)))
        .await
        .map_err(|error| format!("Could not load custom prompts: {error}"))?
}

#[tauri::command]
async fn scheduled_create_factory_run(
    app: tauri::AppHandle,
    path: Option<String>,
    name: String,
    file: String,
    cron: String,
    profile_id: Option<String>,
) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || {
        let project_dir = path.as_deref().unwrap_or(".");
        let factory = FactoryRun::new(project_dir);
        match profile_id.as_deref().filter(|id| !id.is_empty()) {
            Some(id) => repo_profiles(&app, project_dir)?.with_saved_profile(id, |saved| {
                factory.scheduled_task_create(&name, &file, &cron, Some(saved))
            }),
            None => factory.scheduled_task_create(&name, &file, &cron, None),
        }
    })
    .await
    .map_err(|error| format!("Could not wait for schedule creation: {error}"))?
}

#[tauri::command]
async fn scheduled_edit_factory_run(
    app: tauri::AppHandle,
    path: Option<String>,
    name: String,
    file: String,
    cron: Option<String>,
    profile_id: Option<String>,
) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || {
        let project_dir = path.as_deref().unwrap_or(".");
        let factory = FactoryRun::new(project_dir);
        let cron = cron.as_deref();
        match profile_id.as_deref() {
            None => factory.scheduled_task_edit(&name, &file, cron, ScheduledConfig::Keep),
            Some("") => factory.scheduled_task_edit(&name, &file, cron, ScheduledConfig::Default),
            Some(id) => repo_profiles(&app, project_dir)?.with_saved_profile(id, |saved| {
                factory.scheduled_task_edit(&name, &file, cron, ScheduledConfig::Profile(saved))
            }),
        }
    })
    .await
    .map_err(|error| format!("Could not wait for schedule edit: {error}"))?
}

#[tauri::command]
async fn scheduled_delete_factory_run(path: Option<String>, name: String) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || {
        let project_dir = path.as_deref().unwrap_or(".");
        FactoryRun::new(project_dir).scheduled_task_delete(&name)
    })
    .await
    .map_err(|error| format!("Could not wait for schedule deletion: {error}"))?
}

#[tauri::command]
async fn scheduled_list_factory_runs(
    app: tauri::AppHandle,
    path: String,
) -> Result<Vec<ScheduledTask>, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let mut rows = FactoryRun::new(&path).scheduled_task_list()?;
        if rows.iter().any(|row| row.config_path.is_some())
            && let Ok(profiles) = repo_profiles(&app, &path).and_then(|store| store.profile_paths())
        {
            for row in &mut rows {
                row.profile_id = row
                    .config_path
                    .as_ref()
                    .and_then(|config| profiles.get(config))
                    .cloned();
            }
        }
        Ok(rows)
    })
    .await
    .map_err(|error| format!("Could not wait for schedule listing: {error}"))?
}

#[tauri::command]
async fn list_docker_images() -> Result<Vec<Image>, String> {
    tauri::async_runtime::spawn_blocking(Docker::get_images)
        .await
        .map_err(|err| format!("Could not complete Docker image lookup: {err}"))?
}

#[tauri::command]
async fn list_pi_models(app: tauri::AppHandle) -> Result<Vec<String>, String> {
    tauri::async_runtime::spawn_blocking(move || app.state::<PiModels>().list())
        .await
        .map_err(|err| format!("Could not complete Pi model lookup: {err}"))?
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_updater::Builder::new().build())
        .manage(DesktopUpdates::default())
        .plugin(tauri_plugin_notification::init())
        .manage(PiModels::default())
        .manage(OpencodeModels::default())
        .manage(AgentQuestions::default())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_clipboard_manager::init())
        .invoke_handler(tauri::generate_handler![
            check_desktop_update,
            install_desktop_update,
            greet,
            inspect_folder,
            save_repo,
            sandbox_help,
            check_requirements,
            list_repos,
            remove_repo,
            list_branches,
            delete_worktree,
            agent_sandbox_create_pr,
            list_branch_runs,
            load_run_detail,
            load_git_diff,
            ask_agent,
            cancel_agent_question,
            create_factory_config,
            load_factory_config,
            update_factory_config,
            get_jira_credentials_status,
            save_jira_credentials,
            get_trello_credentials_status,
            save_trello_credentials,
            get_github_issue_token_status,
            save_github_issue_token,
            list_factory_profiles,
            list_global_factory_profiles,
            load_global_factory_profile,
            create_global_factory_profile,
            update_global_factory_profile,
            rename_global_factory_profile,
            delete_global_factory_profile,
            start_factory_run,
            supports_factory_stop,
            resume_factory_run,
            stop_factory_run,
            start_factory_audit,
            stop_factory_audit,
            list_active_factory_processes,
            finish_factory_run,
            finish_factory_audit,
            scheduled_create_factory_run,
            scheduled_edit_factory_run,
            scheduled_delete_factory_run,
            scheduled_list_factory_runs,
            list_skills,
            list_custom_prompts,
            agent_sandbox_check_bin,
            software_factory_check_bin,
            agent_sandbox_check_and_update,
            software_factory_check_and_update,
            software_factory_install_bin,
            agent_sandbox_install_bin,
            list_docker_images,
            list_pi_models,
            list_opencode_models,
        ])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}

#[cfg(test)]
mod skill_tests {
    use super::*;

    #[cfg(unix)]
    #[test]
    fn lists_skills_without_symlink_duplicates() {
        let temp = tempfile::tempdir().unwrap();
        let root = temp.path();

        fs::create_dir_all(root.join(".agents/skills/shared")).unwrap();
        fs::create_dir_all(root.join(".claude/skills/claude-only")).unwrap();

        std::os::unix::fs::symlink(
            "../../.agents/skills/shared",
            root.join(".claude/skills/shared"),
        )
        .unwrap();

        let mut skills =
            tauri::async_runtime::block_on(list_skills(root.to_str().unwrap().to_owned())).unwrap();

        skills.sort_by(|a, b| a.name.cmp(&b.name));

        assert_eq!(
            serde_json::to_value(&skills).unwrap(),
            serde_json::json!([
                {"name": "claude-only"},
                {"name": "shared"}
            ])
        );
    }
}

#[cfg(test)]
mod repo_removal_tests {
    use super::*;

    fn repo(name: &str, path: &str) -> SavedRepo {
        SavedRepo {
            name: name.into(),
            path: path.into(),
        }
    }

    #[test]
    fn removes_only_the_exact_path_even_when_names_match() {
        let mut repos = vec![repo("app", "/one/app"), repo("app", "/two/app")];
        assert!(remove_saved_repo(&mut repos, "/one/app"));
        assert_eq!(repos.len(), 1);
        assert_eq!(repos[0].path, "/two/app");
        assert!(!remove_saved_repo(&mut repos, "/one/app"));
        assert!(remove_saved_repo(&mut repos, "/two/app"));
        assert!(repos.is_empty());
    }

    #[test]
    fn persists_removal_and_preserves_project_files() {
        let temp = tempfile::tempdir().unwrap();
        let project = temp.path().join("project");
        std::fs::create_dir(&project).unwrap();
        let marker = project.join("software-factory.json");
        std::fs::write(&marker, "project config sentinel").unwrap();
        let path = project.to_str().unwrap();
        let file = temp.path().join("repos.json");
        let initial = vec![repo("project", path), repo("other", "/other")];
        std::fs::write(&file, serde_json::to_string(&initial).unwrap()).unwrap();
        remove_repo_from_file(&file, path).unwrap();
        let remaining = read_repos(&file).unwrap();
        assert_eq!(remaining.len(), 1);
        assert_eq!(remaining[0].name, "other");
        assert_eq!(remaining[0].path, "/other");
        assert_eq!(
            std::fs::read_to_string(&marker).unwrap(),
            "project config sentinel"
        );
        remove_repo_from_file(&file, "/other").unwrap();
        assert!(read_repos(&file).unwrap().is_empty());
    }

    #[test]
    fn absent_target_does_not_rewrite_or_create_registry() {
        let temp = tempfile::tempdir().unwrap();
        let file = temp.path().join("repos.json");
        remove_repo_from_file(&file, "/missing").unwrap();
        assert!(!file.exists());
        let original = "[ {\"name\":\"other\",\"path\":\"/other\"} ]";
        std::fs::write(&file, original).unwrap();
        remove_repo_from_file(&file, "/missing").unwrap();
        assert_eq!(std::fs::read_to_string(&file).unwrap(), original);
    }

    #[test]
    fn invalid_or_unreadable_registry_returns_error_without_replacement() {
        let temp = tempfile::tempdir().unwrap();
        let file = temp.path().join("repos.json");
        std::fs::write(&file, "invalid JSON").unwrap();
        assert!(remove_repo_from_file(&file, "/project").is_err());
        assert_eq!(std::fs::read_to_string(&file).unwrap(), "invalid JSON");
        assert!(remove_repo_from_file(temp.path(), "/project").is_err());
    }

    #[cfg(unix)]
    #[test]
    fn failed_write_returns_error() {
        use std::os::unix::fs::PermissionsExt;
        if unsafe { libc::geteuid() } == 0 {
            return;
        }
        let temp = tempfile::tempdir().unwrap();
        let file = temp.path().join("repos.json");
        let original = r#"[{"name":"project","path":"/project"}]"#;
        std::fs::write(&file, original).unwrap();
        std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o444)).unwrap();
        let result = remove_repo_from_file(&file, "/project");
        std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o600)).unwrap();
        assert!(result.is_err());
        assert_eq!(std::fs::read_to_string(&file).unwrap(), original);
    }
}

#[cfg(test)]
mod launch_tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn configuration_preparation_failure_does_not_start_the_cli() {
        let root = tempfile::tempdir().unwrap();
        let store = ProfileStore::global(root.path());
        for id in ["Missing", "../legacy"] {
            let error = launch_with_profile(
                || {
                    store.load(id).and_then(|config| {
                        factory_launch_config::snapshot(config, None, "main", LaunchMode::Resume)
                            .map(Some)
                    })
                },
                |_| panic!("configuration preparation must succeed before launch"),
            )
            .unwrap_err();
            assert_eq!(
                serde_json::to_value(error).unwrap(),
                json!({"profileError": "Factory profile does not exist."})
            );
        }
    }

    #[test]
    fn snapshot_survives_launch_and_is_removed_after_runner_failure() {
        let root = tempfile::tempdir().unwrap();
        let store = ProfileStore::global(root.path());
        let saved = json!({"agentSandbox": {"agent": "codex"}});
        store.create("Shared", &saved).unwrap();
        let snapshot = factory_launch_config::snapshot(
            store.load("Shared").unwrap(),
            None,
            "main",
            LaunchMode::Resume,
        )
        .unwrap();
        let path = snapshot.path().to_owned();
        let error = launch_with_profile(
            || Ok(Some(snapshot)),
            |config| {
                assert_eq!(config, Some(path.as_path()));
                assert!(path.is_file());
                Err("Could not start software-factory.".into())
            },
        )
        .unwrap_err();
        assert_eq!(
            serde_json::to_value(error).unwrap(),
            json!("Could not start software-factory.")
        );
        assert!(!path.exists());
        assert_eq!(store.load("Shared").unwrap(), saved);
    }

    #[cfg(unix)]
    #[test]
    fn profile_references_include_cli_entries_across_repositories() {
        let home = tempfile::tempdir().unwrap();
        let registry = home
            .path()
            .join(".config/software-factory/scheduled-tasks/cron.json");
        let profile = home.path().join("Review profile.json");
        assert!(profile_schedule_references(home.path(), &profile).is_none());
        fs::create_dir_all(registry.parent().unwrap()).unwrap();
        fs::write(&profile, "{}").unwrap();
        let alias = home.path().join("alias.json");
        std::os::unix::fs::symlink(&profile, &alias).unwrap();
        let rows = serde_json::json!({
            "/repo-a": [
                {"name": "Default", "filePrompt": "prompt.md"},
                {"name": "Review", "filePrompt": "prompt.md", "configPath": profile}
            ],
            "/repo-b": [{"name": "Nightly", "filePrompt": "prompt.md", "configPath": alias}]
        });
        fs::write(&registry, rows.to_string()).unwrap();
        assert_eq!(
            profile_schedule_references(home.path(), &profile).unwrap(),
            ["Nightly", "Review"]
        );
        fs::write(&registry, "{").unwrap();
        assert!(profile_schedule_references(home.path(), &profile).is_none());
    }
}
