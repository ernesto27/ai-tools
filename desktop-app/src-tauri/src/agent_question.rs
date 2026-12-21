//! One-shot, read-only questions to an agent CLI installed on the host.
//!
//! The agent runs in the branch worktree so it can read surrounding code, but
//! each CLI is started with the flags that keep it from editing files or
//! running shell commands.

use crate::agent_sandbox_run::Worktree;
use std::collections::HashMap;
use std::io::Read;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::thread::{self, JoinHandle};
use std::time::{Duration, Instant};

pub const ANSWER_TIMEOUT: Duration = Duration::from_secs(300);
const POLL_INTERVAL: Duration = Duration::from_millis(100);

/// Read-only tools the claude and pi CLIs may use while answering.
const CLAUDE_TOOLS: &str = "Read,Grep,Glob";
/// Variadic option values end at the next flag, so the prompt is never swallowed.
const CLAUDE_DENIED_TOOLS: &str = "Bash,Edit,Write,NotebookEdit,WebFetch,WebSearch";
const PI_TOOLS: &str = "read,grep,find,ls";
/// Inline OpenCode configuration that denies every mutating permission.
const OPENCODE_READ_ONLY_CONFIG: &str =
    r#"{"permission":{"edit":"deny","bash":"deny","webfetch":"deny"}}"#;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum HostAgent {
    Claude,
    Codex,
    Opencode,
    Pi,
}

impl HostAgent {
    pub fn parse(name: &str) -> Result<Self, String> {
        match name {
            "claude" => Ok(Self::Claude),
            "codex" => Ok(Self::Codex),
            "opencode" => Ok(Self::Opencode),
            "pi" => Ok(Self::Pi),
            other => Err(format!(
                "Unsupported agent \"{other}\". Choose claude, codex, opencode, or pi."
            )),
        }
    }

    fn program(self) -> &'static str {
        match self {
            Self::Claude => "claude",
            Self::Codex => "codex",
            Self::Opencode => "opencode",
            Self::Pi => "pi",
        }
    }

    /// Builds the read-only, non-interactive command. Codex writes its final
    /// message to `answer_file`; the other agents print it to stdout.
    fn command(self, prompt: &str, worktree: &Path, answer_file: &Path) -> Command {
        let mut command = Command::new(self.program());
        command.current_dir(worktree);
        match self {
            Self::Claude => {
                command.args(["-p", "--output-format", "text", "--tools", CLAUDE_TOOLS]);
                command.args(["--allowedTools", CLAUDE_TOOLS]);
                command.args([
                    "--disallowedTools",
                    CLAUDE_DENIED_TOOLS,
                    "--strict-mcp-config",
                ]);
                command.args(["--permission-mode", "dontAsk"]);
            }
            Self::Codex => {
                command.args(["exec", "--sandbox", "read-only", "--ephemeral"]);
                command.args(["--skip-git-repo-check", "--color", "never"]);
                // Without this, codex waits for approval even to read files and gives up.
                command.args(["-c", "approval_policy=never", "-o"]);
                command.arg(answer_file);
            }
            Self::Opencode => {
                command.args(["run", "--agent", "plan"]);
                command.env("OPENCODE_CONFIG_CONTENT", OPENCODE_READ_ONLY_CONFIG);
            }
            Self::Pi => {
                command.args(["-p", "--no-session", "--no-mcp", "--tools", PI_TOOLS]);
            }
        }
        command.arg(prompt);
        command
    }

    fn reads_answer_file(self) -> bool {
        self == Self::Codex
    }
}

#[derive(Debug, Clone, serde::Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Question {
    pub file_path: String,
    pub line_range: String,
    pub selected_lines: String,
    pub question: String,
}

pub fn build_prompt(question: &Question) -> Result<String, String> {
    let text = question.question.trim();
    if text.is_empty() {
        return Err("Enter a question.".into());
    }
    if question.selected_lines.trim().is_empty() {
        return Err("Select the lines your question is about.".into());
    }
    // The prompt is passed as a CLI argument, so it must never start with "-".
    Ok(format!(
        "You are answering a developer's question about code in this Git worktree.\n\
         Only read files to answer. Do not modify files or run commands.\n\
         Answer concisely in Markdown.\n\n\
         File: {}\nLines: {}\n\
         Selected diff lines (+ added, - removed, space unchanged):\n```\n{}\n```\n\n\
         Question: {}\n",
        question.file_path,
        question.line_range,
        question.selected_lines.trim_end(),
        text
    ))
}

