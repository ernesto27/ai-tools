package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// gowget runs the command in a fresh working directory and returns its
// exit code, stdout, and stderr.
func gowget(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return gowgetIn(t, "", args...)
}

func gowgetIn(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func chdirTemp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	return dir
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

func assertNoFile(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("expected %s not to exist, stat err = %v", name, err)
	}
}

// rangeServer serves body and honors "Range: bytes=N-" requests.
func rangeServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "file.txt", time.Time{}, strings.NewReader(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDownloadSavesFileNamedAfterURL(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "hello world")

	code, stdout, stderr := gowget(t, srv.URL+"/dir/file.txt")

	if code != exitOK {
		t.Fatalf("exit = %d, stderr:\n%s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if got := readFile(t, "file.txt"); got != "hello world" {
		t.Fatalf("file.txt = %q", got)
	}
	for _, want := range []string{"200 OK", "Length: 11 (11)", "Saving to: 'file.txt'", "'file.txt' saved [11/11]"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
}

func TestDirectoryURLSavesIndexHTML(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "<html></html>")

	if code, _, stderr := gowget(t, "-q", srv.URL+"/"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if got := readFile(t, "index.html"); got != "<html></html>" {
		t.Fatalf("index.html = %q", got)
	}
}

func TestExistingFileGetsNumberedSuffix(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "new")
	os.WriteFile("a.txt", []byte("old"), 0o644)
	os.WriteFile("a.txt.1", []byte("old1"), 0o644)

	if code, _, stderr := gowget(t, "-q", srv.URL+"/a.txt"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if readFile(t, "a.txt") != "old" || readFile(t, "a.txt.1") != "old1" {
		t.Fatal("existing files were modified")
	}
	if got := readFile(t, "a.txt.2"); got != "new" {
		t.Fatalf("a.txt.2 = %q", got)
	}
}

func TestOutputDocumentToFileAndStdout(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "data")

	if code, _, stderr := gowget(t, "-q", "-O", "out.bin", srv.URL+"/x"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if got := readFile(t, "out.bin"); got != "data" {
		t.Fatalf("out.bin = %q", got)
	}

	code, stdout, _ := gowget(t, "-q", "-O", "-", srv.URL+"/x", srv.URL+"/y")
	if code != exitOK || stdout != "datadata" {
		t.Fatalf("exit = %d, stdout = %q", code, stdout)
	}
}

func TestOutputDocumentConcatenatesAndTruncates(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "ab")
	os.WriteFile("all.txt", []byte("previous content"), 0o644)

	if code, _, stderr := gowget(t, "-q", "--output-document=all.txt", srv.URL+"/1", srv.URL+"/2"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if got := readFile(t, "all.txt"); got != "abab" {
		t.Fatalf("all.txt = %q", got)
	}
}

func TestDirectoryPrefix(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "x")

	if code, _, stderr := gowget(t, "-q", "-P", "downloads/sub", srv.URL+"/f.txt"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if got := readFile(t, filepath.Join("downloads", "sub", "f.txt")); got != "x" {
		t.Fatalf("content = %q", got)
	}
}

func TestNoClobberSkipsExistingFile(t *testing.T) {
	chdirTemp(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "new")
	}))
	defer srv.Close()
	os.WriteFile("f.txt", []byte("old"), 0o644)

	code, _, stderr := gowget(t, "-nc", srv.URL+"/f.txt")

	if code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "File 'f.txt' already there; not retrieving.") {
		t.Fatalf("stderr = %q", stderr)
	}
	if readFile(t, "f.txt") != "old" || hits.Load() != 0 {
		t.Fatalf("file changed or server hit %d times", hits.Load())
	}
}

func TestContinueResumesPartialFile(t *testing.T) {
	chdirTemp(t)
	var gotRange atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRange.Store(r.Header.Get("Range"))
		http.ServeContent(w, r, "f", time.Time{}, strings.NewReader("0123456789"))
	}))
	defer srv.Close()
	os.WriteFile("big.bin", []byte("0123"), 0o644)

	code, _, stderr := gowget(t, "-c", srv.URL+"/big.bin")

	if code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if gotRange.Load() != "bytes=4-" {
		t.Fatalf("Range = %v", gotRange.Load())
	}
	if got := readFile(t, "big.bin"); got != "0123456789" {
		t.Fatalf("big.bin = %q", got)
	}
	if !strings.Contains(stderr, "Length: 10 (10), 6 (6) remaining") {
		t.Fatalf("stderr missing remaining length:\n%s", stderr)
	}
}

