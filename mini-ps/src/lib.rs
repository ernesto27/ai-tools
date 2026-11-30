//! Read Linux procfs without assuming a process survives between file reads.
use std::fs;
use std::io::{self, Write};
use std::path::Path;

#[derive(Debug, PartialEq, Eq)]
pub struct Process {
    pub pid: u32,
    pub state: char,
    pub resident_kib: Option<u64>,
    pub virtual_kib: Option<u64>,
    pub command: String,
}

#[derive(Debug)]
pub struct Snapshot {
    pub processes: Vec<Process>,
    pub skipped: usize,
}

fn invalid(message: &str) -> io::Error {
    io::Error::new(io::ErrorKind::InvalidData, message)
}

fn parse_stat(stat: &str, expected_pid: u32) -> io::Result<(String, char)> {
    let (pid, rest) = stat
        .split_once(" (")
        .ok_or_else(|| invalid("stat has no process name"))?;
    if pid.parse::<u32>().ok() != Some(expected_pid) {
        return Err(invalid("stat PID does not match directory"));
    }
    // comm may contain spaces, newlines, and ')' characters. Its closing ')'
    // is the last one, since all subsequent stat fields are scalar values.
    let (name, fields) = rest
        .rsplit_once(')')
        .ok_or_else(|| invalid("stat process name is unterminated"))?;
    let state = fields
        .split_whitespace()
        .next()
        .filter(|s| s.len() == 1 && s.as_bytes()[0].is_ascii_alphabetic())
        .ok_or_else(|| invalid("stat has no valid state"))?;
    Ok((name.to_owned(), state.as_bytes()[0] as char))
}

fn memory_kib(status: &str, key: &str) -> io::Result<Option<u64>> {
    for line in status.lines() {
        if let Some(value) = line.strip_prefix(key) {
            let mut fields = value.split_whitespace();
            let amount = fields
                .next()
                .and_then(|s| s.parse().ok())
                .ok_or_else(|| invalid("invalid memory value in status"))?;
            if fields.next() != Some("kB") || fields.next().is_some() {
                return Err(invalid("invalid memory unit in status"));
            }
            return Ok(Some(amount));
        }
    }
    // Kernel threads and zombies may not expose memory fields.
    Ok(None)
}

fn clean(text: &str) -> String {
    text.chars()
        .map(|c| if c.is_control() { ' ' } else { c })
        .collect()
}

pub fn read_process(root: &Path, pid: u32) -> io::Result<Process> {
    let directory = root.join(pid.to_string());
    let stat = fs::read_to_string(directory.join("stat"))?;
    let (name, state) = parse_stat(&stat, pid)?;
    // cmdline is bytes, not necessarily UTF-8, with NUL-separated arguments.
    let cmdline = fs::read(directory.join("cmdline"))?;
    let status = fs::read_to_string(directory.join("status"))?;
    let args = cmdline.strip_suffix(&[0]).unwrap_or(&cmdline);
    let command = if args.is_empty() {
        format!("[{}]", clean(&name))
    } else {
        args.split(|&byte| byte == 0)
            .map(|arg| clean(&String::from_utf8_lossy(arg)))
            .collect::<Vec<_>>()
            .join(" ")
    };
    Ok(Process {
        pid,
        state,
        resident_kib: memory_kib(&status, "VmRSS:")?,
        virtual_kib: memory_kib(&status, "VmSize:")?,
        command,
    })
}

pub fn snapshot(root: &Path) -> io::Result<Snapshot> {
    let mut snapshot = Snapshot {
        processes: Vec::new(),
        skipped: 0,
    };
    // A failure to open/enumerate procfs is fatal; an individual process read
    // failure is recoverable because it may exit or become inaccessible.
    for entry in fs::read_dir(root)? {
        let entry = entry?;
        let name = entry.file_name();
        let Some(name) = name.to_str() else {
            continue;
        };
        if name.is_empty() || !name.bytes().all(|b| b.is_ascii_digit()) {
            continue;
        }
        let Ok(pid) = name.parse::<u32>() else {
            continue;
        };
        match read_process(root, pid) {
            Ok(process) => snapshot.processes.push(process),
            Err(_) => snapshot.skipped += 1,
        }
    }
    snapshot.processes.sort_unstable_by_key(|process| process.pid);
    Ok(snapshot)
}

pub fn write_table(mut out: impl Write, processes: &[Process]) -> io::Result<()> {
    writeln!(out, "{:>7} {:>5} {:>12} {:>12}  COMMAND", "PID", "STATE", "RSS (KiB)", "VSZ (KiB)")?;
    for process in processes {
        let memory = |value: Option<u64>| value.map_or_else(|| "-".into(), |n| n.to_string());
        writeln!(
            out,
            "{:>7} {:>5} {:>12} {:>12}  {}",
            process.pid,
            process.state,
            memory(process.resident_kib),
            memory(process.virtual_kib),
            process.command
        )?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn stat_name_can_contain_parentheses_spaces_and_newlines() {
        assert_eq!(
            parse_stat("42 (a ) tricky (name)\n) S 1 2 3", 42).unwrap(),
            ("a ) tricky (name)\n".into(), 'S')
        );
    }

    #[test]
    fn rejects_malformed_stat_and_wrong_pid() {
        for stat in ["", "42 (unfinished", "42 (name) ", "42 (name) SS", "9 (name) R"] {
            assert_eq!(parse_stat(stat, 42).unwrap_err().kind(), io::ErrorKind::InvalidData);
        }
    }

    #[test]
    fn parses_memory_and_preserves_missing_values() {
        assert_eq!(memory_kib("VmRSS:\t123 kB\n", "VmRSS:").unwrap(), Some(123));
        assert_eq!(memory_kib("Name:\tkthread\n", "VmRSS:").unwrap(), None);
        for value in ["no kB", "-1 kB", "123 MB", "18446744073709551616 kB"] {
            assert!(memory_kib(&format!("VmRSS: {value}"), "VmRSS:").is_err());
        }
    }

    #[test]
    fn table_displays_units_and_unavailable_memory() {
        let mut output = Vec::new();
        write_table(&mut output, &[Process {
            pid: 42, state: 'Z', resident_kib: None, virtual_kib: Some(2048), command: "[worker]".into(),
        }]).unwrap();
        let text = String::from_utf8(output).unwrap();
        assert!(text.contains("RSS (KiB)"));
        assert_eq!(text.lines().nth(1).unwrap().split_whitespace().collect::<Vec<_>>(), ["42", "Z", "-", "2048", "[worker]"]);
    }
}