pub fn find_worktree(worktrees: &[Worktree], branch: &str) -> Result<PathBuf, String> {
    worktrees
        .iter()
        .find(|worktree| worktree.branch == branch)
        .map(|worktree| PathBuf::from(&worktree.path))
        .ok_or_else(|| format!("No worktree found for branch {branch}."))
}

pub fn ask(
    agent: HostAgent,
    worktree: &Path,
    prompt: &str,
    cancelled: &AtomicBool,
) -> Result<String, String> {
    let answer_file = tempfile::NamedTempFile::new()
        .map_err(|error| format!("Could not prepare answer file: {error}"))?;
    let command = agent.command(prompt, worktree, answer_file.path());
    let stdout = run(command, agent.program(), cancelled, ANSWER_TIMEOUT)?;
    let answer = if agent.reads_answer_file() {
        std::fs::read_to_string(answer_file.path())
            .map_err(|error| format!("Could not read the {} answer: {error}", agent.program()))?
    } else {
        stdout
    };
    answer_text(agent.program(), &answer)
}

fn answer_text(name: &str, raw: &str) -> Result<String, String> {
    let answer = raw.trim();
    if answer.is_empty() {
        return Err(format!("{name} finished without an answer."));
    }
    Ok(answer.to_string())
}

#[cfg(unix)]
fn kill_process_group(pid: u32) {
    unsafe {
        // Negative pid targets the whole group created by process_group(0).
        libc::kill(-(pid as i32), libc::SIGKILL);
    }
}

fn kill_process_tree(child: &mut std::process::Child, pid: u32) {
    #[cfg(unix)]
    kill_process_group(pid);
    #[cfg(not(unix))]
    let _ = pid;
    let _ = child.kill();
}