func TestContinueRestartsWhenServerIgnoresRange(t *testing.T) {
	chdirTemp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "fresh body")
	}))
	defer srv.Close()
	os.WriteFile("f.txt", []byte("stale"), 0o644)

	if code, _, stderr := gowget(t, "-c", srv.URL+"/f.txt"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if got := readFile(t, "f.txt"); got != "fresh body" {
		t.Fatalf("f.txt = %q", got)
	}
}

func TestContinueOnCompleteFile(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "done")
	os.WriteFile("f.txt", []byte("done"), 0o644)

	code, _, stderr := gowget(t, "-c", srv.URL+"/f.txt")

	if code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "already fully retrieved") || readFile(t, "f.txt") != "done" {
		t.Fatalf("stderr:\n%s", stderr)
	}
}

func TestNotFoundExitsWithServerErrorAndLeavesNoFile(t *testing.T) {
	chdirTemp(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	code, _, stderr := gowget(t, srv.URL+"/missing.txt")

	if code != exitServer {
		t.Fatalf("exit = %d, want %d", code, exitServer)
	}
	if !strings.Contains(stderr, "ERROR: 404 Not Found.") {
		t.Fatalf("stderr = %q", stderr)
	}
	assertNoFile(t, "missing.txt")
}

func TestRetriesServerErrorsThenSucceeds(t *testing.T) {
	chdirTemp(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) < 3 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()

	code, _, stderr := gowget(t, "-w", "0", srv.URL+"/r.txt")

	if code != exitOK || readFile(t, "r.txt") != "ok" || hits.Load() != 3 {
		t.Fatalf("exit = %d, hits = %d, stderr:\n%s", code, hits.Load(), stderr)
	}
}

func TestGivesUpAfterTries(t *testing.T) {
	chdirTemp(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer srv.Close()

	code, _, stderr := gowget(t, "-t", "2", "-w", "0", srv.URL+"/r.txt")

	if code != exitServer || hits.Load() != 2 {
		t.Fatalf("exit = %d, hits = %d", code, hits.Load())
	}
	if !strings.Contains(stderr, "Giving up after 2 tries.") {
		t.Fatalf("stderr:\n%s", stderr)
	}
	assertNoFile(t, "r.txt")
}

func TestResumesAfterConnectionDrop(t *testing.T) {
	chdirTemp(t)
	const body = "abcdefghijklmnopqrstuvwxyz"
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			// Promise the full body, send half, then drop the connection.
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(body[:10]))
			w.(http.Flusher).Flush()
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		if r.Header.Get("Range") != "bytes=10-" {
			t.Errorf("Range = %q", r.Header.Get("Range"))
		}
		http.ServeContent(w, r, "f", time.Time{}, strings.NewReader(body))
	}))
	defer srv.Close()

	code, _, stderr := gowget(t, "-w", "0", srv.URL+"/abc.txt")

	if code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if got := readFile(t, "abc.txt"); got != body {
		t.Fatalf("abc.txt = %q", got)
	}
}

func TestSendsUserAgentAndHeaders(t *testing.T) {
	chdirTemp(t)
	var ua, custom atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua.Store(r.UserAgent())
		custom.Store(r.Header.Get("X-Token"))
	}))
	defer srv.Close()

	code, _, _ := gowget(t, "-q", "-U", "test-agent/1", "--header", "X-Token: secret", srv.URL+"/h")
	if code != exitOK || ua.Load() != "test-agent/1" || custom.Load() != "secret" {
		t.Fatalf("exit = %d, ua = %v, header = %v", code, ua.Load(), custom.Load())
	}

	gowget(t, "-q", "-O", "-", srv.URL+"/h")
	if ua.Load() != "gowget/"+version {
		t.Fatalf("default ua = %v", ua.Load())
	}
}

