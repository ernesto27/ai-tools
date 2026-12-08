// Package cli parses wget-style arguments and runs a download session.
package cli

import (
	"bufio"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/fetch"
	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"github.com/ernesto27/ai-tools/wget/internal/weburl"
)

// Options holds every parsed command-line setting.
type Options struct {
	URLs []string

	InputFile          string
	OutputDocument     string
	DirectoryPrefix    string
	NoClobber          bool
	Continue           bool
	Timestamping       bool
	Recursive          bool
	Level              int
	levelSet           bool
	PageRequisites     bool
	ConvertLinks       bool
	NoParent           bool
	SpanHosts          bool
	Domains            []string
	Accept             []string
	Reject             []string
	Tries              int
	Timeout            time.Duration
	ConnectTimeout     time.Duration
	Wait               time.Duration
	LimitRate          int64
	UserAgent          string
	Headers            http.Header
	Insecure           bool
	MaxRedirects       int
	Spider             bool
	Quiet              bool
	NoVerbose          bool
	Debug              bool
	ServerResponse     bool
	ContentDisposition bool
	OutputLog          string
	AppendLog          bool
	IgnoreRobots       bool
	NoDirectories      bool
	ForceDirectories   bool
	Help               bool
	Version            bool
}

// DefaultOptions returns the settings wget uses when a flag is absent.
func DefaultOptions() *Options {
	return &Options{
		Level:          5,
		Tries:          20,
		Timeout:        900 * time.Second,
		ConnectTimeout: 60 * time.Second,
		MaxRedirects:   20,
		Headers:        http.Header{},
	}
}

// flagKind describes how a flag consumes arguments.
type flagKind int

const (
	boolFlag flagKind = iota
	valueFlag
)

// flagSpec is one entry of the option table.
type flagSpec struct {
	long    string
	short   string
	kind    flagKind
	apply   func(*Options, string) error
	help    string
	argName string
}

