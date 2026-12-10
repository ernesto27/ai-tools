use std::path::{Path, PathBuf};
use std::time::{Duration, SystemTime};

use crate::stage_log::StageStatus;

/// One entry of `software-factory ps --json`.
#[derive(Debug, serde::Deserialize)]
pub struct CliActiveRun {
    pub project: PathBuf,
    pub branch: String,
}

/// One entry of `software-factory audit ps --json`.
#[derive(Debug, serde::Deserialize)]
pub struct CliActiveAudit {
    pub project: PathBuf,
    pub branch: String,
    pub log: PathBuf,
}

#[derive(Debug, PartialEq, serde::Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ActiveRun {
    pub repo: String,
    pub repo_path: String,
    pub branch: String,
}

#[derive(Debug, PartialEq, serde::Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ActiveAudit {
    pub repo_path: String,
    pub branch: String,
    pub log_path: String,
    pub directory: String,
    pub filename: String,
}

#[derive(Debug, Default, serde::Serialize)]
pub struct ActiveProcesses {
    pub runs: Vec<ActiveRun>,
    pub audits: Vec<ActiveAudit>,
}

#[derive(Debug, Clone, Copy, PartialEq, serde::Serialize)]
#[serde(rename_all = "camelCase")]
pub enum RunOutcome {
    Succeeded,
    Failed,
    Interrupted,
}

#[derive(Debug, Clone, Copy, serde::Deserialize)]
#[serde(rename_all = "camelCase")]
pub enum TrackedMode {
    Run,
    Continue,
    Resume,
}

#[derive(Debug, PartialEq, serde::Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AuditOutcome {
    pub state: RunOutcome,
    pub report_path: Option<String>,
    pub error: Option<String>,
}

/// Coarse filesystem timestamps must not make a fresh report look stale.
const REPORT_MTIME_TOLERANCE: Duration = Duration::from_secs(2);
const AUDIT_ERROR_LINES: usize = 20;

/// Keeps only processes whose CLI project (an already resolved path) is a
/// saved repository, and reports them with the saved path the UI uses.
pub fn match_active(
    repos: &[crate::SavedRepo],
    runs: Vec<CliActiveRun>,
    audits: Vec<CliActiveAudit>,
) -> ActiveProcesses {
    let known: Vec<(PathBuf, &crate::SavedRepo)> = repos
        .iter()
        .filter_map(|repo| {
            Path::new(&repo.path)
                .canonicalize()
                .ok()
                .map(|path| (path, repo))
        })
        .collect();
    let find = |project: &Path| {
        known
            .iter()
            .find(|(path, _)| path == project)
            .map(|(_, repo)| *repo)
    };

    ActiveProcesses {
        runs: runs
            .into_iter()
            .filter_map(|run| {
                let repo = find(&run.project)?;
                Some(ActiveRun {
                    repo: repo.name.clone(),
                    repo_path: repo.path.clone(),
                    branch: run.branch,
                })
            })
            .collect(),
        audits: audits
            .into_iter()
            .filter_map(|audit| {
                let repo = find(&audit.project)?;
                Some(ActiveAudit {
                    repo_path: repo.path.clone(),
                    branch: audit.branch,
                    log_path: audit.log.to_str()?.to_owned(),
                    directory: audit.log.parent()?.to_str()?.to_owned(),
                    filename: audit.log.file_name()?.to_str()?.to_owned(),
                })
            })
            .collect(),
    }
}

/// Derives a finished run's outcome from the stage entries written after
/// `baseline`. The CLI tolerates a failed final walkthrough outside resume.
pub fn run_outcome(
    stages: &[StageStatus],
    baseline: usize,
    mode: TrackedMode,
    stop_requested: bool,
) -> RunOutcome {
    let Some(last) = stages.get(baseline..).and_then(<[StageStatus]>::last) else {
        return if stop_requested {
            RunOutcome::Interrupted
        } else {
            RunOutcome::Failed
        };
    };
    match last.status.as_str() {
        "INTERRUPTED" => RunOutcome::Interrupted,
        "SUCCEEDED" => RunOutcome::Succeeded,
        "FAILED" if last.stage == "reviewChanges" && !matches!(mode, TrackedMode::Resume) => {
            RunOutcome::Succeeded
        }
        _ => RunOutcome::Failed,
    }
}

