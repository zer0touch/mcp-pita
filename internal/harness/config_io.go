// Package harness implements frontier AI coding harness adapters and atomic
// configuration and skill management for mcp-pita.
package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	formatJSON = "json"
	formatTOML = "toml"
)

// readConfigMap reads an existing JSON/JSONC or TOML config file into a map,
// returning (emptyMap, false, 0o644, nil) when the file does not exist.
// Empty or whitespace-only files (or comment-only JSONC/TOML) initialize an empty map.
// Invalid syntax or non-object roots return an explicit error without touching disk.
func readConfigMap(path, format string) (map[string]any, bool, os.FileMode, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{}, false, 0o644, nil
		}
		return nil, false, 0, fmt.Errorf("stat config %s: %w", path, err)
	}
	if info.IsDir() {
		return nil, true, info.Mode().Perm(), fmt.Errorf("config path %s is a directory", path)
	}

	mode := info.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, true, mode, fmt.Errorf("read config %s: %w", path, err)
	}

	switch format {
	case formatJSON:
		m, err := parseJSONConfig(path, raw)
		if err != nil {
			return nil, true, mode, err
		}
		return m, true, mode, nil
	case formatTOML:
		m, err := parseTOMLConfig(path, raw)
		if err != nil {
			return nil, true, mode, err
		}
		return m, true, mode, nil
	default:
		return nil, true, mode, fmt.Errorf("unsupported config format %q", format)
	}
}

func parseJSONConfig(path string, raw []byte) (map[string]any, error) {
	stripped := stripJSONC(raw)
	trimmed := bytes.TrimSpace(stripped)
	if len(trimmed) == 0 {
		return map[string]any{}, nil
	}
	if trimmed[0] != '{' {
		return nil, fmt.Errorf("invalid JSON in %s: root value must be an object", path)
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()

	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("invalid JSON in %s: %w", path, err)
	}

	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("invalid JSON in %s: unexpected trailing content", path)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, nil
}

func parseTOMLConfig(path string, raw []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, nil
	}
	var root map[string]any
	if _, err := toml.Decode(string(raw), &root); err != nil {
		return nil, fmt.Errorf("invalid TOML in %s: %w", path, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, nil
}

func encodeConfigMap(format string, root map[string]any) ([]byte, error) {
	if root == nil {
		root = map[string]any{}
	}
	switch format {
	case formatJSON:
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(root); err != nil {
			return nil, fmt.Errorf("encode JSON: %w", err)
		}
		return buf.Bytes(), nil
	case formatTOML:
		var buf bytes.Buffer
		enc := toml.NewEncoder(&buf)
		if err := enc.Encode(root); err != nil {
			return nil, fmt.Errorf("encode TOML: %w", err)
		}
		return buf.Bytes(), nil
	default:
		return nil, fmt.Errorf("unsupported config format %q", format)
	}
}

func writeConfigMapAtomic(path, format string, root map[string]any, mode os.FileMode) error {
	data, err := encodeConfigMap(format, root)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, mode)
}

// WriteFileAtomic safely creates or replaces path via a temporary file rename.
func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	return writeFileAtomic(path, data, mode)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	if mode == 0 {
		mode = 0o644
	}

	tmp, err := os.CreateTemp(dir, ".mcp-pita-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file %s: %w", tmpName, err)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmpName, path, err)
	}
	cleanup = false
	return nil
}

// StripJSONC removes comments and trailing commas from JSONC payloads outside string literals.
func StripJSONC(data []byte) []byte {
	return stripJSONC(data)
}

// stripJSONC removes // line comments, /* */ block comments, and trailing commas
// outside of JSON string literals. If an unterminated block comment is found,
// the original slice is returned so json.Decoder reports the syntax error.
func stripJSONC(data []byte) []byte {
	// Strip UTF-8 BOM if present.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	out := make([]byte, 0, len(data))
	inString := false
	escaped := false

	for i := 0; i < len(data); i++ {
		b := data[i]
		if inString {
			out = append(out, b)
			if escaped {
				escaped = false
				continue
			}
			if b == '\\' {
				escaped = true
				continue
			}
			if b == '"' {
				inString = false
			}
			continue
		}

		if b == '"' {
			inString = true
			out = append(out, b)
			continue
		}

		// Line comment //
		if b == '/' && i+1 < len(data) && data[i+1] == '/' {
			i += 2
			for i < len(data) && data[i] != '\n' {
				i++
			}
			if i < len(data) && data[i] == '\n' {
				out = append(out, '\n')
			}
			continue
		}

		// Block comment /* ... */
		if b == '/' && i+1 < len(data) && data[i+1] == '*' {
			i += 2
			closed := false
			for i < len(data) {
				if data[i] == '\n' {
					out = append(out, '\n')
				}
				if data[i] == '*' && i+1 < len(data) && data[i+1] == '/' {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return data
			}
			continue
		}

		// Trailing comma before } or ] (skipping whitespace and comments)
		if b == ',' {
			next, ok := peekNextNonTrivialJSONC(data, i+1)
			if ok && (next == '}' || next == ']') {
				continue
			}
		}

		out = append(out, b)
	}

	return out
}

func peekNextNonTrivialJSONC(data []byte, start int) (byte, bool) {
	for i := start; i < len(data); i++ {
		b := data[i]
		if strings.IndexByte(" \t\r\n", b) >= 0 {
			continue
		}
		if b == '/' && i+1 < len(data) && data[i+1] == '/' {
			i += 2
			for i < len(data) && data[i] != '\n' {
				i++
			}
			continue
		}
		if b == '/' && i+1 < len(data) && data[i+1] == '*' {
			i += 2
			closed := false
			for i < len(data) {
				if data[i] == '*' && i+1 < len(data) && data[i+1] == '/' {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return 0, false
			}
			continue
		}
		return b, true
	}
	return 0, false
}
