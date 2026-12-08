package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/fetch"
	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"github.com/ernesto27/ai-tools/wget/internal/progress"
	"github.com/ernesto27/ai-tools/wget/internal/webpage"
)

// MaxParsedBody caps how much of a document is kept in memory for link
// extraction.
const MaxParsedBody = 32 << 20

// Options configures a Downloader.
type Options struct {
	// Stdout receives the body for -O -.
	Stdout io.Writer
	// Progress enables the interactive progress bar; it is only drawn on
	// terminals.
	Progress bool
	// Clock is used for log timestamps; nil means time.Now.
	Clock func() time.Time
}

// Downloader retrieves URLs and stores them according to a Saver.
type Downloader struct {
	client        *fetch.Client
	saver         *Saver
	log           *logging.Logger
	opts          Options
	outputWritten bool
}

// New returns a downloader that uses client for HTTP and saver for naming.
func New(client *fetch.Client, saver *Saver, log *logging.Logger, opts Options) *Downloader {
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	return &Downloader{client: client, saver: saver, log: log, opts: opts}
}

// FetchOptions tunes a single retrieval.
type FetchOptions struct {
	// Head issues a HEAD request and does not write a file (-spider).
	Head bool
	// KeepBody retains the response body in Result for link extraction.
	KeepBody bool
}

// Result describes a completed retrieval.
type Result struct {
	URL         *url.URL
	Path        string
	ContentType string
	StatusCode  int
	Size        int64
	Body        []byte
	NotModified bool
	Skipped     bool
	ToStdout    bool
}

// Fetch downloads u. It returns a non-nil error for network failures and for
// HTTP error statuses; a skipped or not-modified file is not an error.
func (d *Downloader) Fetch(ctx context.Context, u *url.URL, opts FetchOptions) (*Result, error) {
	setup := d.saver.Setup()
	d.log.Infof("--%s--  %s", d.opts.Clock().Format("2006-01-02 15:04:05"), u.String())

	candidate := d.saver.Candidate(u, "")
	if candidate == "-" {
		return d.fetchToStdout(ctx, u, opts)
	}

	existing := fileSize(candidate)
	if setup.NoClobber && existing >= 0 {
		d.log.Infof("File '%s' already there; not retrieving.", candidate)
		return &Result{URL: u, Path: candidate, Skipped: true}, nil
	}

	headers := http.Header{}
	resume := setup.Continue && existing > 0
	if resume {
		headers.Set("Range", fmt.Sprintf("bytes=%d-", existing))
		d.log.Infof("Resuming download of '%s' at byte %d.", candidate, existing)
	} else if setup.Timestamping && existing >= 0 {
		if modTime, ok := fileModTime(candidate); ok {
			headers.Set("If-Modified-Since", modTime.UTC().Format(http.TimeFormat))
		}
	}

	method := http.MethodGet
	if opts.Head {
		method = http.MethodHead
	}
	resp, err := d.client.Do(ctx, fetch.Request{URL: u, Method: method, Headers: headers})
	if err != nil {
		return nil, err
	}
	defer resp.Close()

	if opts.Head {
		if resp.StatusCode >= 400 {
			return &Result{URL: u, StatusCode: resp.StatusCode, ContentType: resp.ContentType}, &fetch.HTTPError{
				StatusCode: resp.StatusCode,
				Status:     resp.Status,
				URL:        u.String(),
			}
		}
		d.log.Infof("Remote file exists.")
		return &Result{URL: u, StatusCode: resp.StatusCode, ContentType: resp.ContentType}, nil
	}

	if resp.StatusCode == http.StatusNotModified {
		path := d.saver.Reserve(candidate)
		d.log.Infof("Server file no newer than local file '%s' -- not retrieving.", path)
		return &Result{
			URL:         u,
			Path:        path,
			ContentType: resp.ContentType,
			StatusCode:  resp.StatusCode,
			NotModified: true,
		}, nil
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && resume {
		path := d.saver.Reserve(candidate)
		d.log.Infof("File '%s' is already fully retrieved.", path)
		return &Result{URL: u, Path: path, StatusCode: resp.StatusCode, NotModified: true, Size: existing}, nil
	}
	if resp.StatusCode >= 400 {
		return &Result{URL: u, StatusCode: resp.StatusCode, ContentType: resp.ContentType}, &fetch.HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			URL:        u.String(),
		}
	}

	base := ""
	if setup.ContentDisposition {
		base = resp.Filename()
	}
	path := candidate
	if resume {
		path = d.saver.Reserve(candidate)
	} else {
		path = d.saver.Reserve(d.saver.Candidate(u, base))
	}

	appendMode := resume && resp.StatusCode == http.StatusPartialContent
	concat := setup.OutputDocument != "" && d.outputWritten
	expected := existing
	if appendMode {
		expected = existing + resp.ContentLength
		if resp.ContentLength < 0 {
			expected = -1
		}
	} else {
		expected = resp.ContentLength
		if resume {
			d.log.Infof("Server does not support continued download; restarting.")
		}
	}
	d.logLength(resp, expected, appendMode)

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, &FileError{Path: path, Err: err}
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendMode || concat {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	file, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return nil, &FileError{Path: path, Err: err}
	}

	if concat {
		d.log.Infof("Appending to: '%s'", path)
	} else {
		d.log.Infof("Saving to: '%s'", path)
	}
	started := time.Now()
	written, body, err := d.copyBody(resp, file, expected, opts.KeepBody)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, &FileError{Path: path, Err: err}
	}

	if moment, ok := headerTime(resp.Header, "Last-Modified"); ok {
		_ = os.Chtimes(path, time.Now(), moment)
	}

	finalSize := written
	if appendMode {
		finalSize = existing + written
	}
	elapsed := time.Since(started).Seconds()
	rate := float64(0)
	if elapsed > 0 {
		rate = float64(written) / elapsed
	}
	totalLabel := expected
	if totalLabel < 0 {
		totalLabel = finalSize
	}
	d.log.Infof("%s (%s) - '%s' saved [%d/%d]", d.opts.Clock().Format("2006-01-02 15:04:05"),
		progress.HumanRate(rate), path, finalSize, totalLabel)
	if setup.OutputDocument != "" {
		d.outputWritten = true
	}

	result := &Result{
		URL:         u,
		Path:        path,
		ContentType: resp.ContentType,
		StatusCode:  resp.StatusCode,
		Size:        finalSize,
	}
	if opts.KeepBody {
		result.Body = body
	}
	return result, nil
}