// specs is the ordered option table. The same table drives parsing and the
// generated help text.
func specs() []flagSpec {
	return []flagSpec{
		{long: "output-document", short: "O", kind: valueFlag, argName: "FILE",
			apply: func(o *Options, v string) error { o.OutputDocument = v; return nil },
			help:  "write documents to FILE (use '-' for standard output)"},
		{long: "directory-prefix", short: "P", kind: valueFlag, argName: "DIR",
			apply: func(o *Options, v string) error { o.DirectoryPrefix = v; return nil },
			help:  "save files to DIR"},
		{long: "no-clobber", short: "nc", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.NoClobber = true; return nil },
			help:  "skip downloads that would overwrite existing files"},
		{long: "continue", short: "c", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Continue = true; return nil },
			help:  "resume a partially downloaded file"},
		{long: "timestamping", short: "N", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Timestamping = true; return nil },
			help:  "only download files newer than the local copy"},
		{long: "recursive", short: "r", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Recursive = true; return nil },
			help:  "follow links recursively"},
		{long: "level", short: "l", kind: valueFlag, argName: "N",
			apply: func(o *Options, v string) error {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					return fmt.Errorf("invalid recursion level %q", v)
				}
				if n == 0 {
					n = -1
				}
				o.Level = n
				o.levelSet = true
				return nil
			},
			help: "maximum recursion depth (0 for infinite)"},
		{long: "mirror", short: "m", kind: boolFlag,
			apply: func(o *Options, _ string) error {
				o.Recursive = true
				o.Timestamping = true
				o.Level = -1
				o.levelSet = true
				return nil
			},
			help: "mirror the site (-r -N with unlimited depth)"},
		{long: "page-requisites", short: "p", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.PageRequisites = true; return nil },
			help:  "download images, stylesheets and other page requisites"},
		{long: "convert-links", short: "k", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.ConvertLinks = true; return nil },
			help:  "rewrite links in saved documents to local paths"},
		{long: "no-parent", short: "np", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.NoParent = true; return nil },
			help:  "never ascend above the starting directory"},
		{long: "span-hosts", short: "H", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.SpanHosts = true; return nil },
			help:  "follow links to other hosts"},
		{long: "domains", short: "D", kind: valueFlag, argName: "LIST",
			apply: func(o *Options, v string) error { o.Domains = splitList(v); return nil },
			help:  "comma-separated list of accepted domains"},
		{long: "accept", short: "A", kind: valueFlag, argName: "LIST",
			apply: func(o *Options, v string) error { o.Accept = splitList(v); return nil },
			help:  "comma-separated suffixes or globs to accept"},
		{long: "reject", short: "R", kind: valueFlag, argName: "LIST",
			apply: func(o *Options, v string) error { o.Reject = splitList(v); return nil },
			help:  "comma-separated suffixes or globs to reject"},
		{long: "force-directories", short: "x", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.ForceDirectories = true; return nil },
			help:  "create a hierarchy of directories"},
		{long: "no-directories", short: "nd", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.NoDirectories = true; return nil },
			help:  "save all files in the current directory"},
		{long: "input-file", short: "i", kind: valueFlag, argName: "FILE",
			apply: func(o *Options, v string) error { o.InputFile = v; return nil },
			help:  "read URLs from FILE ('-' for standard input)"},
		{long: "tries", short: "t", kind: valueFlag, argName: "N",
			apply: func(o *Options, v string) error {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					return fmt.Errorf("invalid number of tries %q", v)
				}
				if n == 0 {
					n = -1
				}
				o.Tries = n
				return nil
			},
			help: "number of retries per URL (0 for infinite)"},
		{long: "timeout", short: "T", kind: valueFlag, argName: "SECONDS",
			apply: func(o *Options, v string) error {
				d, err := parseSeconds(v)
				if err != nil {
					return err
				}
				o.Timeout = d
				return nil
			},
			help: "network timeout in seconds"},
		{long: "connect-timeout", kind: valueFlag, argName: "SECONDS",
			apply: func(o *Options, v string) error {
				d, err := parseSeconds(v)
				if err != nil {
					return err
				}
				o.ConnectTimeout = d
				return nil
			},
			help: "connection timeout in seconds"},
		{long: "wait", short: "w", kind: valueFlag, argName: "SECONDS",
			apply: func(o *Options, v string) error {
				d, err := parseSeconds(v)
				if err != nil {
					return err
				}
				o.Wait = d
				return nil
			},
			help: "wait SECONDS between retrievals"},
		{long: "limit-rate", kind: valueFlag, argName: "RATE",
			apply: func(o *Options, v string) error {
				rate, err := parseSize(v)
				if err != nil {
					return err
				}
				o.LimitRate = rate
				return nil
			},
			help: "limit the transfer rate (e.g. 200k)"},
		{long: "user-agent", short: "U", kind: valueFlag, argName: "STRING",
			apply: func(o *Options, v string) error { o.UserAgent = v; return nil },
			help:  "identify as STRING to the server"},
		{long: "header", kind: valueFlag, argName: "HEADER",
			apply: func(o *Options, v string) error {
				name, value, ok := strings.Cut(v, ":")
				if !ok || strings.TrimSpace(name) == "" {
					return fmt.Errorf("invalid header %q (expected \"Name: value\")", v)
				}
				o.Headers.Add(strings.TrimSpace(name), strings.TrimSpace(value))
				return nil
			},
			help: "send an extra HTTP header (repeatable)"},
		{long: "no-check-certificate", kind: boolFlag, argName: "",
			apply: func(o *Options, _ string) error { o.Insecure = true; return nil },
			help:  "do not validate HTTPS certificates"},
		{long: "max-redirect", kind: valueFlag, argName: "N",
			apply: func(o *Options, v string) error {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					return fmt.Errorf("invalid redirect limit %q", v)
				}
				o.MaxRedirects = n
				return nil
			},
			help: "maximum number of redirects to follow"},
		{long: "spider", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Spider = true; return nil },
			help:  "check that URLs exist without downloading them"},
		{long: "content-disposition", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.ContentDisposition = true; return nil },
			help:  "use the server-provided file name"},
		{long: "ignore-robots", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.IgnoreRobots = true; return nil },
			help:  "do not honor robots.txt"},
		{long: "quiet", short: "q", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Quiet = true; return nil },
			help:  "suppress all output"},
		{long: "no-verbose", short: "nv", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.NoVerbose = true; return nil },
			help:  "print only errors and final results"},
		{long: "verbose", short: "v", kind: boolFlag,
			apply: func(o *Options, _ string) error {
				o.NoVerbose = false
				o.Quiet = false
				return nil
			},
			help: "be verbose (default)"},
		{long: "debug", short: "d", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Debug = true; return nil },
			help:  "print debugging output"},
		{long: "server-response", short: "S", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.ServerResponse = true; return nil },
			help:  "print HTTP status codes and headers"},
		{long: "output-file", short: "o", kind: valueFlag, argName: "FILE",
			apply: func(o *Options, v string) error { o.OutputLog = v; return nil },
			help:  "log all output to FILE"},
		{long: "append-output", short: "a", kind: valueFlag, argName: "FILE",
			apply: func(o *Options, v string) error { o.OutputLog = v; o.AppendLog = true; return nil },
			help:  "append all output to FILE"},
		{long: "help", short: "h", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Help = true; return nil },
			help:  "show this help"},
		{long: "version", short: "V", kind: boolFlag,
			apply: func(o *Options, _ string) error { o.Version = true; return nil },
			help:  "show version information"},
	}
}

