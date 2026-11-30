use std::io::{self, Write};
use std::path::Path;
use std::process::ExitCode;

fn run() -> io::Result<()> {
    let args: Vec<_> = std::env::args_os().skip(1).collect();
    if args.len() == 1 && (args[0] == "--help" || args[0] == "-h") {
        return writeln!(io::stdout().lock(), "Usage: mini-ps\nList Linux processes from /proc, sorted by PID.\nMemory is in KiB; '-' means unavailable.\nStates: R running, S sleeping, D disk sleep, T/t stopped, Z zombie, I idle.");
    }
    if !args.is_empty() {
        return Err(io::Error::new(io::ErrorKind::InvalidInput, "unexpected argument; use --help"));
    }
    if !cfg!(target_os = "linux") {
        return Err(io::Error::new(io::ErrorKind::Unsupported, "mini-ps requires Linux procfs"));
    }
    let snapshot = mini_ps::snapshot(Path::new("/proc"))?;
    mini_ps::write_table(io::stdout().lock(), &snapshot.processes)?;
    if snapshot.skipped > 0 {
        eprintln!("mini-ps: skipped {} process(es) that exited, were inaccessible, or had invalid data", snapshot.skipped);
    }
    Ok(())
}

fn main() -> ExitCode {
    match run() {
        Ok(()) => ExitCode::SUCCESS,
        Err(error) if error.kind() == io::ErrorKind::BrokenPipe => ExitCode::SUCCESS,
        Err(error) => {
            eprintln!("mini-ps: {error}");
            ExitCode::FAILURE
        }
    }
}
