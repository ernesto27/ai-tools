// Command gowget is a small wget clone: it downloads files over HTTP(S)
// with retries, resuming, redirects, and a progress display.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// Exit codes follow GNU wget.
const (
	exitOK      = 0
	exitGeneric = 1
	exitParse   = 2
	exitFileIO  = 3
	exitNetwork = 4
	exitTLS     = 5
	exitServer  = 8
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run executes gowget with args and returns the process exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, usageText)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "gowget: %v\nTry 'gowget --help' for more options.\n", err)
		return exitParse
	}
	if opts.showVersion {
		fmt.Fprintf(stdout, "gowget %s\n", version)
		return exitOK
	}
	if opts.inputFile != "" {
		urls, err := readInputFile(opts.inputFile, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "gowget: %s: %v\n", opts.inputFile, err)
			return exitFileIO
		}
		opts.urls = append(opts.urls, urls...)
	}
	if len(opts.urls) == 0 {
		fmt.Fprintf(stderr, "gowget: missing URL\nUsage: gowget [OPTION]... [URL]...\n\nTry 'gowget --help' for more options.\n")
		return exitGeneric
	}

	d, err := newDownloader(opts, stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "gowget: %v\n", err)
		return exitFileIO
	}
	defer d.close()
	return d.downloadAll()
}

// combineExit merges exit codes like wget: apart from 0 and 1, lower codes
// take precedence over higher ones.
func combineExit(current, next int) int {
	switch {
	case next == exitOK:
		return current
	case current == exitOK, current == exitGeneric:
		return next
	case next == exitGeneric:
		return current
	case next < current:
		return next
	default:
		return current
	}
}
