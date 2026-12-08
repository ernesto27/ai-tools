# wget (Go)

A wget clone written in Go with no third-party dependencies. It downloads files over HTTP and
HTTPS, resumes partial transfers, mirrors sites recursively, and rewrites saved pages for offline
browsing.

## Features

- Single downloads with wget-style output and `Length`/`Saving to`/`saved` lines.
- `-c/--continue`: resume with `Range`, restarting when the server ignores the range.
- `-N/--timestamping`: conditional requests with `If-Modified-Since`.
- `-nc/--no-clobber`, `-O/--output-document` (including `-` for stdout), `-P/--directory-prefix`.
- `--content-disposition` to honor server-provided file names, with path traversal protection.
- `-r/--recursive` with `-l/--level`, BFS traversal, host scoping and de-duplication.
- `-p/--page-requisites`: images, stylesheets, iframe/video sources, `srcset` candidates, inline
  styles and CSS `url()`/`@import` references.
- `-np/--no-parent`, `-H/--span-hosts`, `-D/--domains`, `-A/--accept`, `-R/--reject`.
- `-k/--convert-links`: rewrites saved HTML and CSS to relative local paths.
- `-m/--mirror`: recursion with timestamping and unlimited depth.
- robots.txt enforcement (including `Allow`/`Disallow` precedence and wildcards) until
  `--ignore-robots`.
- Retries with exponential backoff for network failures, `408`, `429` and `5xx` responses.
- `--limit-rate`, `--timeout`, `--connect-timeout`, `-w/--wait`, `-U/--user-agent`, repeatable
  `--header`, `--no-check-certificate`, `--max-redirect`.
- `--spider` existence checks, `-S/--server-response`, `-i/--input-file`, `-o`/`-a` logs.
- wget exit codes: `0` success, `1` generic, `2` usage, `3` file I/O, `4` network, `5` TLS,
  `8` server error.

## Build

```sh
go build -o wget ./cmd/wget
```

The module targets Go 1.26 and uses only the standard library.

## Usage

```sh
# Download a file
wget https://example.com/file.tar.gz

# Resume a partial download into a specific file
wget -c -O archive.zip https://example.com/archive.zip

# Download a list of URLs into a directory
wget -P downloads -i urls.txt

# Mirror a documentation tree for offline reading
wget -r -l 3 -p -k -P mirror https://example.com/docs/

# Full mirror, keeping timestamps and converting links
wget --mirror --convert-links https://example.com/

# Check that a URL exists without downloading it
wget --spider https://example.com/page.html
```

Run `wget --help` for the complete option list.

## Layout

| Package             | Responsibility                                              |
| ------------------- | ----------------------------------------------------------- |
| `cmd/wget`          | Entry point and signal handling.                            |
| `internal/cli`      | Option parsing, help text, session wiring, exit codes.      |
| `internal/fetch`    | HTTP client, retries, redirects, rate limiting, robots.txt. |
| `internal/download` | File naming, resume, timestamping, no-clobber, progress.    |
| `internal/crawl`    | BFS traversal, scope filters, requisites, link conversion.  |
| `internal/webpage`  | Tolerant HTML/CSS scanning and link rewriting.              |
| `internal/weburl`   | URL normalization, local path mapping, filters.             |
| `internal/progress` | Terminal progress bars and human-readable sizes.            |
| `internal/logging`  | Leveled, serialized log output.                             |

## Behavior notes

- With `-r`, files are saved under `HOST/PATH`, matching wget's default recursive layout. Use
  `-nd` to flatten the tree. A plain download saves only the base name.
- `-l 1` retrieves only the seed URLs; `-l 2` also retrieves the pages they link to. `-l 0` means
  unlimited, and `-m` implies unlimited depth.
- Page requisites are downloaded when `-p` is given, whether or not `-r` is used. Requisites never
  count against the recursion depth, and they do not cause `<a href>` links to be followed.
- Two URLs that map to the same file name are saved with numeric suffixes (`file.txt.1`), so a
  crawl never overwrites its own output.
- Only HTTP and HTTPS are supported; URLs without a scheme default to `http://`.

## Limitations

- No FTP, no HTTP/1.0 keep-alive tricks, no cookie jar, no authentication options, and no
  `--post-data`.
- JavaScript is not executed, so links generated at runtime are not discovered.
- `-k` rewrites links to downloaded files; references to resources that were not downloaded are
  left untouched.

## Tests

```sh
gofmt -l cmd internal
go vet ./...
go test ./...
```

The test suite uses `httptest` servers only; no network access is required.
