# gowget

A small `wget` clone written in Go that uses only the standard library. It downloads files over HTTP and HTTPS. It can retry, resume partial downloads, follow redirects, and show a progress bar.

## Build

```sh
cd gowget
go build -o gowget .
```

## Usage

```sh
gowget [OPTION]... [URL]...
```

```sh
gowget https://example.com/file.tar.gz            # saves file.tar.gz
gowget -O page.html https://example.com/          # choose the output file
gowget -O - https://example.com/ | less           # write to stdout
gowget -c https://example.com/big.iso             # resume a partial download
gowget -P downloads -i urls.txt                   # download a list of URLs into downloads/
gowget --spider https://example.com/maybe         # check that a URL exists
```

If the URL has no scheme, gowget uses `http://`. Options can appear before or after URLs.

| Option | Description |
| --- | --- |
| `-O`, `--output-document=FILE` | Write every document to FILE (`-` for stdout). FILE is truncated once, and each document is appended to it. |
| `-P`, `--directory-prefix=DIR` | Save files under DIR. |
| `-i`, `--input-file=FILE` | Read URLs from FILE (`-` for stdin). Blank lines and lines starting with `#` are ignored. |
| `-c`, `--continue` | Resume a partially downloaded file with an HTTP `Range` request. If the server ignores the range, the download starts over. |
| `-nc`, `--no-clobber` | Skip a download when its file already exists. |
| `-t`, `--tries=N` | Number of tries (default 20; 0 means unlimited). |
| `-T`, `--timeout=SECONDS` | Network timeout for connecting, waiting for headers, and each read or write (default 900). |
| `-w`, `--waitretry=SECONDS` | Wait between retries: 1s, 2s, 3s, and so on, up to SECONDS (default 10). |
| `-U`, `--user-agent=AGENT` | User-Agent header (default `gowget/VERSION`). |
| `--header=STRING` | Extra request header in `Name: value` form. Can be repeated. |
| `--max-redirect=N` | Maximum number of redirects to follow (default 20). |
| `--no-check-certificate` | Do not verify TLS certificates. |
| `--spider` | Only check that the URL exists. Sends HEAD, and falls back to GET if the server rejects HEAD. |
| `-S`, `--server-response` | Print the server's response headers. |
| `-q`, `--quiet` | Print no output. |
| `-nv`, `--no-verbose` | Print one line per download. |
| `-V`, `--version` / `-h`, `--help` | Print the version or help. |

Like wget:

- The file name comes from the last segment of the URL path, or `index.html` if the path is empty. If the file already exists, gowget saves to `name.1`, `name.2`, and so on.
- Network errors, `408`, `429`, and `5xx` responses are retried. If a transfer is interrupted, the retry resumes from the last byte received.
- A failed request leaves no empty file behind.
- Proxies are read from the `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY` environment variables.
- Credentials in URLs are hidden in log output.

## Exit status

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Generic error (missing or invalid URL) |
| 2 | Invalid command-line option |
| 3 | File I/O error |
| 4 | Network failure |
| 5 | TLS certificate verification failure |
| 8 | The server returned an error response |

When several URLs fail, the lowest non-zero code other than 1 wins, as in wget.

## Tests

```sh
go test ./...
```
