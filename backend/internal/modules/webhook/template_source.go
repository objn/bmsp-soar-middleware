package webhook

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// normalizeSource preserves editor comments separately from executable JSON.
func normalizeSource(mode string, template json.RawMessage, source string) (json.RawMessage, string, error) {
	if mode != "template" {
		return template, "", nil
	}
	if source == "" {
		return template, "", nil
	}
	if len(source) > 32768 || !utf8.ValidString(source) || strings.IndexByte(source, 0) >= 0 {
		return nil, "", ErrInvalid
	}
	clean := []byte(source)
	quoted, escaped := false, false
	for i := 0; i < len(clean); i++ {
		if quoted {
			if escaped {
				escaped = false
				continue
			}
			if clean[i] == '\\' {
				escaped = true
			} else if clean[i] == '"' {
				quoted = false
			}
			continue
		}
		if clean[i] == '"' {
			quoted = true
			continue
		}
		if clean[i] != '/' || i+1 >= len(clean) {
			continue
		}
		if clean[i+1] == '/' {
			for i < len(clean) && clean[i] != '\n' && clean[i] != '\r' {
				clean[i] = ' '
				i++
			}
			i--
			continue
		}
		if clean[i+1] == '*' {
			clean[i], clean[i+1] = ' ', ' '
			i += 2
			closed := false
			for i < len(clean) {
				if clean[i] == '*' && i+1 < len(clean) && clean[i+1] == '/' {
					clean[i], clean[i+1] = ' ', ' '
					i++
					closed = true
					break
				}
				if clean[i] != '\n' && clean[i] != '\r' {
					clean[i] = ' '
				}
				i++
			}
			if !closed {
				return nil, "", ErrInvalid
			}
		}
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, clean); err != nil {
		return nil, "", ErrInvalid
	}
	return json.RawMessage(compact.Bytes()), source, nil
}
