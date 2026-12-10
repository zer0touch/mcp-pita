package terminal

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestGhosttyVersion(t *testing.T) {
	v := GhosttyVersion()
	if strings.TrimSpace(v) == "" {
		t.Fatal("expected non-empty GhosttyVersion()")
	}
	if !strings.Contains(v, "libghostty") {
		t.Fatalf("expected GhosttyVersion() to contain libghostty, got %q", v)
	}
	t.Logf("GhosttyVersion = %s", v)
}

func TestSessionANSICursorResizeAndFormats(t *testing.T) {
	sess, err := NewSession(0, 0)
	if err != nil {
		t.Fatalf("NewSession(0, 0) error = %v", err)
	}
	defer sess.Close()

	if sess.cols != DefaultCols || sess.rows != DefaultRows {
		t.Fatalf("expected default dimensions %dx%d, got %dx%d", DefaultCols, DefaultRows, sess.cols, sess.rows)
	}

	// Colored ANSI sequence + cursor positioning.
	payload := []byte("\033[1;31mFAIL\033[0m\033[2;5HCURSOR")
	n, err := sess.Write(payload)
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if n != len(payload) {
		t.Fatalf("Write() wrote %d bytes, want %d", n, len(payload))
	}

	plain, err := sess.PlainText()
	if err != nil {
		t.Fatalf("PlainText() error = %v", err)
	}
	if plain != "FAIL\n    CURSOR" {
		t.Fatalf("PlainText() = %q, want %q", plain, "FAIL\n    CURSOR")
	}

	html, err := sess.HTML()
	if err != nil {
		t.Fatalf("HTML() error = %v", err)
	}
	if !strings.Contains(html, "FAIL") || !strings.Contains(html, "CURSOR") {
		t.Fatalf("HTML() missing rendered text: %q", html)
	}
	if !strings.Contains(html, "<div") || !strings.Contains(html, "style=") {
		t.Fatalf("HTML() missing styled markup: %q", html)
	}
	if !strings.Contains(html, "--vt-palette-1") {
		t.Fatalf("HTML() missing palette color styling: %q", html)
	}

	vt, err := sess.VT()
	if err != nil {
		t.Fatalf("VT() error = %v", err)
	}
	if !strings.Contains(vt, "FAIL") || !strings.Contains(vt, "\033[") {
		t.Fatalf("VT() missing VT sequences/text: %q", vt)
	}

	// Verify Resize rejects 0 dimensions and updates valid dimensions cleanly.
	if err := sess.Resize(0, 10); err == nil {
		t.Fatal("expected error for Resize(0, 10)")
	}
	if err := sess.Resize(6, 10); err != nil {
		t.Fatalf("Resize(6, 10) error = %v", err)
	}
	if sess.cols != 6 || sess.rows != 10 {
		t.Fatalf("expected updated dimensions 6x10, got %dx%d", sess.cols, sess.rows)
	}

	// Verify Close() idempotency and post-Close error behavior.
	if err := sess.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if _, err := sess.Write([]byte("after close")); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("expected ErrSessionClosed from Write after Close, got %v", err)
	}
	if _, err := sess.PlainText(); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("expected ErrSessionClosed from PlainText after Close, got %v", err)
	}
	if _, err := sess.HTML(); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("expected ErrSessionClosed from HTML after Close, got %v", err)
	}
	if _, err := sess.VT(); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("expected ErrSessionClosed from VT after Close, got %v", err)
	}
	if err := sess.Resize(80, 24); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("expected ErrSessionClosed from Resize after Close, got %v", err)
	}
}

func TestSessionConcurrentRaceSafety(t *testing.T) {
	sess, err := NewSession(80, 24)
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}
	defer sess.Close()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _ = sess.Write([]byte("\033[32mworker\033[0m\r\n"))
				_, _ = sess.PlainText()
				_, _ = sess.HTML()
				_, _ = sess.VT()
				if j%5 == 0 {
					_ = sess.Resize(uint16(60+id), uint16(20+id))
				}
			}
		}(i)
	}
	wg.Wait()

	plain, err := sess.PlainText()
	if err != nil {
		t.Fatalf("PlainText() after concurrent writes error = %v", err)
	}
	if !strings.Contains(plain, "worker") {
		t.Fatalf("expected concurrent writes to render 'worker', got %q", plain)
	}
}

