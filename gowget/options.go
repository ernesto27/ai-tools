package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const version = "0.1.0"

// options holds the parsed command-line configuration.
type options struct {
	outputDocument  string
	directoryPrefix string
	inputFile       string
	userAgent       string
	headers         []string
	tries           int
	timeout         time.Duration
	waitRetry       time.Duration
	continueDL      bool
	noClobber       bool
	quiet           bool
	noVerbose       bool
	serverResponse  bool
	spider          bool
	insecure        bool
	maxRedirect     int
	showVersion     bool
	urls            []string
}

// headerList collects repeated --header values.
type headerList []string

func (h *headerList) String() string     { return strings.Join(*h, ", ") }
func (h *headerList) Set(v string) error { *h = append(*h, v); return nil }

const usageText = `Usage: gowget [OPTION]... [URL]...

Download files over HTTP and HTTPS.

Options:
  -O, --output-document=FILE  write documents to FILE ('-' for stdout)
  -P, --directory-prefix=DIR  save files to DIR/
  -i, --input-file=FILE       download URLs listed in FILE ('-' for stdin)
  -c, --continue              resume getting a partially-downloaded file
      --no-clobber, -nc       skip downloads that would overwrite existing files
  -t, --tries=N               set number of tries to N (0 = unlimited, default 20)
  -T, --timeout=SECONDS       set the network timeout (default 900)
  -w, --waitretry=SECONDS     wait up to SECONDS between retries (default 10)
  -U, --user-agent=AGENT      identify as AGENT instead of gowget/VERSION
      --header=STRING         insert STRING among the headers (repeatable)
      --max-redirect=N        maximum redirections allowed per page (default 20)
      --no-check-certificate  don't validate the server's certificate
      --spider                don't download anything, only check URLs exist
  -S, --server-response       print server response headers
  -q, --quiet                 quiet (no output)
  -nv, --no-verbose           print only one line per download
  -V, --version               display the version and exit
  -h, --help                  print this help

Exit status: 0 success, 1 generic error, 2 parse error, 3 file I/O error,
4 network failure, 5 TLS verification failure, 8 server error response.
`

// errHelp signals that --help was requested.
var errHelp = errors.New("help requested")

// parseArgs parses wget-style arguments. Options and URLs may be interleaved.
func parseArgs(args []string) (*options, error) {
	o := &options{}
	var headers headerList
	var timeoutSec, waitSec float64

	fs := flag.NewFlagSet("gowget", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	str := func(p *string, def string, names ...string) {
		for _, n := range names {
			fs.StringVar(p, n, def, "")
		}
	}
	boolean := func(p *bool, names ...string) {
		for _, n := range names {
			fs.BoolVar(p, n, false, "")
		}
	}
	integer := func(p *int, def int, names ...string) {
		for _, n := range names {
			fs.IntVar(p, n, def, "")
		}
	}
	float := func(p *float64, def float64, names ...string) {
		for _, n := range names {
			fs.Float64Var(p, n, def, "")
		}
	}

	str(&o.outputDocument, "", "O", "output-document")
	str(&o.directoryPrefix, "", "P", "directory-prefix")
	str(&o.inputFile, "", "i", "input-file")
	str(&o.userAgent, "gowget/"+version, "U", "user-agent")
	fs.Var(&headers, "header", "")
	integer(&o.tries, 20, "t", "tries")
	integer(&o.maxRedirect, 20, "max-redirect")
	float(&timeoutSec, 900, "T", "timeout")
	float(&waitSec, 10, "w", "waitretry")
	boolean(&o.continueDL, "c", "continue")
	boolean(&o.noClobber, "nc", "no-clobber")
	boolean(&o.quiet, "q", "quiet")
	boolean(&o.noVerbose, "nv", "no-verbose")
	boolean(&o.serverResponse, "S", "server-response")
	boolean(&o.spider, "spider")
	boolean(&o.insecure, "no-check-certificate")
	boolean(&o.showVersion, "V", "version")
	var help bool
	boolean(&help, "h", "help")

	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, errHelp
			}
			return nil, err
		}
		rest = fs.Args()
		if len(rest) == 0 {
			break
		}
		// A bare "--" ends option parsing: everything after it is a URL.
		if rest[0] == "--" {
			o.urls = append(o.urls, rest[1:]...)
			break
		}
		o.urls = append(o.urls, rest[0])
		rest = rest[1:]
	}

	if help {
		return nil, errHelp
	}
	if o.tries < 0 {
		return nil, fmt.Errorf("invalid value %d for --tries", o.tries)
	}
	if o.maxRedirect < 0 {
		return nil, fmt.Errorf("invalid value %d for --max-redirect", o.maxRedirect)
	}
	if timeoutSec < 0 || waitSec < 0 {
		return nil, errors.New("timeout and waitretry must not be negative")
	}
	for _, h := range headers {
		if !strings.Contains(h, ":") {
			return nil, fmt.Errorf("invalid header %q: expected 'Name: value'", h)
		}
	}
	if o.continueDL && o.noClobber {
		return nil, errors.New("--continue and --no-clobber can't be used together")
	}
	o.headers = headers
	o.timeout = time.Duration(timeoutSec * float64(time.Second))
	o.waitRetry = time.Duration(waitSec * float64(time.Second))
	return o, nil
}

// readInputFile returns the non-empty, non-comment lines of an URL list.
func readInputFile(path string, stdin io.Reader) ([]string, error) {
	var r io.Reader = stdin
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	var urls []string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls = append(urls, line)
	}
	return urls, sc.Err()
}