// Parse converts command-line arguments into Options. It accepts GNU-style
// --long, --long=value, -s, -s value, bundled booleans such as -rnp, and the
// "--" terminator.
func Parse(args []string) (*Options, error) {
	opts := DefaultOptions()
	table := specs()
	byLong := map[string]*flagSpec{}
	byShort := map[string]*flagSpec{}
	for i := range table {
		spec := &table[i]
		byLong[spec.long] = spec
		if spec.short != "" {
			byShort[spec.short] = spec
		}
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			opts.URLs = append(opts.URLs, args[i+1:]...)
			i = len(args)
		case arg == "-" || !strings.HasPrefix(arg, "-"):
			opts.URLs = append(opts.URLs, arg)
		case strings.HasPrefix(arg, "--"):
			name := strings.TrimPrefix(arg, "--")
			value := ""
			hasValue := false
			if before, after, ok := strings.Cut(name, "="); ok {
				name, value, hasValue = before, after, true
			}
			spec, ok := byLong[name]
			if !ok {
				return nil, fmt.Errorf("unrecognized option '--%s'", name)
			}
			if spec.kind == valueFlag {
				if !hasValue {
					i++
					if i >= len(args) {
						return nil, fmt.Errorf("option '--%s' requires an argument", name)
					}
					value = args[i]
				}
			} else if hasValue {
				return nil, fmt.Errorf("option '--%s' does not take an argument", name)
			}
			if err := spec.apply(opts, value); err != nil {
				return nil, err
			}
		default:
			rest := strings.TrimPrefix(arg, "-")
			for rest != "" {
				spec, length := lookupShort(byShort, rest)
				if spec == nil {
					return nil, fmt.Errorf("unrecognized option '-%s'", rest[:1])
				}
				rest = rest[length:]
				if spec.kind == boolFlag {
					if err := spec.apply(opts, ""); err != nil {
						return nil, err
					}
					continue
				}
				value := rest
				if value == "" {
					i++
					if i >= len(args) {
						return nil, fmt.Errorf("option '-%s' requires an argument", spec.short)
					}
					value = args[i]
				}
				if err := spec.apply(opts, value); err != nil {
					return nil, err
				}
				rest = ""
			}
		}
	}

	if opts.Help || opts.Version {
		return opts, nil
	}
	if err := opts.finish(); err != nil {
		return nil, err
	}
	return opts, nil
}

