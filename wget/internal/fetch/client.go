// Package fetch performs HTTP requests with the retry, redirect and
// server-response behavior wget users expect.
package fetch

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ernesto27/ai-tools/wget/internal/logging"
	"github.com/ernesto27/ai-tools/wget/internal/weburl"
)

// DefaultUserAgent identifies the client when no override is configured.
const DefaultUserAgent = "wget-go/0.1"

// Options configures a Client. Durations of zero fall back to wget-like
// defaults; negative retry counts mean unlimited attempts.
type Options struct {
	UserAgent      string
	Headers        http.Header
	Timeout        time.Duration
	ConnectTimeout time.Duration
	Tries          int
	Wait           time.Duration
	Backoff        time.Duration
	MaxRedirects   int
	Insecure       bool
	LimitRate      int64
	ServerResponse bool
	Logger         *logging.Logger
}

// Request describes one retrieval.
type Request struct {
	URL     *url.URL
	Method  string
	Headers http.Header
}

// Response is an open HTTP response. The caller must close Body.
type Response struct {
	StatusCode    int
	Status        string
	Header        http.Header
	Body          io.ReadCloser
	URL           *url.URL
	ContentLength int64
	ContentType   string
}

// Close releases the response body.
func (r *Response) Close() error {
	if r == nil || r.Body == nil {
		return nil
	}
	return r.Body.Close()
}

// HTTPError reports a non-success status. Callers use it to decide the process
// exit status: 5xx is a server error, everything else a generic failure.
type HTTPError struct {
	StatusCode int
	Status     string
	URL        string
}

// Error implements error.
func (e *HTTPError) Error() string {
	return fmt.Sprintf("%s: %s", e.URL, e.Status)
}

// Client is an HTTP client with wget-style retry semantics. It is safe for
// concurrent use.
type Client struct {
	http      *http.Client
	transport *http.Transport
	opts      Options
	log       *logging.Logger
}

// New builds a client from opts.
func New(opts Options) *Client {
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 900 * time.Second
	}
	if opts.ConnectTimeout <= 0 {
		opts.ConnectTimeout = 60 * time.Second
	}
	if opts.Tries == 0 {
		opts.Tries = 20
	}
	if opts.Backoff <= 0 {
		opts.Backoff = time.Second
	}
	if opts.MaxRedirects <= 0 {
		opts.MaxRedirects = 20
	}
	log := opts.Logger
	if log == nil {
		log = logging.New(io.Discard, logging.Quiet)
	}

	dialer := &net.Dialer{Timeout: opts.ConnectTimeout, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   opts.ConnectTimeout,
		ResponseHeaderTimeout: opts.Timeout,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: opts.Insecure},
	}

	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= opts.MaxRedirects {
				return fmt.Errorf("stopped after %d redirects", opts.MaxRedirects)
			}
			log.Verbosef("Location: %s [following]", req.URL.String())
			return nil
		},
	}
	return &Client{http: client, transport: transport, opts: opts, log: log}
}

// Options returns the effective options, with defaults applied.
func (c *Client) Options() Options { return c.opts }

// Close releases idle connections.
func (c *Client) Close() { c.transport.CloseIdleConnections() }

// Do performs the request, retrying network failures and retryable statuses.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	attempt := 0
	for {
		attempt++
		resp, err := c.attempt(ctx, method, req)
		if err == nil && !retryableStatus(resp.StatusCode) {
			return resp, nil
		}
		if ctx.Err() != nil {
			if resp != nil {
				_ = resp.Close()
			}
			return nil, ctx.Err()
		}
		if err != nil && !retryableError(err) {
			return nil, err
		}
		if c.opts.Tries > 0 && attempt >= c.opts.Tries {
			if err != nil {
				return nil, fmt.Errorf("%s: giving up after %d attempts: %w", req.URL, attempt, err)
			}
			return resp, nil
		}
		delay := c.retryDelay(attempt)
		if err != nil {
			c.log.Errorf("%s: %v", req.URL, err)
		} else {
			c.log.Errorf("%s: %s", req.URL, resp.Status)
		}
		c.log.Infof("Retrying in %s (%d/%s).", delay, attempt+1, triesLabel(c.opts.Tries))
		_ = resp.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
}

