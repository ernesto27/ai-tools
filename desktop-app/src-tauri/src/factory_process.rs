use std::collections::{HashMap, HashSet};
use std::process::{Child, Command, ExitStatus, Stdio};
use std::sync::Mutex;

struct RunningProcess {
    child: Child,
    stop_requested: bool,
}

const ALREADY_TRACKED: &str = "This run is already tracked.";

#[derive(Default)]
pub struct RunProcesses {
    entries: Mutex<HashMap<String, RunningProcess>>,
    reserved: Mutex<HashSet<String>>,
}

/// Claims a run ID before work that must not repeat for a resent request,
/// such as preparing a configuration, and releases it when dropped.
pub struct RunReservation<'a> {
    processes: &'a RunProcesses,
    run_id: String,
}

impl Drop for RunReservation<'_> {
    fn drop(&mut self) {
        let mut reserved = self
            .processes
            .reserved
            .lock()
            .unwrap_or_else(|error| error.into_inner());
        reserved.remove(&self.run_id);
    }
}

#[derive(Debug, serde::Serialize)]
#[serde(rename_all = "camelCase")]
pub enum RunOutcome {
    Succeeded,
    Interrupted,
}

impl RunProcesses {
    pub fn reserve(&self, run_id: &str) -> Result<RunReservation<'_>, String> {
        let entries = self
            .entries
            .lock()
            .map_err(|_| "Could not lock running processes.".to_string())?;
        let mut reserved = self
            .reserved
            .lock()
            .map_err(|_| "Could not lock running processes.".to_string())?;
        if entries.contains_key(run_id) || !reserved.insert(run_id.to_string()) {
            return Err(ALREADY_TRACKED.to_string());
        }
        Ok(RunReservation {
            processes: self,
            run_id: run_id.to_string(),
        })
    }

    pub fn run(&self, run_id: String, command: Command) -> Result<RunOutcome, String> {
        self.start(run_id.clone(), command)?;
        self.wait(&run_id)
    }

    pub fn wait(&self, run_id: &str) -> Result<RunOutcome, String> {
        loop {
            if let Some(status) = self.poll(run_id)? {
                return self.finish(run_id, status);
            }

            std::thread::sleep(std::time::Duration::from_millis(50));
        }
    }

    pub fn start(&self, run_id: String, mut command: Command) -> Result<(), String> {
        let mut entries = self
            .entries
            .lock()
            .map_err(|_| "Could not lock running processes.".to_string())?;

        if entries.contains_key(&run_id) {
            return Err(ALREADY_TRACKED.to_string());
        }

        prepare(&mut command);

        let child = command
            .spawn()
            .map_err(|error| format!("Could not start software-factory: {error}"))?;

        entries.insert(
            run_id,
            RunningProcess {
                child,
                stop_requested: false,
            },
        );

        Ok(())
    }

    pub fn poll(&self, run_id: &str) -> Result<Option<ExitStatus>, String> {
        let mut entries = self
            .entries
            .lock()
            .map_err(|_| "Could not lock running processes.".to_string())?;

        let process = entries
            .get_mut(run_id)
            .ok_or_else(|| "This run is not tracked.".to_string())?;

        process
            .child
            .try_wait()
            .map_err(|error| format!("Could not check software-factory: {error}"))
    }

    pub fn finish(&self, run_id: &str, status: ExitStatus) -> Result<RunOutcome, String> {
        let mut entries = self
            .entries
            .lock()
            .map_err(|_| "Could not lock running processes.".to_string())?;

        let process = entries
            .remove(run_id)
            .ok_or_else(|| "This run is not tracked.".to_string())?;

        if status.success() {
            return Ok(RunOutcome::Succeeded);
        }

        if process.stop_requested {
            return Ok(RunOutcome::Interrupted);
        }

        Err(format!(
            "software-factory failed ({status}). Check the run log files."
        ))
    }

    #[cfg(unix)]
    pub fn request_stop(&self, run_id: &str) -> Result<(), String> {
        let mut entries = self
            .entries
            .lock()
            .map_err(|_| "Could not lock running processes.".to_string())?;

        let process = entries
            .get_mut(run_id)
            .ok_or_else(|| "This run is not tracked.".to_string())?;

        let status = process
            .child
            .try_wait()
            .map_err(|error| format!("Could not check software-factory: {error}"))?;

        if status.is_some() {
            return Err("This run has already finished.".to_string());
        }

        if process.stop_requested {
            return Ok(());
        }

        let pid = process.child.id() as libc::pid_t;

        // SAFETY: prepare creates a session whose process group ID is our child's
        // PID. The negative ID also interrupts agent-sandbox children, including
        // audit, which does not forward the parent's interrupt itself. The lock
        // prevents concurrent polling or removal while we signal the group.
        if unsafe { libc::kill(-pid, libc::SIGINT) } == -1 {
            return Err(format!(
                "Could not stop software-factory: {}",
                std::io::Error::last_os_error()
            ));
        }

        process.stop_requested = true;
        Ok(())
    }

    #[cfg(not(unix))]
    pub fn request_stop(&self, _run_id: &str) -> Result<(), String> {
        Err("Stopping runs is supported only on Unix platforms.".to_string())
    }
}

