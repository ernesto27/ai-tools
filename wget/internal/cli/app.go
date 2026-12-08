package cli

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/crawl"
	"github.com/ernesto27/ai-tools/wget/internal/download"
	"github.com/ernesto27/ai-tools/wget/internal/fetch"
	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"github.com/ernesto27/ai-tools/wget/internal/progress"
)

// Version is the CLI version reported by --version.
const Version = "0.1.0"

// Exit codes, matching the values wget documents.
const (
	ExitOK          = 0
	ExitGeneric     = 1
	ExitUsage       = 2
	ExitFileIO      = 3
	ExitNetwork     = 4
	ExitSSL         = 5
	ExitServerError = 8
)

// Run executes one download session and returns the process exit code.
func Run(ctx context.Context, opts *Options, stdout, stderr io.Writer) int {
	if opts.Help {
		fmt.Fprint(stdout, Usage())
		return ExitOK
	}
	if opts.Version {
		fmt.Fprintf(stdout, "wget-go %s\nA wget clone implemented in Go with no external dependencies.\n", Version)
		return ExitOK
	}

	logWriter := stderr
	var logFile *os.File
	if opts.OutputLog != "" {
		flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if opts.AppendLog {
			flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		}
		file, err := os.OpenFile(opts.OutputLog, flags, 0o644)
		if err != nil {
			fmt.Fprintf(stderr, "wget: %v\n", err)
			return ExitFileIO
		}
		logFile = file
		defer logFile.Close()
		logWriter = file
	}
	log := logging.New(logWriter, logLevel(opts))

	seeds, err := opts.Seeds()
	if err != nil {
		log.Errorf("wget: %v", err)
		return ExitUsage
	}
	if opts.DirectoryPrefix != "" {
		if err := os.MkdirAll(opts.DirectoryPrefix, 0o755); err != nil {
			log.Errorf("wget: %v", err)
			return ExitFileIO
		}
	}

	client := fetch.New(opts.FetchOptions(log))
	defer client.Close()

	structured := (opts.Recursive || opts.ForceDirectories) && !opts.NoDirectories
	saver := download.NewSaver(download.Setup{
		DirectoryPrefix:    opts.DirectoryPrefix,
		Recursive:          structured,
		NoDirectories:      opts.NoDirectories,
		NoClobber:          opts.NoClobber,
		Continue:           opts.Continue,
		Timestamping:       opts.Timestamping,
		ContentDisposition: opts.ContentDisposition,
		OutputDocument:     opts.OutputDocument,
	})
	interactive := logFile == nil && progress.IsTerminal(stderr)
	downloader := download.New(client, saver, log, download.Options{
		Stdout:   stdout,
		Progress: interactive && !opts.Quiet && !opts.NoVerbose,
	})

	crawler := crawl.New(downloader, client, log, crawl.Options{
		Recursive:      opts.Recursive,
		MaxDepth:       opts.Level,
		PageRequisites: opts.PageRequisites,
		ConvertLinks:   opts.ConvertLinks,
		NoParent:       opts.NoParent,
		SpanHosts:      opts.SpanHosts,
		Domains:        opts.Domains,
		Accept:         opts.Accept,
		Reject:         opts.Reject,
		IgnoreRobots:   opts.IgnoreRobots,
		Spider:         opts.Spider,
		Wait:           opts.Wait,
	})

	started := time.Now()
	stats, runErr := crawler.Run(ctx, seeds)
	elapsed := time.Since(started)

	if opts.Recursive || opts.PageRequisites || opts.Spider || len(seeds) > 1 {
		log.Infof("")
		log.Infof("FINISHED --%s--", time.Now().Format("2006-01-02 15:04:05"))
		log.Infof("Total wall clock time: %s", progress.HumanDuration(elapsed))
		log.Infof("Downloaded: %s in %s (%s)", stats.Summary(), progress.HumanDuration(elapsed), averageRate(stats.Bytes, elapsed))
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		log.Errorf("Interrupted.")
		return ExitGeneric
	}
	if runErr != nil {
		return failureExitCode(crawler.Failures())
	}
	return ExitOK
}

// logLevel maps the verbosity flags to a logger level.
func logLevel(opts *Options) logging.Level {
	switch {
	case opts.Quiet:
		return logging.Quiet
	case opts.Debug:
		return logging.Debug
	case opts.NoVerbose:
		return logging.Error
	default:
		return logging.Info
	}
}

// averageRate formats the mean transfer rate of the session.
func averageRate(bytes int64, elapsed time.Duration) string {
	if elapsed <= 0 {
		return progress.HumanRate(0)
	}
	return progress.HumanRate(float64(bytes) / elapsed.Seconds())
}

// isTLSError reports whether err came from certificate or handshake validation.
func isTLSError(err error) bool {
	var verifyErr *tls.CertificateVerificationError
	if errors.As(err, &verifyErr) {
		return true
	}
	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthority) {
		return true
	}
	var hostnameErr x509.HostnameError
	if errors.As(err, &hostnameErr) {
		return true
	}
	var recordErr tls.RecordHeaderError
	return errors.As(err, &recordErr)
}

// failureExitCode maps crawl failures to wget's documented exit codes. Server
// errors win over local file errors, which win over network errors.
func failureExitCode(failures []error) int {
	if len(failures) == 0 {
		return ExitGeneric
	}
	code := ExitGeneric
	for _, err := range failures {
		var httpErr *fetch.HTTPError
		if errors.As(err, &httpErr) {
			if httpErr.StatusCode >= 500 {
				return ExitServerError
			}
			code = ExitGeneric
			continue
		}
		if download.IsFileError(err) {
			if code != ExitServerError {
				code = ExitFileIO
			}
			continue
		}
		if isTLSError(err) {
			if code != ExitFileIO {
				code = ExitSSL
			}
			continue
		}
		if code == ExitGeneric {
			code = ExitNetwork
		}
	}
	return code
}
