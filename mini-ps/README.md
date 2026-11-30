# mini-ps — Linux Process Inspector

A small Rust `ps` built with the standard library. Reads `/proc/<pid>/stat`,
`cmdline`, and `status` to print processes in ascending PID order.

```sh
cd mini-ps
cargo run --release
cargo run -- --help
cargo test
```

Requires Rust/Cargo and Linux with `/proc` mounted. No crates to download.

```text
    PID STATE    RSS (KiB)    VSZ (KiB)  COMMAND
      1     S        16384        65536  /sbin/init
     42     R         2048         8192  mini-ps
```

RSS is resident physical memory (`VmRSS`); VSZ is virtual address space
(`VmSize`). Both are in KiB, as reported by procfs's `kB` fields. A dash means
the field is absent, common for kernel threads and zombies; it does not mean
zero. Common states: R running, S sleeping, D disk sleep, T stopped, t tracing
stop, Z zombie, I idle. Other kernel state letters are displayed as supplied.

`cmdline` arguments are separated by NUL bytes. They are joined with spaces
for display, so the output is not a shell command to copy and execute. Invalid
UTF-8 is replaced and control characters are changed to spaces to keep each
process on one safe terminal line. Empty command lines use `[process name]`.

The parser locates the last closing parenthesis in `stat`: process names can
contain spaces and parentheses, so splitting the entire file on whitespace
would misidentify the state. Each read returns `io::Result`; the scan skips
individual processes that exit, become inaccessible, or provide invalid data,
then reports a skipped count on stderr. Failure to enumerate `/proc` is fatal.
The three files are read independently, so this is a best-effort snapshot, not
an atomic view; process state/memory can change between reads, and PID reuse
can occur. Visibility depends on procfs mount settings and permissions.

`src/lib.rs` separates parsing, collection, and table formatting. Tests cover
unusual names, malformed fields, missing memory, non-UTF-8 commands, incomplete
process directories, sorting, and the CLI against live Linux procfs.
