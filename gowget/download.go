package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// dlError is a download failure with its wget exit code and retry policy.
type dlError struct {
	code      int
	retryable bool
	msg       string
}

func (e *dlError) Error() string { return e.msg }

func fail(code int, retryable bool, format string, a ...any) *dlError {
	return &dlError{code: code, retryable: retryable, msg: fmt.Sprintf(format, a...)}
}

// output is where one document is written.
type output struct {
	f         *os.File
	name      string // display name; "-" for stdout
	start     int64  // offset where this document begins in f
	written   int64  // bytes of this document already in f
	resetable bool   // whether f can be truncated back to start
	created   bool   // whether gowget created f for this document
}

// reset discards the partial document so it can be fetched from scratch.
func (o *output) reset() error {
	if o.written == 0 {
		return nil
	}
	if !o.resetable {
		return errors.New("cannot restart a partial download written to standard output")
	}
	if err := o.f.Truncate(o.start); err != nil {
		return err
	}
	o.written = 0
	return nil
}

type downloader struct {
	opts       *options
	client     *http.Client
	stdout     io.Writer
	stderr     io.Writer
	log        io.Writer // verbose log; io.Discard when quiet or -nv
	shared     *output   // the -O target, shared by every URL
	sharedUsed bool      // whether a document was already written to shared
	sleep      func(time.Duration)
	terminal   bool
}

func newDownloader(opts *options, stdout, stderr io.Writer) (*downloader, error) {
	d := &downloader{
		opts:     opts,
		stdout:   stdout,
		stderr:   stderr,
		log:      stderr,
		sleep:    time.Sleep,
		terminal: isTerminal(stderr),
	}
	if opts.quiet || opts.noVerbose {
		d.log = io.Discard
	}
	d.client = d.newClient()
	if err := d.openShared(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *downloader) close() {
	if d.shared != nil && d.shared.resetable {
		d.shared.f.Close()
	}
}

// openShared opens the -O destination once, as wget does.
func (d *downloader) openShared() error {
	name := d.opts.outputDocument
	if name == "" || d.opts.spider {
		return nil
	}
	if name == "-" {
		f, _ := d.stdout.(*os.File)
		if f == nil {
			// Not a real file (tests); wrap through a pipe-less writer.
			d.shared = &output{name: "-"}
			return nil
		}
		d.shared = &output{f: f, name: "-"}
		return nil
	}
	if d.opts.directoryPrefix != "" && !filepath.IsAbs(name) {
		name = filepath.Join(d.opts.directoryPrefix, name)
	}
	if d.opts.noClobber {
		if _, err := os.Stat(name); err == nil {
			return nil // handled per URL as "already there"
		}
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if !d.opts.continueDL {
		flags |= os.O_TRUNC
	}
	if dir := filepath.Dir(name); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(name, flags, 0o644)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	d.shared = &output{f: f, name: name, written: fi.Size(), resetable: true}
	return nil
}

// deadlineConn applies an idle read/write timeout to every I/O call.
type deadlineConn struct {
	net.Conn
	timeout time.Duration
}

func (c *deadlineConn) Read(b []byte) (int, error) {
	if err := c.Conn.SetReadDeadline(time.Now().Add(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(b)
}

func (c *deadlineConn) Write(b []byte) (int, error) {
	if err := c.Conn.SetWriteDeadline(time.Now().Add(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(b)
}

func (d *downloader) newClient() *http.Client {
	timeout := d.opts.timeout
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, addr)
		if err != nil || timeout <= 0 {
			return conn, err
		}
		return &deadlineConn{Conn: conn, timeout: timeout}, nil
	}
	tr.ResponseHeaderTimeout = timeout
	tr.TLSHandshakeTimeout = timeout
	// Keep the bytes exactly as served, like wget does.
	tr.DisableCompression = true
	if d.opts.insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // requested by --no-check-certificate
	}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > d.opts.maxRedirect {
				return fmt.Errorf("%d redirections exceeded", d.opts.maxRedirect)
			}
			fmt.Fprintf(d.log, "Location: %s [following]\n", req.URL)
			return nil
		},
	}
}

func (d *downloader) downloadAll() int {
	code := exitOK
	for _, raw := range d.opts.urls {
		code = combineExit(code, d.downloadOne(raw))
	}
	return code
}

// normalizeURL adds a default scheme and rejects unsupported ones.
func normalizeURL(raw string) (*url.URL, error) {
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("missing host")
	}
	return u, nil
}