func TestFollowsRedirectsAndLimitsThem(t *testing.T) {
	chdirTemp(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/mid", http.StatusFound) })
	mux.HandleFunc("/mid", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/end", http.StatusFound) })
	mux.HandleFunc("/end", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "final") })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	code, _, stderr := gowget(t, srv.URL+"/start")
	if code != exitOK || readFile(t, "start") != "final" {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "Location: "+srv.URL+"/end [following]") {
		t.Fatalf("stderr missing redirect log:\n%s", stderr)
	}

	code, _, stderr = gowget(t, "--max-redirect", "1", "-O", "limited", srv.URL+"/start")
	if code != exitServer || !strings.Contains(stderr, "1 redirections exceeded") {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
}

func TestSpider(t *testing.T) {
	chdirTemp(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "body") })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	code, _, stderr := gowget(t, "--spider", srv.URL+"/ok")
	if code != exitOK || !strings.Contains(stderr, "Remote file exists.") {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	assertNoFile(t, "ok")

	code, _, stderr = gowget(t, "--spider", srv.URL+"/nope")
	if code != exitServer || !strings.Contains(stderr, "broken link") {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
}

func TestInputFile(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "z")
	list := "# comment\n" + srv.URL + "/one\n\n" + srv.URL + "/two\n"
	os.WriteFile("urls.txt", []byte(list), 0o644)

	if code, _, stderr := gowget(t, "-q", "-i", "urls.txt"); code != exitOK {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
	if readFile(t, "one") != "z" || readFile(t, "two") != "z" {
		t.Fatal("missing downloads from input file")
	}

	if code, _, stderr := gowgetIn(t, srv.URL+"/three\n", "-q", "-i", "-"); code != exitOK || readFile(t, "three") != "z" {
		t.Fatalf("stdin input: exit = %d: %s", code, stderr)
	}
}

func TestNoVerbosePrintsOneLine(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "abc")

	code, _, stderr := gowget(t, "-nv", srv.URL+"/f")
	if code != exitOK {
		t.Fatalf("exit = %d", code)
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "URL:"+srv.URL+"/f [3/3] -> \"f\" [1]") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestServerResponseHeaders(t *testing.T) {
	chdirTemp(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Demo", "yes")
		fmt.Fprint(w, "b")
	}))
	defer srv.Close()

	_, _, stderr := gowget(t, "-S", "-O", "-", srv.URL)
	if !strings.Contains(stderr, "  HTTP/1.1 200 OK") || !strings.Contains(stderr, "  X-Demo: yes") {
		t.Fatalf("stderr:\n%s", stderr)
	}
}

func TestUsageErrors(t *testing.T) {
	chdirTemp(t)
	tests := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"missing url", nil, exitGeneric, "missing URL"},
		{"unknown flag", []string{"--bogus", "x"}, exitParse, "flag provided but not defined"},
		{"bad header", []string{"--header", "nocolon", "x"}, exitParse, "invalid header"},
		{"continue and no-clobber", []string{"-c", "-nc", "x"}, exitParse, "can't be used together"},
		{"unsupported scheme", []string{"ftp://example.com/f"}, exitGeneric, "unsupported scheme"},
		{"missing input file", []string{"-i", "nope.txt"}, exitFileIO, "nope.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr := gowget(t, tt.args...)
			if code != tt.code || !strings.Contains(stderr, tt.stderr) {
				t.Fatalf("exit = %d (want %d), stderr = %q", code, tt.code, stderr)
			}
		})
	}
}

func TestHelpAndVersion(t *testing.T) {
	code, stdout, _ := gowget(t, "--help")
	if code != exitOK || !strings.Contains(stdout, "Usage: gowget") {
		t.Fatalf("help: exit = %d, stdout = %q", code, stdout)
	}
	code, stdout, _ = gowget(t, "-V")
	if code != exitOK || stdout != "gowget "+version+"\n" {
		t.Fatalf("version: exit = %d, stdout = %q", code, stdout)
	}
}

func TestOptionsAfterURL(t *testing.T) {
	chdirTemp(t)
	srv := rangeServer(t, "late")
	if code, _, stderr := gowget(t, srv.URL+"/f", "-O", "late.txt", "-q"); code != exitOK || readFile(t, "late.txt") != "late" {
		t.Fatalf("exit = %d: %s", code, stderr)
	}
}

func TestCombineExit(t *testing.T) {
	cases := []struct{ a, b, want int }{
		{exitOK, exitServer, exitServer},
		{exitServer, exitOK, exitServer},
		{exitServer, exitNetwork, exitNetwork},
		{exitNetwork, exitServer, exitNetwork},
		{exitGeneric, exitServer, exitServer},
		{exitServer, exitGeneric, exitServer},
	}
	for _, c := range cases {
		if got := combineExit(c.a, c.b); got != c.want {
			t.Errorf("combineExit(%d, %d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestFileNameFor(t *testing.T) {
	cases := map[string]string{
		"http://h":                  "index.html",
		"http://h/":                 "index.html",
		"http://h/a/b.tar.gz":       "b.tar.gz",
		"http://h/a/b.txt?x=1":      "b.txt",
		"http://h/a%2F..%2Fetc":     "etc",
		"http://h/space%20name.txt": "space name.txt",
	}
	for raw, want := range cases {
		u, err := normalizeURL(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := fileNameFor(u); got != want {
			t.Errorf("fileNameFor(%s) = %q, want %q", raw, got, want)
		}
	}
}
