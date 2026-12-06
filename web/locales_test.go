package web

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLocalesHaveNoDuplicateKeys guards against two entries with the same key
// in one object. JSON parsers keep the last one silently, so a new key can
// override an old label used elsewhere in the app.
func TestLocalesHaveNoDuplicateKeys(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("src", "locales", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no locale files found")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(strings.NewReader(string(data)))
		for _, dup := range duplicateKeys(t, dec, "") {
			t.Errorf("%s: duplicate key %q", f, dup)
		}
	}
}

// duplicateKeys walks the next JSON value from dec and returns the dotted path
// of every key that appears twice in the same object.
func duplicateKeys(t *testing.T, dec *json.Decoder, path string) []string {
	t.Helper()
	tok, err := dec.Token()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		t.Fatal(err)
	}
	var dups []string
	switch tok {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				t.Fatal(err)
			}
			key := kt.(string)
			full := key
			if path != "" {
				full = path + "." + key
			}
			if seen[key] {
				dups = append(dups, full)
			}
			seen[key] = true
			dups = append(dups, duplicateKeys(t, dec, full)...)
		}
		_, _ = dec.Token() // closing }
	case json.Delim('['):
		for dec.More() {
			dups = append(dups, duplicateKeys(t, dec, path)...)
		}
		_, _ = dec.Token() // closing ]
	}
	return dups
}

// TestLocalesEscapeAt guards against a bare @ in a message. vue-i18n reads
// @ as the start of a linked message, so "with:@example.com" throws when the
// string is first shown; it has to be written {'@'}.
func TestLocalesEscapeAt(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("src", "locales", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var root any
		if err := json.Unmarshal(data, &root); err != nil {
			t.Fatal(err)
		}
		var walk func(path string, v any)
		walk = func(path string, v any) {
			switch v := v.(type) {
			case map[string]any:
				for k, c := range v {
					walk(path+"."+k, c)
				}
			case string:
				if strings.Contains(strings.ReplaceAll(v, "{'@'}", ""), "@") {
					t.Errorf("%s%s: bare @ in %q; write {'@'}", f, path, v)
				}
			}
		}
		walk("", root)
	}
}