fn prepare(command: &mut Command) {
    command
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null());

    #[cfg(unix)]
    {
        use std::os::unix::process::CommandExt;

        // SAFETY: This hook uses async-signal-safe calls and does not allocate
        // or lock.
        unsafe {
            command.pre_exec(|| {
                if libc::setsid() == -1 {
                    return Err(std::io::Error::last_os_error());
                }

                // Ignored dispositions and blocked signals survive exec.
                // Allow the CLI and its children to receive group interrupts.
                if libc::signal(libc::SIGINT, libc::SIG_DFL) == libc::SIG_ERR {
                    return Err(std::io::Error::last_os_error());
                }
                change_interrupt_mask(libc::SIG_UNBLOCK)
            });
        }
    }
}

#[cfg(unix)]
fn change_interrupt_mask(how: libc::c_int) -> std::io::Result<()> {
    let mut signals = std::mem::MaybeUninit::<libc::sigset_t>::uninit();

    // SAFETY: sigemptyset initializes signals before either subsequent call
    // reads it. These functions are async-signal-safe after fork.
    if unsafe {
        libc::sigemptyset(signals.as_mut_ptr()) == -1
            || libc::sigaddset(signals.as_mut_ptr(), libc::SIGINT) == -1
            || libc::sigprocmask(how, signals.as_ptr(), std::ptr::null_mut()) == -1
    } {
        return Err(std::io::Error::last_os_error());
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[cfg(unix)]
    #[test]
    fn tracked_run_completes_and_removes_entry() {
        let processes = RunProcesses::default();

        let mut command = Command::new("sh");
        command.args(["-c", "exit 0"]);

        let outcome = processes
            .run("test-run".to_string(), command)
            .expect("The process should complete successfully.");

        assert!(matches!(outcome, RunOutcome::Succeeded));

        let error = processes
            .poll("test-run")
            .expect_err("The completed run should no longer be tracked.");

        assert!(error.contains("This run is not tracked."));
    }

    #[cfg(unix)]
    #[test]
    fn started_process_can_be_stopped_before_waiting() {
        let processes = RunProcesses::default();
        let execution_id = "audit:stop-before-wait";
        let mut command = Command::new("sleep");
        command.arg("5");

        processes.start(execution_id.to_string(), command).unwrap();
        processes.request_stop(execution_id).unwrap();

        assert!(matches!(
            processes.wait(execution_id).unwrap(),
            RunOutcome::Interrupted
        ));
        assert!(processes.request_stop(execution_id).is_err());
    }

    #[cfg(unix)]
    #[test]
    fn stop_interrupts_the_process_group_with_inherited_signal_settings() {
        use std::os::unix::process::CommandExt;
        use std::time::{Duration, Instant};

        let processes = RunProcesses::default();
        let run_id = "audit:stop-test";
        let directory = tempfile::tempdir().unwrap();
        let ready = directory.path().join("ready");

        let mut command = Command::new("sh");
        // The outer process reports whether its foreground child was interrupted.
        command
            .args([
                "-c",
                r#"
                trap ':' INT
                sh -c 'touch "$1"; exec sleep 5' audit-worker "$1"
                if [ "$?" -gt 128 ]; then exit 42; fi
                exit 0
                "#,
                "audit-cli",
            ])
            .arg(&ready);
        // SAFETY: These async-signal-safe calls emulate inherited settings in
        // the forked child without changing the test runner.
        unsafe {
            command.pre_exec(|| {
                if libc::signal(libc::SIGINT, libc::SIG_IGN) == libc::SIG_ERR {
                    return Err(std::io::Error::last_os_error());
                }
                change_interrupt_mask(libc::SIG_BLOCK)
            });
        }

        processes
            .start(run_id.to_string(), command)
            .expect("The process should start.");

        let startup_deadline = Instant::now() + Duration::from_secs(2);
        while !ready.exists() {
            assert!(
                Instant::now() < startup_deadline,
                "The child did not start."
            );
            std::thread::sleep(Duration::from_millis(10));
        }

        processes
            .request_stop(run_id)
            .expect("The stop request should succeed.");

        let deadline = Instant::now() + Duration::from_secs(2);

        let status = loop {
            if let Some(status) = processes
                .poll(run_id)
                .expect("Checking the process should succeed.")
            {
                break status;
            }

            assert!(
                Instant::now() < deadline,
                "The process did not stop in time."
            );

            std::thread::sleep(Duration::from_millis(10));
        };

        assert_eq!(status.code(), Some(42), "The worker was not interrupted.");
        let outcome = processes
            .finish(run_id, status)
            .expect("The interrupted process should have an outcome.");

        assert!(matches!(outcome, RunOutcome::Interrupted));
        assert!(processes.poll(run_id).is_err());
    }

    #[cfg(unix)]
    #[test]
    fn reserved_or_running_ids_are_already_tracked() {
        let processes = RunProcesses::default();
        let reservation = processes.reserve("retry").unwrap();
        assert_eq!(
            processes.reserve("retry").err().unwrap(),
            "This run is already tracked."
        );
        processes.reserve("other").unwrap();
        let mut command = Command::new("sh");
        command.args(["-c", "exit 0"]);
        assert!(matches!(
            processes.run("retry".to_string(), command),
            Ok(RunOutcome::Succeeded)
        ));
        drop(reservation);

        let mut command = Command::new("sleep");
        command.arg("5");
        processes.start("running".to_string(), command).unwrap();
        assert_eq!(
            processes.reserve("running").err().unwrap(),
            "This run is already tracked."
        );
        processes.request_stop("running").unwrap();
        let status = loop {
            if let Some(status) = processes.poll("running").unwrap() {
                break status;
            }
            std::thread::sleep(std::time::Duration::from_millis(10));
        };
        processes.finish("running", status).unwrap();
        drop(processes.reserve("retry").unwrap());
        drop(processes.reserve("running").unwrap());
    }

    #[test]
    fn reports_missing_executable() {
        let processes = RunProcesses::default();
        let directory = tempfile::tempdir().unwrap();
        let command = Command::new(directory.path().join("missing-executable"));

        let error = processes
            .run("missing-executable".to_string(), command)
            .unwrap_err();

        assert!(error.contains("Could not start software-factory"));
        assert!(processes.poll("missing-executable").is_err());
    }

    #[cfg(unix)]
    #[test]
    fn reports_exit_failure() {
        let processes = RunProcesses::default();
        let mut command = Command::new("sh");
        command.args(["-c", "printf output; printf error >&2; exit 7"]);

        let error = processes
            .run("failed-run".to_string(), command)
            .unwrap_err();

        assert!(error.contains('7'));
        assert!(processes.poll("failed-run").is_err());
    }

    #[cfg(unix)]
    #[test]
    fn detached_parent_fixture() {
        let Some(directory) = std::env::var_os("FACTORY_DETACH_TEST_DIRECTORY") else {
            return;
        };
        let mut command = Command::new("sh");
        command
            .arg("-c")
            .arg(
                r#"
            printf '%s' "$$" > "$1/ready.tmp"
            mv "$1/ready.tmp" "$1/ready"
            i=0
            while [ ! -f "$1/continue" ]; do
                i=$((i+1)); [ "$i" -lt 500 ] || exit 9; sleep 0.01
            done
            printf output; printf error >&2
            printf finished > "$1/finished.tmp"
            mv "$1/finished.tmp" "$1/finished"
        "#,
            )
            .arg("detach-test")
            .arg(directory);
        let outcome = RunProcesses::default()
            .run("detached-run".to_string(), command)
            .unwrap();
        assert!(matches!(outcome, RunOutcome::Succeeded));
    }

    #[cfg(unix)]
    #[test]
    fn child_survives_parent_exit_in_its_own_session() {
        use std::time::{Duration, Instant};

        fn wait_for_file(path: &std::path::Path) {
            let deadline = Instant::now() + Duration::from_secs(8);
            while !path.exists() {
                assert!(
                    Instant::now() < deadline,
                    "Timed out waiting for {}",
                    path.display()
                );
                std::thread::sleep(Duration::from_millis(10));
            }
        }

        let directory = tempfile::tempdir().unwrap();
        let mut parent = Command::new(std::env::current_exe().unwrap())
            .args(["--exact", "factory_process::tests::detached_parent_fixture"])
            .env("FACTORY_DETACH_TEST_DIRECTORY", directory.path())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .spawn()
            .unwrap();
        let ready = directory.path().join("ready");
        wait_for_file(&ready);
        let pid: libc::pid_t = std::fs::read_to_string(ready).unwrap().parse().unwrap();
        // SAFETY: getsid only queries the session of the live fixture child.
        assert_eq!(unsafe { libc::getsid(pid) }, pid);
        parent.kill().unwrap();
        parent.wait().unwrap();
        std::fs::write(directory.path().join("continue"), "").unwrap();
        let finished = directory.path().join("finished");
        wait_for_file(&finished);
        assert_eq!(std::fs::read_to_string(finished).unwrap(), "finished");
    }
}
