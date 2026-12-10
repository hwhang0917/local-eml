package folderpick

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestPSArgsEncodesScript(t *testing.T) {
	args := psArgs("Choose 'the' folder", `C:\Mail Backup`)
	if args[len(args)-2] != "-EncodedCommand" {
		t.Fatalf("args: %v", args)
	}
	raw, err := base64.StdEncoding.DecodeString(args[len(args)-1])
	if err != nil {
		t.Fatal(err)
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	script := string(utf16.Decode(u))
	for _, want := range []string{`'Choose ''the'' folder'`, `'C:\Mail Backup'`, "FolderBrowserDialog", "UTF8"} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q:\n%s", want, script)
		}
	}
}

func TestQuoting(t *testing.T) {
	if got := appleString(`a "b" \c`); got != `"a \"b\" \\c"` {
		t.Errorf("appleString: %s", got)
	}
	if got := psString(`it's`); got != `'it''s'` {
		t.Errorf("psString: %s", got)
	}
}
