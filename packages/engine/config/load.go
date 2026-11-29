package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"go.yaml.in/yaml/v3"
)

// MaxDocumentBytes bounds the size of any configuration document.
const MaxDocumentBytes = 1 << 20

// ParseYAML parses exactly one YAML document into JSON-compatible values.
// Duplicate keys, non-string keys, multiple documents and oversized input
// are rejected.
func ParseYAML(data []byte) (any, error) {
	if len(data) > MaxDocumentBytes {
		return nil, fmt.Errorf("document exceeds %d bytes", MaxDocumentBytes)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var node yaml.Node
	if err := dec.Decode(&node); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("document is empty")
		}
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, errors.New("multiple YAML documents are not permitted")
	} else if !errors.Is(err, io.EOF) {
		return nil, err
	}
	var raw any
	if err := node.Decode(&raw); err != nil {
		return nil, err
	}
	return normalise(raw, "")
}

func normalise(v any, path string) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			n, err := normalise(val, path+"/"+k)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	case map[any]any:
		return nil, fmt.Errorf("%s: mapping keys must be strings", orRoot(path))
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			n, err := normalise(val, fmt.Sprintf("%s/%d", path, i))
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case time.Time:
		if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
			return t.Format("2006-01-02"), nil
		}
		return t.Format(time.RFC3339), nil
	default:
		return v, nil
	}
}

func orRoot(p string) string {
	if p == "" {
		return "/"
	}
	return p
}

// Decode validates data as the given kind and decodes it into out.
// file is used only for error messages.
func Decode(kind Kind, file string, data []byte, out any) error {
	v, err := ParseYAML(data)
	if err != nil {
		return &ValidationError{Problems: []Problem{{File: file, Message: "invalid YAML: " + err.Error()}}}
	}
	if err := ValidateValue(kind, file, v); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return &ValidationError{Problems: []Problem{{File: file, Message: "decode: " + err.Error()}}}
	}
	return nil
}

// DecodeFile reads and decodes a file.
func DecodeFile(kind Kind, path string, out any) error {
	data, err := readLimited(path)
	if err != nil {
		return err
	}
	return Decode(kind, path, data, out)
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- callers pass the path of a document they chose to decode; the read is size-limited
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxDocumentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxDocumentBytes {
		return nil, fmt.Errorf("%s: document exceeds %d bytes", path, MaxDocumentBytes)
	}
	return data, nil
}
