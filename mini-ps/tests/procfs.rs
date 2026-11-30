use mini_ps::{read_process, snapshot};
use std::{fs, io, path::PathBuf};

struct Fixture(PathBuf);

impl Fixture {
    fn new() -> Self {
        let path = std::env::temp_dir().join(format!("mini-ps-test-{}", std::process::id()));
        fs::create_dir(&path).unwrap();
        Self(path)
    }

    fn process(&self, pid: u32, cmdline: &[u8], status: &str) {
        let dir = self.0.join(pid.to_string());
        fs::create_dir(&dir).unwrap();
        fs::write(dir.join("stat"), format!("{pid} (worker ) name) S 1 2 3")).unwrap();
        fs::write(dir.join("cmdline"), cmdline).unwrap();
        fs::write(dir.join("status"), status).unwrap();
    }
}

impl Drop for Fixture {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.0);
    }
}

#[test]
fn reads_sorts_and_skips_incomplete_processes() {
    let fixture = Fixture::new();
    fixture.process(20, b"", "Name: worker\n");
    fixture.process(3, b"app\0arg\n\x1b\xff\0", "VmRSS: 512 kB\nVmSize: 4096 kB\n");
    fixture.process(30, b"gone\0", "");
    fs::remove_file(fixture.0.join("30/status")).unwrap();
    fixture.process(40, b"bad\0", "VmRSS: invalid kB\n");
    fs::create_dir(fixture.0.join("self")).unwrap();
    let result = snapshot(&fixture.0).unwrap();
    assert_eq!(result.skipped, 2);
    assert_eq!(result.processes.iter().map(|p| p.pid).collect::<Vec<_>>(), [3, 20]);
    assert_eq!(result.processes[0].command, "app arg  �");
    assert_eq!(result.processes[0].resident_kib, Some(512));
    assert_eq!(result.processes[0].virtual_kib, Some(4096));
    assert_eq!(result.processes[1].command, "[worker ) name]");
    assert_eq!(result.processes[1].resident_kib, None);
    assert_eq!(read_process(&fixture.0, 30).unwrap_err().kind(), io::ErrorKind::NotFound);
    assert!(snapshot(&fixture.0.join("missing")).is_err());
}

#[test]
#[cfg(target_os = "linux")]
fn cli_lists_itself_from_live_procfs() {
    let output = std::process::Command::new(env!("CARGO_BIN_EXE_mini-ps")).output().unwrap();
    assert!(output.status.success());
    let text = String::from_utf8(output.stdout).unwrap();
    assert!(text.starts_with("    PID STATE"));
    assert!(text.lines().skip(1).any(|line| line.contains("mini-ps")));
}

#[test]
fn cli_help_and_invalid_arguments() {
    let binary = env!("CARGO_BIN_EXE_mini-ps");
    let help = std::process::Command::new(binary).arg("--help").output().unwrap();
    assert!(help.status.success());
    assert!(String::from_utf8(help.stdout).unwrap().contains("Usage: mini-ps"));
    let invalid = std::process::Command::new(binary).arg("--unknown").output().unwrap();
    assert!(!invalid.status.success());
    assert!(String::from_utf8(invalid.stderr).unwrap().contains("unexpected argument"));
}