/// Mirrors sandbox.AuditOutputPaths: `<stem>-audit.html` and `<stem>-audit.log`.
pub fn audit_output_paths(log: &Path) -> (PathBuf, PathBuf) {
    let stem = log.file_stem().unwrap_or_default().to_string_lossy();
    let directory = log.parent().unwrap_or(Path::new(""));
    (
        directory.join(format!("{stem}-audit.html")),
        directory.join(format!("{stem}-audit.log")),
    )
}

pub fn audit_outcome(log: &Path, since: SystemTime, stop_requested: bool) -> AuditOutcome {
    let (report, output) = audit_output_paths(log);
    let threshold = since.checked_sub(REPORT_MTIME_TOLERANCE).unwrap_or(since);
    let fresh = std::fs::metadata(&report)
        .and_then(|metadata| metadata.modified())
        .is_ok_and(|modified| modified >= threshold);
    if fresh {
        return AuditOutcome {
            state: RunOutcome::Succeeded,
            report_path: Some(report.to_string_lossy().into_owned()),
            error: None,
        };
    }
    if stop_requested {
        return AuditOutcome {
            state: RunOutcome::Interrupted,
            report_path: None,
            error: None,
        };
    }
    let tail = std::fs::read_to_string(&output)
        .map(|text| last_lines(&text, AUDIT_ERROR_LINES))
        .unwrap_or_default();
    AuditOutcome {
        state: RunOutcome::Failed,
        report_path: None,
        error: Some(if tail.is_empty() {
            format!(
                "software-factory audit exited without a report. See {}.",
                output.display()
            )
        } else {
            tail
        }),
    }
}