fn run(
    mut command: Command,
    name: &str,
    cancelled: &AtomicBool,
    timeout: Duration,
) -> Result<String, String> {
    #[cfg(unix)]
    {
        use std::os::unix::process::CommandExt;
        command.process_group(0);
    }
    let mut child = command
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|error| match error.kind() {
            std::io::ErrorKind::NotFound => {
                format!("{name} was not found on PATH. Install it or choose another agent.")
            }
            _ => format!("Could not run {name}: {error}"),
        })?;
    let pid = child.id();
    let stdout = read_in_background(child.stdout.take());
    let stderr = read_in_background(child.stderr.take());
    let deadline = Instant::now() + timeout;
    let stop = |child: &mut std::process::Child, message: String| {
        kill_process_tree(child, pid);
        let _ = child.wait();
        Err(message)
    };
    loop {
        match child.try_wait() {
            Ok(Some(status)) => {
                // A lingering descendant can keep the pipes open after the agent exits.
                kill_process_tree(&mut child, pid);
                let stdout = collect(stdout);
                if status.success() {
                    return Ok(stdout);
                }
                let stderr = collect(stderr);
                let detail = if stderr.trim().is_empty() {
                    stdout
                } else {
                    stderr
                };
                return Err(format!("{name} failed ({status}): {}", detail.trim()));
            }
            Ok(None) if cancelled.load(Ordering::SeqCst) => {
                return stop(&mut child, format!("{name} was cancelled."));
            }
            Ok(None) if Instant::now() >= deadline => {
                return stop(
                    &mut child,
                    format!(
                        "{name} did not answer within {} seconds.",
                        timeout.as_secs()
                    ),
                );
            }
            Ok(None) => thread::sleep(POLL_INTERVAL),
            Err(error) => return stop(&mut child, format!("Could not wait for {name}: {error}")),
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

fn collect(reader: JoinHandle<Vec<u8>>) -> String {
    String::from_utf8_lossy(&reader.join().unwrap_or_default()).into_owned()
}

/// Cancellation flags for questions that are still running, keyed by request id.
#[derive(Default)]
pub struct AgentQuestions {
    running: Mutex<HashMap<String, Arc<AtomicBool>>>,
}

impl AgentQuestions {
    pub fn start(&self, request_id: &str) -> Arc<AtomicBool> {
        let flag = Arc::new(AtomicBool::new(false));
        self.lock().insert(request_id.to_string(), flag.clone());
        flag
    }

    pub fn finish(&self, request_id: &str) {
        self.lock().remove(request_id);
    }

    pub fn cancel(&self, request_id: &str) {
        if let Some(flag) = self.lock().get(request_id) {
            flag.store(true, Ordering::SeqCst);
        }
    }

    fn lock(&self) -> std::sync::MutexGuard<'_, HashMap<String, Arc<AtomicBool>>> {
        self.running
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn question(text: &str, lines: &str) -> Question {
        Question {
            file_path: "desktop-app/src-tauri/src/github_issue_token.rs".into(),
            line_range: "L15-21".into(),
            selected_lines: lines.into(),
            question: text.into(),
        }
    }

    fn args(command: &Command) -> Vec<String> {
        command
            .get_args()
            .map(|arg| arg.to_string_lossy().into_owned())
            .collect()
    }

    fn sh(script: &str) -> Command {
        let mut command = Command::new("sh");
        command.args(["-c", script]);
        command
    }

    #[test]
    fn parses_supported_agents_and_rejects_others() {
        assert_eq!(HostAgent::parse("claude"), Ok(HostAgent::Claude));
        assert_eq!(HostAgent::parse("codex"), Ok(HostAgent::Codex));
        assert_eq!(HostAgent::parse("opencode"), Ok(HostAgent::Opencode));
        assert_eq!(HostAgent::parse("pi"), Ok(HostAgent::Pi));
        assert_eq!(
            HostAgent::parse("bash"),
            Err("Unsupported agent \"bash\". Choose claude, codex, opencode, or pi.".into())
        );
    }

    #[test]
    fn prompt_contains_file_lines_selection_and_question() {
        let prompt = build_prompt(&question(
            "  Does an empty token delete it?  ",
            "+pub fn save() {}\n-old()\n",
        ))
        .unwrap();
        assert!(prompt.starts_with("You are answering"));
        assert!(prompt.contains("Do not modify files or run commands."));
        assert!(
            prompt
                .contains("File: desktop-app/src-tauri/src/github_issue_token.rs\nLines: L15-21\n")
        );
        assert!(prompt.contains("```\n+pub fn save() {}\n-old()\n```"));
        assert!(prompt.ends_with("Question: Does an empty token delete it?\n"));
    }

    #[test]
    fn prompt_rejects_blank_question_or_selection() {
        assert_eq!(
            build_prompt(&question("  ", "+a")),
            Err("Enter a question.".into())
        );
        assert_eq!(
            build_prompt(&question("Why?", " \n")),
            Err("Select the lines your question is about.".into())
        );
    }

    #[test]
    fn commands_run_in_worktree_with_read_only_flags() {
        let worktree = Path::new("/repo/worktree");
        let answer = Path::new("/tmp/answer.md");

        let claude = HostAgent::Claude.command("You ask", worktree, answer);
        assert_eq!(claude.get_program(), "claude");
        assert_eq!(claude.get_current_dir(), Some(worktree));
        assert_eq!(
            args(&claude),
            [
                "-p",
                "--output-format",
                "text",
                "--tools",
                "Read,Grep,Glob",
                "--allowedTools",
                "Read,Grep,Glob",
                "--disallowedTools",
                "Bash,Edit,Write,NotebookEdit,WebFetch,WebSearch",
                "--strict-mcp-config",
                "--permission-mode",
                "dontAsk",
                "You ask"
            ]
        );

        let codex = HostAgent::Codex.command("You ask", worktree, answer);
        assert_eq!(codex.get_current_dir(), Some(worktree));
        assert_eq!(
            args(&codex),
            [
                "exec",
                "--sandbox",
                "read-only",
                "--ephemeral",
                "--skip-git-repo-check",
                "--color",
                "never",
                "-c",
                "approval_policy=never",
                "-o",
                "/tmp/answer.md",
                "You ask"
            ]
        );

        let opencode = HostAgent::Opencode.command("You ask", worktree, answer);
        assert_eq!(opencode.get_current_dir(), Some(worktree));
        assert_eq!(args(&opencode), ["run", "--agent", "plan", "You ask"]);
        let envs: Vec<_> = opencode.get_envs().collect();
        assert_eq!(
            envs,
            [(
                std::ffi::OsStr::new("OPENCODE_CONFIG_CONTENT"),
                Some(std::ffi::OsStr::new(OPENCODE_READ_ONLY_CONFIG))
            )]
        );

        let pi = HostAgent::Pi.command("You ask", worktree, answer);
        assert_eq!(pi.get_current_dir(), Some(worktree));
        assert_eq!(
            args(&pi),
            [
                "-p",
                "--no-session",
                "--no-mcp",
                "--tools",
                "read,grep,find,ls",
                "You ask"
            ]
        );
    }

    #[test]
    fn hostile_question_cannot_inject_agent_flags_and_prompt_is_last_arg() {
        let hostile = Question {
            file_path: "-rf/src/lib.rs".into(),
            line_range: "--tools Bash".into(),
            selected_lines: "+--dangerously-skip-permissions".into(),
            question: "--allowedTools Bash".into(),
        };
        let prompt = build_prompt(&hostile).unwrap();
        assert!(prompt.starts_with("You are answering"));
        let worktree = Path::new("/repo/worktree");
        let answer = Path::new("/tmp/answer.md");
        for agent in [
            HostAgent::Claude,
            HostAgent::Codex,
            HostAgent::Opencode,
            HostAgent::Pi,
        ] {
            let a = args(&agent.command(&prompt, worktree, answer));
            assert_eq!(a.last().map(String::as_str), Some(prompt.as_str()));
            assert!(a.iter().all(|x| x != "--"));
        }
        let claude = args(&HostAgent::Claude.command(&prompt, worktree, answer));
        let tail: Vec<&str> = claude.iter().rev().take(3).map(String::as_str).collect();
        assert_eq!(tail, [prompt.as_str(), "dontAsk", "--permission-mode"]);
        let pi = args(&HostAgent::Pi.command(&prompt, worktree, answer));
        let tail: Vec<&str> = pi.iter().rev().take(3).map(String::as_str).collect();
        assert_eq!(tail, [prompt.as_str(), "read,grep,find,ls", "--tools"]);
    }

    #[test]
    fn finds_branch_worktree_or_reports_missing() {
        let worktrees = vec![
            Worktree {
                branch: "main".into(),
                path: "/repo".into(),
            },
            Worktree {
                branch: "feat".into(),
                path: "/repo-feat".into(),
            },
        ];
        assert_eq!(
            find_worktree(&worktrees, "feat"),
            Ok(PathBuf::from("/repo-feat"))
        );
        assert_eq!(
            find_worktree(&worktrees, "gone"),
            Err("No worktree found for branch gone.".into())
        );
    }

    #[test]
    fn run_returns_stdout_on_success() {
        let cancelled = AtomicBool::new(false);
        assert_eq!(
            run(
                sh("printf 'answer\\n'"),
                "fake",
                &cancelled,
                Duration::from_secs(5)
            ),
            Ok("answer\n".into())
        );
    }

    #[test]
    fn run_reports_stderr_on_failure() {
        let cancelled = AtomicBool::new(false);
        let error = run(
            sh("echo 'Not logged in' >&2; exit 3"),
            "fake",
            &cancelled,
            Duration::from_secs(5),
        )
        .unwrap_err();
        assert!(error.starts_with("fake failed ("), "{error}");
        assert!(error.ends_with("): Not logged in"), "{error}");
    }

    #[test]
    fn run_reports_missing_program() {
        let cancelled = AtomicBool::new(false);
        assert_eq!(
            run(
                Command::new("definitely-not-an-agent-cli"),
                "fake",
                &cancelled,
                Duration::from_secs(5)
            ),
            Err("fake was not found on PATH. Install it or choose another agent.".into())
        );
    }

    #[test]
    fn run_stops_on_timeout() {
        let cancelled = AtomicBool::new(false);
        let started = Instant::now();
        assert_eq!(
            run(
                sh("sleep 10"),
                "fake",
                &cancelled,
                Duration::from_millis(300)
            ),
            Err("fake did not answer within 0 seconds.".into())
        );
        assert!(started.elapsed() < Duration::from_secs(5));
    }

    #[test]
    fn cancel_stops_the_running_question() {
        let questions = Arc::new(AgentQuestions::default());
        let flag = questions.start("req-1");
        let canceller = questions.clone();
        thread::spawn(move || {
            thread::sleep(Duration::from_millis(200));
            canceller.cancel("req-1");
        });
        let started = Instant::now();
        assert_eq!(
            run(sh("sleep 10"), "fake", &flag, Duration::from_secs(30)),
            Err("fake was cancelled.".into())
        );
        assert!(started.elapsed() < Duration::from_secs(5));
        questions.finish("req-1");
        assert!(questions.lock().is_empty());
    }

    #[test]
    fn run_kills_descendants_holding_the_pipes() {
        let cancelled = AtomicBool::new(false);
        let started = Instant::now();
        assert_eq!(
            run(
                sh("sleep 30 & printf done"),
                "fake",
                &cancelled,
                Duration::from_secs(5)
            ),
            Ok("done".into())
        );
        assert!(
            started.elapsed() < Duration::from_secs(5),
            "run waited {:?} for the background child",
            started.elapsed()
        );
    }

    #[test]
    fn answer_text_trims_and_rejects_empty_output() {
        assert_eq!(
            answer_text("pi", "\n  It deletes it.\n"),
            Ok("It deletes it.".into())
        );
        assert_eq!(
            answer_text("pi", " \n "),
            Err("pi finished without an answer.".into())
        );
    }
}