// fileNameFor derives the local file name from the URL path, like wget.
func fileNameFor(u *url.URL) string {
	p := u.Path
	if p == "" || strings.HasSuffix(p, "/") {
		return "index.html"
	}
	name := path.Base(p)
	if name == "." || name == ".." || name == "/" {
		return "index.html"
	}
	// Never let a decoded name escape the target directory.
	name = strings.NewReplacer("/", "_", "\\", "_", "\x00", "_").Replace(name)
	return name
}

// uniqueName returns name, or name.1, name.2, ... if it already exists.
func uniqueName(name string) string {
	if _, err := os.Lstat(name); errors.Is(err, os.ErrNotExist) {
		return name
	}
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s.%d", name, i)
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}

func (d *downloader) downloadOne(raw string) (code int) {
	u, err := normalizeURL(raw)
	if err != nil {
		fmt.Fprintf(d.stderr, "%s: Invalid URL: %v\n", raw, err)
		return exitGeneric
	}
	if d.opts.spider {
		return d.spider(u)
	}

	out, skip, err := d.prepareOutput(u)
	if err != nil {
		fmt.Fprintf(d.stderr, "gowget: %v\n", err)
		return exitFileIO
	}
	if skip {
		return exitOK
	}
	if out != d.shared {
		defer func() {
			out.f.Close()
			// Like wget, leave no empty file behind for a failed request.
			if out.created && out.written == 0 && code != exitOK {
				os.Remove(out.name)
			}
		}()
	}

	tries := d.opts.tries
	for attempt := 1; ; attempt++ {
		err := d.attempt(u, out, attempt)
		if err == nil {
			return exitOK
		}
		var de *dlError
		if !errors.As(err, &de) {
			de = fail(exitGeneric, false, "%v", err)
		}
		fmt.Fprintf(d.stderr, "%s ERROR: %s.\n", u.Redacted(), de.msg)
		if !de.retryable || (tries != 0 && attempt >= tries) {
			if de.retryable && tries != 0 {
				fmt.Fprintf(d.stderr, "Giving up after %d tries.\n", attempt)
			}
			return de.code
		}
		wait := min(time.Duration(attempt)*time.Second, d.opts.waitRetry)
		if wait > 0 {
			fmt.Fprintf(d.log, "Retrying in %s.\n\n", wait)
			d.sleep(wait)
		} else {
			fmt.Fprint(d.log, "Retrying.\n\n")
		}
	}
}

// prepareOutput picks and opens the destination for u. skip reports that
// the download is unnecessary (for example with --no-clobber).
func (d *downloader) prepareOutput(u *url.URL) (out *output, skip bool, err error) {
	if d.opts.outputDocument != "" {
		if d.shared == nil {
			// --no-clobber with an existing -O file.
			fmt.Fprintf(d.stderr, "File '%s' already there; not retrieving.\n", d.opts.outputDocument)
			return nil, true, nil
		}
		// A new document begins where the previous one ended, except that
		// with -c the existing content counts as part of the first one.
		if d.sharedUsed || !d.opts.continueDL {
			d.shared.start += d.shared.written
			d.shared.written = 0
		}
		d.sharedUsed = true
		return d.shared, false, nil
	}

	name := fileNameFor(u)
	if d.opts.directoryPrefix != "" {
		if err := os.MkdirAll(d.opts.directoryPrefix, 0o755); err != nil {
			return nil, false, err
		}
		name = filepath.Join(d.opts.directoryPrefix, name)
	}

	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	_, statErr := os.Lstat(name)
	exists := statErr == nil
	switch {
	case exists && d.opts.noClobber:
		fmt.Fprintf(d.stderr, "File '%s' already there; not retrieving.\n", name)
		return nil, true, nil
	case d.opts.continueDL:
		// Resume into the existing file (or create it).
	case exists:
		name = uniqueName(name)
		flags |= os.O_EXCL
	default:
		flags |= os.O_EXCL
	}

	f, err := os.OpenFile(name, flags, 0o644)
	if err != nil {
		return nil, false, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, false, err
	}
	created := flags&os.O_EXCL != 0 || !exists
	return &output{f: f, name: name, written: fi.Size(), resetable: true, created: created}, false, nil
}