func TestRunCommandPassAndCallbacks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var updates atomic.Int32
	cmd := exec.Command("/bin/sh", "-c", `printf "\033[32mPASS\033[0m\n"`)
	res, err := RunCommand(ctx, cmd, 120, 40, func(plain, html string) {
		updates.Add(1)
	})
	if err != nil {
		t.Fatalf("RunCommand() error = %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil RunResult")
	}
	if res.ExitCode != 0 {
		t.Fatalf("ExitCode = %d, want 0 (err=%v)", res.ExitCode, res.Err)
	}
	if res.TimedOut {
		t.Fatal("expected TimedOut == false")
	}
	if res.PlainText != "PASS" {
		t.Fatalf("PlainText = %q, want %q", res.PlainText, "PASS")
	}
	if !strings.Contains(res.HTML, "PASS") {
		t.Fatalf("HTML = %q, expected to contain PASS", res.HTML)
	}
	if !strings.Contains(res.HTML, "--vt-palette-2") {
		t.Fatalf("HTML = %q, expected green palette CSS var", res.HTML)
	}
	if !strings.Contains(res.VT, "PASS") {
		t.Fatalf("VT = %q, expected to contain PASS", res.VT)
	}
	if updates.Load() == 0 {
		t.Fatal("expected at least one onUpdate callback")
	}
}

func TestRunCommandLongLineUnwrappedAndNonZeroExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	longSummary := strings.Repeat("a", 180)
	cmd := exec.Command("/bin/sh", "-c", `printf '{"verdict":"pass","summary":"`+longSummary+`"}\n'; exit 3`)
	res, err := RunCommand(ctx, cmd, 80, 24, nil)
	if err != nil {
		t.Fatalf("RunCommand() unexpected runner error = %v", err)
	}
	if res.ExitCode != 3 {
		t.Fatalf("ExitCode = %d, want 3", res.ExitCode)
	}
	if !strings.Contains(res.PlainText, longSummary) {
		t.Fatalf("expected long unwrapped line to stay intact, got %q", res.PlainText)
	}
}

func TestRunCommandTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	cmd := exec.Command("/bin/sh", "-c", `printf "starting...\n"; sleep 10`)
	res, err := RunCommand(ctx, cmd, 120, 40, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil RunResult on timeout")
	}
	if !res.TimedOut {
		t.Fatal("expected TimedOut == true")
	}
	if !strings.Contains(res.PlainText, "starting...") {
		t.Fatalf("expected partial PlainText transcript preserved on timeout, got %q", res.PlainText)
	}
	if !strings.Contains(res.HTML, "starting...") {
		t.Fatalf("expected partial HTML transcript preserved on timeout, got %q", res.HTML)
	}
}

func TestRunCommandNilAndMissingBinary(t *testing.T) {
	if _, err := RunCommand(context.Background(), nil, 120, 40, nil); err == nil {
		t.Fatal("expected error for nil command")
	}

	cmd := exec.Command("/nonexistent/binary/mcp-pita-test")
	res, err := RunCommand(context.Background(), cmd, 120, 40, nil)
	if err == nil {
		t.Fatal("expected error for missing binary")
	}
	if res == nil || res.ExitCode != -1 {
		t.Fatalf("expected non-nil RunResult with ExitCode=-1, got %+v", res)
	}
}

func TestSessionHTMLEscapingAndResizeRewrap(t *testing.T) {
	sess, err := NewSession(80, 24)
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}
	defer sess.Close()

	_, err = sess.Write([]byte("<script>alert(1)</script>"))
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	html, err := sess.HTML()
	if err != nil {
		t.Fatalf("HTML() error = %v", err)
	}
	if strings.Contains(html, "<script>") {
		t.Fatalf("expected raw <script> tag to be HTML-escaped, got %q", html)
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("expected escaped script text in HTML, got %q", html)
	}

	if err := sess.Resize(10, 24); err != nil {
		t.Fatalf("Resize(10, 24) error = %v", err)
	}
	plain, err := sess.PlainText()
	if err != nil {
		t.Fatalf("PlainText() error = %v", err)
	}
	if !strings.Contains(plain, "\n") {
		t.Fatalf("expected Resize(10, 24) to wrap 25-char line across rows, got %q", plain)
	}
}

func TestRunCommandPTYDeviceQueryResponse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Ask terminal for Cursor Position Report (CSI 6 n) in raw mode and capture reply.
	cmd := exec.Command("/bin/sh", "-c", `
		stty raw -echo
		printf "\033[3;7H\033[6n"
		resp=$(dd bs=32 count=1 2>/dev/null)
		stty sane
		printf "POS=%s\n" "${resp#?}"
	`)
	res, err := RunCommand(ctx, cmd, 80, 24, nil)
	if err != nil {
		t.Fatalf("RunCommand() error = %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("ExitCode = %d, want 0 (plain=%q)", res.ExitCode, res.PlainText)
	}
	if !strings.Contains(res.PlainText, "POS=[3;7R") {
		t.Fatalf("expected Ghostty WritePty DSR reply [3;7R, got %q", res.PlainText)
	}
}
