// Package terminal embeds libghostty-vt and PTY process management to capture
// styled and plain-text terminal transcripts from executed commands.
package terminal

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.mitchellh.com/libghostty"
)

const (
	// DefaultCols is the fallback terminal width used when cols <= 0.
	DefaultCols uint16 = 120
	// DefaultRows is the fallback terminal height used when rows <= 0.
	DefaultRows uint16 = 40
)

// ErrSessionClosed is returned when operating on a closed Ghostty terminal session.
var ErrSessionClosed = errors.New("terminal: session is closed")

// GhosttyVersion returns the embedded libghostty-vt version string.
func GhosttyVersion() string {
	info, err := libghostty.GetBuildInfo()
	if err == nil && strings.TrimSpace(info.VersionString) != "" {
		v := strings.TrimSpace(info.VersionString)
		if strings.HasPrefix(v, "libghostty") {
			return v
		}
		return "libghostty-vt " + v
	}
	if v := strings.TrimSpace(libghostty.Version()); v != "" {
		if strings.HasPrefix(v, "libghostty") {
			return v
		}
		return "libghostty-vt " + v
	}
	return "libghostty-vt"
}

// Session wraps a libghostty.Terminal instance with mutex synchronization so
// concurrent writes, resizes, snapshots, and Close calls are race-free.
type Session struct {
	mu     sync.Mutex
	term   *libghostty.Terminal
	cols   uint16
	rows   uint16
	closed bool
}

// NewSession initializes a Ghostty VT terminal session with the requested grid
// dimensions, defaulting to 120x40 when cols or rows is 0.
func NewSession(cols, rows uint16) (*Session, error) {
	if cols == 0 {
		cols = DefaultCols
	}
	if rows == 0 {
		rows = DefaultRows
	}

	term, err := libghostty.NewTerminal(libghostty.WithSize(cols, rows))
	if err != nil {
		return nil, fmt.Errorf("terminal: create libghostty terminal: %w", err)
	}

	return &Session{
		term: term,
		cols: cols,
		rows: rows,
	}, nil
}

// Write feeds raw VT-encoded bytes into the Ghostty terminal parser.
func (s *Session) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.term == nil {
		return 0, ErrSessionClosed
	}
	if len(p) == 0 {
		return 0, nil
	}

	s.term.VTWrite(p)
	return len(p), nil
}

// Resize updates the Ghostty terminal dimensions. Both cols and rows must be > 0.
func (s *Session) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return fmt.Errorf("terminal: invalid dimensions %dx%d", cols, rows)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.term == nil {
		return ErrSessionClosed
	}

	if err := s.term.Resize(cols, rows, 0, 0); err != nil {
		return fmt.Errorf("terminal: resize to %dx%d: %w", cols, rows, err)
	}
	s.cols = cols
	s.rows = rows
	return nil
}

// PlainText formats the terminal screen contents as trimmed plain text.
func (s *Session) PlainText() (string, error) {
	return s.formatWith(
		libghostty.WithFormatterFormat(libghostty.FormatterFormatPlain),
		libghostty.WithFormatterTrim(true),
	)
}

// plainTextUnwrapped formats the terminal screen contents as trimmed plain text
// with soft-wrapped lines rejoined into logical program lines.
func (s *Session) plainTextUnwrapped() (string, error) {
	return s.formatWith(
		libghostty.WithFormatterFormat(libghostty.FormatterFormatPlain),
		libghostty.WithFormatterTrim(true),
		libghostty.WithFormatterUnwrap(true),
	)
}

// HTML formats the styled terminal screen contents as self-contained HTML
// including the Ghostty palette CSS variables and inline-styled text spans.
func (s *Session) HTML() (string, error) {
	return s.formatWith(
		libghostty.WithFormatterFormat(libghostty.FormatterFormatHTML),
		libghostty.WithFormatterTrim(true),
		libghostty.WithFormatterExtras(libghostty.FormatterExtraPalette),
	)
}

// VT formats the terminal screen contents as VT escape sequences.
func (s *Session) VT() (string, error) {
	return s.formatWith(
		libghostty.WithFormatterFormat(libghostty.FormatterFormatVT),
		libghostty.WithFormatterTrim(true),
		libghostty.WithFormatterExtras(libghostty.FormatterExtrasNone),
	)
}

// Close releases the underlying libghostty terminal handle. Repeated calls are no-ops.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}
	s.closed = true
	if s.term != nil {
		s.term.SetEffectWritePty(nil)
		s.term.Close()
		s.term = nil
	}
	return nil
}

func (s *Session) setWritePty(fn libghostty.WritePtyFn) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.term == nil {
		return
	}
	s.term.SetEffectWritePty(fn)
}

func (s *Session) formatWith(opts ...libghostty.FormatterOption) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.term == nil {
		return "", ErrSessionClosed
	}

	f, err := libghostty.NewFormatter(s.term, opts...)
	if err != nil {
		return "", fmt.Errorf("terminal: create formatter: %w", err)
	}
	defer f.Close()

	out, err := f.FormatString()
	if err != nil {
		return "", fmt.Errorf("terminal: format screen: %w", err)
	}
	return out, nil
}