// attempt performs a single HTTP round trip.
func (c *Client) attempt(ctx context.Context, method string, req Request) (*Response, error) {
	httpReq, err := http.NewRequestWithContext(ctx, method, req.URL.String(), nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("User-Agent", c.opts.UserAgent)
	httpReq.Header.Set("Accept", "*/*")
	httpReq.Header.Set("Accept-Encoding", "identity")
	for key, values := range c.opts.Headers {
		for _, value := range values {
			httpReq.Header.Add(key, value)
		}
	}
	for key, values := range req.Headers {
		for _, value := range values {
			httpReq.Header.Set(key, value)
		}
	}
	if c.opts.ServerResponse {
		c.log.Infof("  %s %s", method, httpReq.URL.Redacted())
	}

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	if c.opts.ServerResponse {
		logServerResponse(c.log, httpResp)
	}

	body := io.ReadCloser(httpResp.Body)
	if c.opts.LimitRate > 0 {
		body = &rateReader{body: httpResp.Body, rate: c.opts.LimitRate}
	}
	finalURL := req.URL
	if httpResp.Request != nil && httpResp.Request.URL != nil {
		finalURL = weburl.Normalize(httpResp.Request.URL)
	}
	contentType := httpResp.Header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err == nil {
		contentType = mediaType
	}
	length := httpResp.ContentLength
	if length < 0 {
		length = -1
	}
	return &Response{
		StatusCode:    httpResp.StatusCode,
		Status:        httpResp.Status,
		Header:        httpResp.Header,
		Body:          body,
		URL:           finalURL,
		ContentLength: length,
		ContentType:   contentType,
	}, nil
}

// Filename returns the file name advertised by Content-Disposition, if any.
func (r *Response) Filename() string {
	return ContentDispositionFilename(r.Header.Get("Content-Disposition"))
}

// retryableStatus reports whether a status code warrants another attempt.
func retryableStatus(status int) bool {
	return status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500
}

// retryableError reports whether an error is transient. Context cancellation and
// permanent URL errors are not retried.
func retryableError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Timeout() || isNetworkError(urlErr.Err)
	}
	return isNetworkError(err)
}

func isNetworkError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr)
}

// retryDelay computes the wait before attempt+1.
func (c *Client) retryDelay(attempt int) time.Duration {
	if c.opts.Wait > 0 {
		return c.opts.Wait
	}
	delay := c.opts.Backoff
	for i := 1; i < attempt && delay < 30*time.Second; i++ {
		delay *= 2
	}
	if delay > 30*time.Second {
		delay = 30 * time.Second
	}
	return delay
}

func triesLabel(tries int) string {
	if tries <= 0 {
		return "inf"
	}
	return strconv.Itoa(tries)
}

// logServerResponse prints the status line and headers, as wget -S does.
func logServerResponse(log *logging.Logger, resp *http.Response) {
	log.Infof("  %s", resp.Status)
	keys := make([]string, 0, len(resp.Header))
	for key := range resp.Header {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		for _, value := range resp.Header[key] {
			log.Infof("  %s: %s", key, value)
		}
	}
}

// rateReader throttles reads to LimitRate bytes per second.
type rateReader struct {
	body  io.ReadCloser
	rate  int64
	start time.Time
	read  int64
}

// Read implements io.Reader, sleeping when the transfer runs ahead of the
// configured rate.
func (r *rateReader) Read(p []byte) (int, error) {
	if r.start.IsZero() {
		r.start = time.Now()
	}
	n, err := r.body.Read(p)
	r.read += int64(n)
	elapsed := time.Since(r.start)
	want := time.Duration(float64(r.read) / float64(r.rate) * float64(time.Second))
	if ahead := want - elapsed; ahead > 0 {
		time.Sleep(ahead)
	}
	return n, err
}

// Close implements io.Closer.
func (r *rateReader) Close() error { return r.body.Close() }

// ContentDispositionFilename extracts a file name from a Content-Disposition
// header, preferring the RFC 5987 form when present.
func ContentDispositionFilename(header string) string {
	if header == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(header)
	if err != nil {
		return ""
	}
	if name := strings.TrimSpace(params["filename"]); name != "" {
		return name
	}
	return ""
}
