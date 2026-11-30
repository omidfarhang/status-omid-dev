package probes

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// EvalJSONPath walks a decoded JSON value with a minimal path subset:
// $, .key, ["key"], ['key'], [0]. Leading $ is optional.
func EvalJSONPath(doc any, path string) (any, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("json_path is empty")
	}
	if path == "$" {
		return doc, nil
	}
	if strings.HasPrefix(path, "$") {
		path = path[1:]
	}

	cur := doc
	i := 0
	for i < len(path) {
		switch c := path[i]; c {
		case '.':
			i++
			key, next, err := readIdent(path, i)
			if err != nil {
				return nil, err
			}
			i = next
			cur, err = stepMap(cur, key)
			if err != nil {
				return nil, err
			}
		case '[':
			i++
			if i >= len(path) {
				return nil, fmt.Errorf("unclosed '[' in json_path")
			}
			if path[i] == '"' || path[i] == '\'' {
				quote := path[i]
				i++
				start := i
				for i < len(path) && path[i] != quote {
					i++
				}
				if i >= len(path) {
					return nil, fmt.Errorf("unclosed string in json_path")
				}
				key := path[start:i]
				i++ // closing quote
				if i >= len(path) || path[i] != ']' {
					return nil, fmt.Errorf("expected ']' after string key")
				}
				i++
				var err error
				cur, err = stepMap(cur, key)
				if err != nil {
					return nil, err
				}
				continue
			}
			start := i
			for i < len(path) && unicode.IsDigit(rune(path[i])) {
				i++
			}
			if start == i {
				return nil, fmt.Errorf("expected index or quoted key inside []")
			}
			idx, err := strconv.Atoi(path[start:i])
			if err != nil {
				return nil, fmt.Errorf("invalid array index in json_path")
			}
			if i >= len(path) || path[i] != ']' {
				return nil, fmt.Errorf("expected ']' after array index")
			}
			i++
			cur, err = stepIndex(cur, idx)
			if err != nil {
				return nil, err
			}
		default:
			// Bare leading identifier (status.ok).
			if i != 0 {
				return nil, fmt.Errorf("unexpected %q in json_path", path[i:])
			}
			key, next, err := readIdent(path, i)
			if err != nil {
				return nil, err
			}
			i = next
			cur, err = stepMap(cur, key)
			if err != nil {
				return nil, err
			}
		}
	}
	return cur, nil
}

func readIdent(path string, i int) (string, int, error) {
	if i >= len(path) {
		return "", i, fmt.Errorf("expected property name")
	}
	start := i
	for i < len(path) && isIdentByte(path[i]) {
		i++
	}
	if start == i {
		return "", i, fmt.Errorf("expected property name")
	}
	return path[start:i], i, nil
}

func isIdentByte(b byte) bool {
	return b == '_' || unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b))
}

func stepMap(cur any, key string) (any, error) {
	m, ok := cur.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("json_path: cannot select key %q on %T", key, cur)
	}
	v, ok := m[key]
	if !ok {
		return nil, fmt.Errorf("json_path: key %q not found", key)
	}
	return v, nil
}

func stepIndex(cur any, idx int) (any, error) {
	arr, ok := cur.([]any)
	if !ok {
		return nil, fmt.Errorf("json_path: cannot index %T", cur)
	}
	if idx < 0 || idx >= len(arr) {
		return nil, fmt.Errorf("json_path: index %d out of range", idx)
	}
	return arr[idx], nil
}

// MatchJSONPath asserts path exists (and optionally equals expected).
// expected empty → any non-null value at the path is success.
func MatchJSONPath(body []byte, path, expected string) error {
	var doc any
	if err := json.Unmarshal(body, &doc); err != nil {
		return fmt.Errorf("response is not JSON: %w", err)
	}
	val, err := EvalJSONPath(doc, path)
	if err != nil {
		return err
	}
	if val == nil {
		return fmt.Errorf("json_path %q is null", path)
	}
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return nil
	}
	got := jsonValueString(val)
	want := normalizeExpected(expected)
	if got != want {
		return fmt.Errorf("json_path %q: expected %q, got %q", path, want, got)
	}
	return nil
}

func jsonValueString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

func normalizeExpected(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