func (d *downloader) newRequest(method string, u *url.URL) (*http.Request, error) {
	req, err := http.NewRequest(method, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", d.opts.userAgent)
	req.Header.Set("Accept", "*/*")
	for _, h := range d.opts.headers {
		k, v, _ := strings.Cut(h, ":")
		req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
	}
	return req, nil
}

// classify maps a transport error to a wget exit code.
func classify(err error) *dlError {
	var certErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	if errors.As(err, &certErr) || errors.As(err, &unknownAuth) || errors.As(err, &hostErr) {
		return fail(exitTLS, false, "TLS certificate verification failed: %v", err)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && strings.Contains(urlErr.Err.Error(), "redirections exceeded") {
		return fail(exitServer, false, "%v", urlErr.Err)
	}
	if errors.As(err, &urlErr) {
		err = urlErr.Err // the URL is already printed with the error
	}
	return fail(exitNetwork, true, "%v", err)
}

// retryableStatus reports whether a server error is worth retrying.
func retryableStatus(code int) bool {
	return code == http.StatusRequestTimeout || code == http.StatusTooManyRequests || code >= 500
}

func (d *downloader) printHeaders(resp *http.Response) {
	if !d.opts.serverResponse || d.opts.quiet {
		return
	}
	fmt.Fprintf(d.stderr, "  %s %s\n", resp.Proto, resp.Status)
	keys := slices.Sorted(maps.Keys(resp.Header))
	for _, k := range keys {
		for _, v := range resp.Header[k] {
			fmt.Fprintf(d.stderr, "  %s: %s\n", k, v)
		}
	}
}

func (d *downloader) attempt(u *url.URL, out *output, attempt int) error {
	started := time.Now()
	fmt.Fprintf(d.log, "--%s--  %s\n", started.Format("2006-01-02 15:04:05"), u.Redacted())

	req, err := d.newRequest(http.MethodGet, u)
	if err != nil {
		return fail(exitGeneric, false, "%v", err)
	}
	resumeFrom := out.written
	if resumeFrom > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeFrom))
	}

	fmt.Fprint(d.log, "HTTP request sent, awaiting response... ")
	resp, err := d.client.Do(req)
	if err != nil {
		fmt.Fprintln(d.log)
		return classify(err)
	}
	defer resp.Body.Close()
	fmt.Fprintln(d.log, resp.Status)
	d.printHeaders(resp)

	total := resp.ContentLength // -1 when unknown
	switch {
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && resumeFrom > 0:
		fmt.Fprint(d.log, "\n    The file is already fully retrieved; nothing to do.\n\n")
		return nil
	case resp.StatusCode == http.StatusPartialContent && resumeFrom > 0:
		start, ok := contentRangeStart(resp.Header.Get("Content-Range"))
		if !ok || start != resumeFrom {
			if err := out.reset(); err != nil {
				return fail(exitFileIO, false, "%v", err)
			}
			return fail(exitServer, true, "server returned an unexpected range %q", resp.Header.Get("Content-Range"))
		}
		if total >= 0 {
			total += resumeFrom
		}
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		if resumeFrom > 0 {
			if attempt == 1 && d.opts.continueDL {
				fmt.Fprintln(d.log, "Server ignored the range request; restarting the download.")
			}
			if err := out.reset(); err != nil {
				return fail(exitFileIO, false, "%v", err)
			}
		}
	default:
		return fail(exitServer, retryableStatus(resp.StatusCode), "%s", resp.Status)
	}

	d.logLength(resp, total, out.written)
	if out.name == "-" {
		fmt.Fprint(d.log, "Saving to: 'STDOUT'\n\n")
	} else {
		fmt.Fprintf(d.log, "Saving to: '%s'\n\n", out.name)
	}

	var dst io.Writer = d.stdout
	if out.f != nil {
		dst = out.f
	}
	progress := newProgress(d.stderr, filepath.Base(out.name), out.written, total, d.terminal && d.log != io.Discard)
	n, copyErr := io.Copy(io.MultiWriter(writerFunc(func(b []byte) (int, error) {
		m, err := dst.Write(b)
		out.written += int64(m)
		if err != nil {
			return m, &fileWriteError{err}
		}
		return m, nil
	}), progress), resp.Body)
	progress.finish()

	if copyErr != nil {
		var fwe *fileWriteError
		if errors.As(copyErr, &fwe) {
			return fail(exitFileIO, false, "cannot write to '%s': %v", out.name, fwe.err)
		}
		return fail(exitNetwork, true, "read error at byte %d: %v", out.written, copyErr)
	}

	elapsed := time.Since(started)
	finished := time.Now().Format("2006-01-02 15:04:05")
	totalText := strconv.FormatInt(out.written, 10)
	if total >= 0 {
		totalText += "/" + strconv.FormatInt(total, 10)
	}
	fmt.Fprintf(d.log, "%s (%s) - '%s' saved [%s]\n\n", finished, humanRate(n, elapsed), displayName(out.name), totalText)
	if d.opts.noVerbose && !d.opts.quiet {
		fmt.Fprintf(d.stderr, "%s URL:%s [%s] -> \"%s\" [%d]\n", finished, u.Redacted(), totalText, displayName(out.name), attempt)
	}
	return nil
}