// fetchToStdout streams the response to standard output for -O -.
func (d *Downloader) fetchToStdout(ctx context.Context, u *url.URL, opts FetchOptions) (*Result, error) {
	method := http.MethodGet
	if opts.Head {
		method = http.MethodHead
	} else {
		d.log.Infof("Saving to: 'STDOUT'")
	}
	resp, err := d.client.Do(ctx, fetch.Request{URL: u, Method: method})
	if err != nil {
		return nil, err
	}
	defer resp.Close()
	if resp.StatusCode >= 400 {
		return &Result{URL: u, StatusCode: resp.StatusCode}, &fetch.HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			URL:        u.String(),
		}
	}
	if opts.Head {
		d.log.Infof("Remote file exists.")
		return &Result{URL: u, Path: "-", StatusCode: resp.StatusCode, ContentType: resp.ContentType, ToStdout: true}, nil
	}
	var capture *cappedBuffer
	reader := io.Reader(resp.Body)
	if opts.KeepBody {
		capture = &cappedBuffer{limit: MaxParsedBody}
		reader = io.TeeReader(resp.Body, capture)
	}
	written, err := io.Copy(d.opts.Stdout, reader)
	if err != nil {
		return nil, err
	}
	result := &Result{
		URL:         u,
		Path:        "-",
		ContentType: resp.ContentType,
		StatusCode:  resp.StatusCode,
		Size:        written,
		ToStdout:    true,
	}
	if capture != nil {
		result.Body = capture.Bytes()
	}
	return result, nil
}

// copyBody writes the response body to file, optionally retaining it for
// parsing, and reports the number of bytes written.
func (d *Downloader) copyBody(resp *fetch.Response, file *os.File, total int64, keep bool) (int64, []byte, error) {
	keep = keep && webpage.KindOf(resp.ContentType) != webpage.KindOther
	var capture *cappedBuffer
	reader := io.Reader(resp.Body)
	if keep {
		capture = &cappedBuffer{limit: MaxParsedBody}
		reader = io.TeeReader(resp.Body, capture)
	}
	var writers []io.Writer
	writers = append(writers, file)
	var bar *progress.Bar
	if d.opts.Progress {
		bar = progress.New(d.log.Writer(), total, d.opts.Progress)
		writers = append(writers, bar)
	}
	written, err := io.Copy(io.MultiWriter(writers...), reader)
	if bar != nil {
		bar.Finish()
	}
	if err != nil {
		return written, nil, err
	}
	if capture != nil {
		return written, capture.Bytes(), nil
	}
	return written, nil, nil
}

// logLength prints the wget "Length" line for a response.
func (d *Downloader) logLength(resp *fetch.Response, total int64, appendMode bool) {
	length := ""
	if total >= 0 {
		length = fmt.Sprintf("%d (%s)", total, progress.HumanSize(total))
	} else {
		length = "unspecified"
	}
	kind := resp.ContentType
	if kind == "" {
		kind = "unknown"
	}
	suffix := ""
	if appendMode {
		suffix = " [resume]"
	}
	d.log.Infof("Length: %s [%s]%s", length, kind, suffix)
}

// cappedBuffer keeps at most limit bytes so that a huge page cannot exhaust
// memory while still allowing the whole body to be written to disk.
type cappedBuffer struct {
	buf   bytes.Buffer
	limit int
}

// Write implements io.Writer.
func (b *cappedBuffer) Write(p []byte) (int, error) {
	if remaining := b.limit - b.buf.Len(); remaining > 0 {
		if len(p) <= remaining {
			b.buf.Write(p)
		} else {
			b.buf.Write(p[:remaining])
		}
	}
	return len(p), nil
}

// Bytes returns the retained prefix of the body.
func (b *cappedBuffer) Bytes() []byte { return b.buf.Bytes() }

// FileError reports a local filesystem failure, which maps to exit code 3.
type FileError struct {
	Path string
	Err  error
}

// Error implements error.
func (e *FileError) Error() string { return fmt.Sprintf("%s: %v", e.Path, e.Err) }

// Unwrap exposes the underlying error.
func (e *FileError) Unwrap() error { return e.Err }

// IsFileError reports whether err is a filesystem failure.
func IsFileError(err error) bool {
	var fileErr *FileError
	return errors.As(err, &fileErr)
}

// fileSize returns the size of path or -1 when it does not exist.
func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return -1
	}
	return info.Size()
}

// fileModTime returns the modification time of path.
func fileModTime(path string) (time.Time, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

// headerTime parses an HTTP date header.
func headerTime(header http.Header, key string) (time.Time, bool) {
	value := header.Get(key)
	if value == "" {
		return time.Time{}, false
	}
	moment, err := http.ParseTime(value)
	if err != nil {
		return time.Time{}, false
	}
	return moment, true
}
