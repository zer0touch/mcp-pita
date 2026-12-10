package terminal

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"go.mitchellh.com/libghostty"
)

const (
	ptyReadBufSize      = 4096
	updateThrottleDelay = 100 * time.Millisecond
	ptyDrainTimeout     = 250 * time.Millisecond
	termGraceTimeout    = 200 * time.Millisecond
)

// RunResult holds the exit status, Ghostty terminal snapshots, and timing of a
// command executed inside a real pseudo-terminal.
type RunResult struct {
	ExitCode  int
	PlainText string
	HTML      string
	VT        string
	Duration  time.Duration
	TimedOut  bool
	Err       error
}

// RunCommand executes cmd inside a real PTY connected to a Ghostty VT session,
// streaming output until completion or context cancellation/timeout.
//
// If cmd starts and runs to completion (even with a non-zero exit code), RunCommand
// returns a non-nil *RunResult with ExitCode and Err set from cmd.Wait, and nil error.
// On context cancellation/timeout or start failure, RunCommand returns the *RunResult
// alongside the underlying error.
func RunCommand(ctx context.Context, cmd *exec.Cmd, cols, rows uint16, onUpdate func(plain, html string)) (*RunResult, error) {
	if cmd == nil {
		err := errors.New("terminal: nil command")
		return &RunResult{ExitCode: -1, Err: err}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if cols == 0 {
		cols = DefaultCols
	}
	if rows == 0 {
		rows = DefaultRows
	}

	start := time.Now()
	if err := ctx.Err(); err != nil {
		return &RunResult{
			ExitCode: -1,
			Duration: time.Since(start),
			TimedOut: errors.Is(err, context.DeadlineExceeded),
			Err:      err,
		}, err
	}

	sess, err := NewSession(cols, rows)
	if err != nil {
		return &RunResult{
			ExitCode: -1,
			Duration: time.Since(start),
			Err:      err,
		}, err
	}
	defer func() { _ = sess.Close() }()

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: rows, Cols: cols})
	if err != nil {
		startErr := fmt.Errorf("terminal: start pty command: %w", err)
		return &RunResult{
			ExitCode: -1,
			Duration: time.Since(start),
			Err:      startErr,
		}, startErr
	}

	var closePtmxOnce sync.Once
	closePtmx := func() {
		closePtmxOnce.Do(func() {
			_ = ptmx.Close()
		})
	}
	defer closePtmx()

	pgid := 0
	if cmd.Process != nil {
		pgid = cmd.Process.Pid
	}

	// Forward terminal responses (e.g., DSR/DA queries) back to the PTY master
	// asynchronously so VTWrite never blocks on PTY I/O.
	replyCh := make(chan []byte, 32)
	replyDone := make(chan struct{})
	go func() {
		defer close(replyDone)
		for data := range replyCh {
			_, _ = ptmx.Write(data)
		}
	}()

	sess.setWritePty(func(_ *libghostty.Terminal, data []byte) {
		if len(data) == 0 {
			return
		}
		cp := make([]byte, len(data))
		copy(cp, data)
		select {
		case replyCh <- cp:
		default:
		}
	})

	readDone := make(chan struct{})
	var (
		readMu   sync.Mutex
		hasBytes bool
	)
	go func() {
		defer close(readDone)
		buf := make([]byte, ptyReadBufSize)
		lastUpdate := time.Time{}

		for {
			n, readErr := ptmx.Read(buf)
			if n > 0 {
				_, _ = sess.Write(buf[:n])
				readMu.Lock()
				hasBytes = true
				readMu.Unlock()

				if onUpdate != nil && (lastUpdate.IsZero() || time.Since(lastUpdate) >= updateThrottleDelay) {
					plain, _ := sess.plainTextUnwrapped()
					html, _ := sess.HTML()
					onUpdate(plain, html)
					lastUpdate = time.Now()
				}
			}
			if readErr != nil {
				return
			}
		}
	}()

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var (
		waitErr  error
		ctxErr   error
		timedOut bool
	)

	select {
	case waitErr = <-waitCh:
		// Wait briefly for buffered PTY bytes to reach EOF, then close ptmx in case
		// an inherited child keeps the slave tty open.
		drainTimer := time.NewTimer(ptyDrainTimeout)
		select {
		case <-readDone:
			drainTimer.Stop()
		case <-drainTimer.C:
			closePtmx()
			<-readDone
		}
	case <-ctx.Done():
		ctxErr = ctx.Err()
		timedOut = errors.Is(ctxErr, context.DeadlineExceeded)

		terminateProcessGroup(cmd, pgid)

		// Give the process group a short grace window to exit on SIGTERM before SIGKILL.
		graceTimer := time.NewTimer(termGraceTimeout)
		select {
		case waitErr = <-waitCh:
			graceTimer.Stop()
		case <-graceTimer.C:
			killProcessGroup(cmd, pgid)
			closePtmx()
			waitErr = <-waitCh
		}
		closePtmx()
		<-readDone
	}

	// Clear the WritePty callback under sess.mu before closing replyCh so no
	// callback can send after close.
	sess.setWritePty(nil)
	close(replyCh)
	<-replyDone

	plain, plainErr := sess.plainTextUnwrapped()
	html, htmlErr := sess.HTML()
	vt, vtErr := sess.VT()

	readMu.Lock()
	emittedBytes := hasBytes
	readMu.Unlock()
	if onUpdate != nil && emittedBytes {
		onUpdate(plain, html)
	}

	exitCode := 0
	if waitErr != nil {
		exitCode = -1
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
	}

	res := &RunResult{
		ExitCode:  exitCode,
		PlainText: plain,
		HTML:      html,
		VT:        vt,
		Duration:  time.Since(start),
		TimedOut:  timedOut,
		Err:       waitErr,
	}

	if ctxErr != nil {
		res.Err = ctxErr
		return res, ctxErr
	}
	if snapErr := errors.Join(plainErr, htmlErr, vtErr); snapErr != nil && res.Err == nil {
		res.Err = snapErr
		return res, snapErr
	}
	return res, nil
}

func terminateProcessGroup(cmd *exec.Cmd, pgid int) {
	if pgid > 0 {
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
}

func killProcessGroup(cmd *exec.Cmd, pgid int) {
	if pgid > 0 {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