func displayName(name string) string {
	if name == "-" {
		return "STDOUT"
	}
	return name
}

func (d *downloader) logLength(resp *http.Response, total, already int64) {
	ctype := resp.Header.Get("Content-Type")
	if ctype != "" {
		ctype = " [" + ctype + "]"
	}
	switch {
	case total < 0:
		fmt.Fprintf(d.log, "Length: unspecified%s\n", ctype)
	case already > 0:
		fmt.Fprintf(d.log, "Length: %d (%s), %d (%s) remaining%s\n", total, humanSize(total), total-already, humanSize(total-already), ctype)
	default:
		fmt.Fprintf(d.log, "Length: %d (%s)%s\n", total, humanSize(total), ctype)
	}
}

// contentRangeStart parses the first byte offset of "bytes START-END/SIZE".
func contentRangeStart(v string) (int64, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(v), "bytes ")
	if !ok {
		return 0, false
	}
	startText, _, ok := strings.Cut(rest, "-")
	if !ok {
		return 0, false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(startText), 10, 64)
	return start, err == nil
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }

// fileWriteError marks a local write failure inside io.Copy.
type fileWriteError struct{ err error }

func (e *fileWriteError) Error() string { return e.err.Error() }

// spider checks that u exists without downloading its body.
func (d *downloader) spider(u *url.URL) int {
	fmt.Fprintf(d.log, "Spider mode enabled. Check if remote file exists.\n--%s--  %s\n", time.Now().Format("2006-01-02 15:04:05"), u.Redacted())
	tries := d.opts.tries
	for attempt := 1; ; attempt++ {
		code, err := d.spiderOnce(u)
		if err == nil {
			fmt.Fprint(d.log, "Remote file exists.\n\n")
			return exitOK
		}
		fmt.Fprintf(d.stderr, "%s ERROR: %s.\n", u.Redacted(), err.msg)
		if !err.retryable || (tries != 0 && attempt >= tries) {
			if code == http.StatusNotFound {
				fmt.Fprint(d.stderr, "Remote file does not exist -- broken link!!!\n")
			}
			return err.code
		}
		if wait := min(time.Duration(attempt)*time.Second, d.opts.waitRetry); wait > 0 {
			d.sleep(wait)
		}
	}
}

func (d *downloader) spiderOnce(u *url.URL) (int, *dlError) {
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req, err := d.newRequest(method, u)
		if err != nil {
			return 0, fail(exitGeneric, false, "%v", err)
		}
		resp, err := d.client.Do(req)
		if err != nil {
			return 0, classify(err)
		}
		resp.Body.Close()
		d.printHeaders(resp)
		// Some servers reject HEAD; fall back to GET without reading the body.
		if method == http.MethodHead && (resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotImplemented) {
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp.StatusCode, nil
		}
		return resp.StatusCode, fail(exitServer, retryableStatus(resp.StatusCode), "%s", resp.Status)
	}
	return 0, fail(exitServer, false, "server rejected HEAD and GET")
}