// lookupShort finds the longest registered short option at the start of rest,
// so two-letter wget options like -np are not read as -n -p.
func lookupShort(byShort map[string]*flagSpec, rest string) (*flagSpec, int) {
	if len(rest) >= 2 {
		if spec, ok := byShort[rest[:2]]; ok {
			return spec, 2
		}
	}
	if spec, ok := byShort[rest[:1]]; ok {
		return spec, 1
	}
	return nil, 0
}

// finish validates the parsed options, expands the input file and resolves
// defaults that depend on other flags.
func (o *Options) finish() error {
	if o.InputFile != "" {
		urls, err := readInputFile(o.InputFile)
		if err != nil {
			return err
		}
		o.URLs = append(o.URLs, urls...)
	}
	if len(o.URLs) == 0 {
		return fmt.Errorf("missing URL")
	}
	if o.Quiet {
		o.NoVerbose = true
	}
	if o.Recursive && !o.levelSet {
		o.Level = 5
	}
	if o.NoDirectories && o.OutputDocument != "" {
		return fmt.Errorf("-nd/--no-directories cannot be combined with -O/--output-document")
	}
	for i, raw := range o.URLs {
		parsed, err := weburl.Parse(raw)
		if err != nil {
			return err
		}
		o.URLs[i] = parsed.String()
	}
	return nil
}

// Seeds parses the configured URLs.
func (o *Options) Seeds() ([]*url.URL, error) {
	seeds := make([]*url.URL, 0, len(o.URLs))
	for _, raw := range o.URLs {
		parsed, err := weburl.Parse(raw)
		if err != nil {
			return nil, err
		}
		seeds = append(seeds, parsed)
	}
	return seeds, nil
}

// FetchOptions derives the HTTP client settings from the CLI options. The
// inter-retrieval --wait is handled by the crawler, so it is not forwarded here.
func (o *Options) FetchOptions(logger *logging.Logger) fetch.Options {
	return fetch.Options{
		UserAgent:      o.UserAgent,
		Headers:        o.Headers,
		Timeout:        o.Timeout,
		ConnectTimeout: o.ConnectTimeout,
		Tries:          o.Tries,
		MaxRedirects:   o.MaxRedirects,
		Insecure:       o.Insecure,
		LimitRate:      o.LimitRate,
		ServerResponse: o.ServerResponse,
		Logger:         logger,
	}
}

// splitList splits a comma-separated option value, dropping blanks.
func splitList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// parseSeconds parses a duration expressed in seconds.
func parseSeconds(value string) (time.Duration, error) {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || seconds < 0 {
		return 0, fmt.Errorf("invalid number of seconds %q", value)
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

// parseSize parses a byte count with an optional k/m/g suffix.
func parseSize(value string) (int64, error) {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "inf" || value == "0" {
		return 0, nil
	}
	multiplier := int64(1)
	switch {
	case strings.HasSuffix(value, "k"):
		multiplier, value = 1024, strings.TrimSuffix(value, "k")
	case strings.HasSuffix(value, "m"):
		multiplier, value = 1024*1024, strings.TrimSuffix(value, "m")
	case strings.HasSuffix(value, "g"):
		multiplier, value = 1024*1024*1024, strings.TrimSuffix(value, "g")
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || number < 0 {
		return 0, fmt.Errorf("invalid rate %q", value)
	}
	return int64(number * float64(multiplier)), nil
}

// readInputFile reads one URL per line, skipping blank lines and comments.
func readInputFile(name string) ([]string, error) {
	var reader *os.File
	if name == "-" {
		reader = os.Stdin
	} else {
		file, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		reader = file
	}
	var urls []string
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls = append(urls, line)
	}
	return urls, scanner.Err()
}