fn last_lines(text: &str, count: usize) -> String {
    let lines: Vec<&str> = text.trim_end().lines().collect();
    lines[lines.len().saturating_sub(count)..].join("\n")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn stages(lines: &[(&str, &str)]) -> Vec<StageStatus> {
        lines
            .iter()
            .map(|(stage, status)| StageStatus {
                stage: stage.to_string(),
                status: status.to_string(),
            })
            .collect()
    }

    #[test]
    fn run_outcome_follows_the_last_new_stage_entry() {
        use RunOutcome::*;
        use TrackedMode::*;
        let done = stages(&[("implementation", "SUCCEEDED"), ("codeReview", "SUCCEEDED")]);
        let failed = stages(&[("implementation", "SUCCEEDED"), ("codeReview", "FAILED")]);
        let stopped = stages(&[("implementation", "INTERRUPTED")]);
        let walkthrough = stages(&[("implementation", "SUCCEEDED"), ("reviewChanges", "FAILED")]);

        assert_eq!(run_outcome(&done, 0, Run, false), Succeeded);
        assert_eq!(run_outcome(&failed, 0, Continue, false), Failed);
        assert_eq!(run_outcome(&stopped, 0, Run, false), Interrupted);
        assert_eq!(run_outcome(&walkthrough, 0, Run, false), Succeeded);
        assert_eq!(run_outcome(&walkthrough, 0, Continue, false), Succeeded);
        assert_eq!(run_outcome(&walkthrough, 1, Resume, false), Failed);
        // No new entries: only the app's own Stop makes it an interruption.
        assert_eq!(run_outcome(&[], 0, Run, false), Failed);
        assert_eq!(run_outcome(&[], 0, Run, true), Interrupted);
        assert_eq!(run_outcome(&failed, 2, Resume, true), Interrupted);
        assert_eq!(run_outcome(&failed, 5, Resume, false), Failed);
        // Entries before the resume baseline never decide the outcome.
        assert_eq!(run_outcome(&failed, 1, Resume, false), Failed);
        let retried = stages(&[
            ("implementation", "FAILED"),
            ("implementation", "SUCCEEDED"),
        ]);
        assert_eq!(run_outcome(&retried, 1, Resume, false), Succeeded);
    }

    #[test]
    fn parses_cli_ps_json_and_ignores_pid() {
        let runs: Vec<CliActiveRun> =
            serde_json::from_str(r#"[{"pid":7,"project":"/repo","branch":"feature/a"}]"#).unwrap();
        assert_eq!(runs[0].project, PathBuf::from("/repo"));
        assert_eq!(runs[0].branch, "feature/a");
        let audits: Vec<CliActiveAudit> =
            serde_json::from_str(r#"[{"pid":7,"project":"/repo","branch":"b","log":"/l/x.log"}]"#)
                .unwrap();
        assert_eq!(audits[0].log, PathBuf::from("/l/x.log"));
        assert!(
            serde_json::from_str::<Vec<CliActiveRun>>("[]")
                .unwrap()
                .is_empty()
        );
    }

    #[cfg(unix)]
    #[test]
    fn matches_canonical_projects_to_saved_repository_paths() {
        let root = tempfile::tempdir().unwrap();
        let real = root.path().join("real");
        std::fs::create_dir(&real).unwrap();
        let alias = root.path().join("alias");
        std::os::unix::fs::symlink(&real, &alias).unwrap();
        let canonical = real.canonicalize().unwrap();
        let alias_path = alias.to_string_lossy().into_owned();
        let repos = vec![crate::SavedRepo {
            name: "repo".into(),
            path: alias_path.clone(),
        }];
        let log = canonical.join("logs/run-1/01-implementation.log");

        let active = match_active(
            &repos,
            vec![
                CliActiveRun {
                    project: canonical.clone(),
                    branch: "b".into(),
                },
                CliActiveRun {
                    project: PathBuf::from("/elsewhere"),
                    branch: "b".into(),
                },
            ],
            vec![CliActiveAudit {
                project: canonical.clone(),
                branch: "b".into(),
                log: log.clone(),
            }],
        );

        assert_eq!(
            active.runs,
            vec![ActiveRun {
                repo: "repo".into(),
                repo_path: alias_path.clone(),
                branch: "b".into(),
            }]
        );
        assert_eq!(
            active.audits[0].directory,
            log.parent().unwrap().to_string_lossy()
        );
        assert_eq!(active.audits[0].filename, "01-implementation.log");
        assert_eq!(active.audits[0].repo_path, alias_path);
        assert_eq!(
            serde_json::to_value(&active.runs[0]).unwrap()["repoPath"],
            alias_path.as_str()
        );
    }

    #[test]
    fn audit_outputs_sit_beside_the_log() {
        let (report, output) = audit_output_paths(Path::new("/r/run-1/01-implementation.log"));
        assert_eq!(
            report,
            PathBuf::from("/r/run-1/01-implementation-audit.html")
        );
        assert_eq!(
            output,
            PathBuf::from("/r/run-1/01-implementation-audit.log")
        );
    }

    #[test]
    fn audit_outcome_requires_a_report_newer_than_the_audit() {
        let directory = tempfile::tempdir().unwrap();
        let log = directory.path().join("01-implementation.log");
        let (report, output) = audit_output_paths(&log);
        let started = SystemTime::now();

        assert_eq!(
            audit_outcome(&log, started, true).state,
            RunOutcome::Interrupted
        );
        let missing = audit_outcome(&log, started, false);
        assert_eq!(missing.state, RunOutcome::Failed);
        assert!(missing.error.unwrap().contains("exited without a report"));

        let lines: String = (1..=30).map(|n| format!("line {n}\n")).collect();
        std::fs::write(&output, lines).unwrap();
        let failed = audit_outcome(&log, started, false);
        assert_eq!(
            failed.error.as_deref().unwrap().lines().next(),
            Some("line 11")
        );

        std::fs::write(&report, "<html>").unwrap();
        let stale = std::fs::File::options().write(true).open(&report).unwrap();
        stale
            .set_modified(started - Duration::from_secs(60))
            .unwrap();
        assert_eq!(
            audit_outcome(&log, started, false).state,
            RunOutcome::Failed
        );

        stale.set_modified(started).unwrap();
        let fresh = audit_outcome(&log, started, true);
        assert_eq!(fresh.state, RunOutcome::Succeeded);
        assert_eq!(
            fresh.report_path,
            Some(report.to_string_lossy().into_owned())
        );
        assert_eq!(serde_json::to_value(fresh).unwrap()["state"], "succeeded");
    }
}
