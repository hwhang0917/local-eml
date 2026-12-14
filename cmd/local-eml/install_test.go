package main

import "testing"

func TestPortFromRegistration(t *testing.T) {
	cases := []struct {
		name, text string
		want       int
	}{
		{"systemd default", "[Service]\nExecStart=/home/u/.local/bin/local-eml serve\nRestart=always\n", defaultPort},
		{"systemd port", "[Service]\nExecStart=/home/u/.local/bin/local-eml serve --port 9000\nRestart=always\n", 9000},
		{"launchd port", `<key>ProgramArguments</key>
<array>
	<string>/opt/homebrew/opt/local-eml/bin/local-eml</string>
	<string>serve</string>
	<string>--port</string>
	<string>9100</string>
</array>`, 9100},
		{"launchd default", "<array>\n<string>/usr/local/bin/local-eml</string>\n<string>serve</string>\n</array>", defaultPort},
		{"windows run key", `"C:\Users\u\AppData\Local\local-eml\local-eml.exe" serve --port 9200 ` + backgroundFlag, 9200},
		{"equals form", "ExecStart=/usr/bin/local-eml serve --port=9300", 9300},
		{"bad number", "ExecStart=/usr/bin/local-eml serve --port 99999", defaultPort},
		{"empty", "", defaultPort},
	}
	for _, c := range cases {
		if got := portFromRegistration(c.text); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// The registration install writes must round-trip through the parser, so a
// second install keeps the port of the first.
func TestPortFromRegistrationRoundTrip(t *testing.T) {
	for _, port := range []int{defaultPort, 9000} {
		cmd := "/home/u/.local/bin/local-eml"
		for _, a := range serveArgs(port) {
			cmd += " " + a
		}
		if got := portFromRegistration("ExecStart=" + cmd); got != port {
			t.Errorf("serveArgs(%d): parsed %d", port, got)
		}
		if got := portFromRegistration(runKeyCommandText("C:\\x\\local-eml.exe", port)); got != port {
			t.Errorf("Run key for %d: parsed %d", port, got)
		}
	}
}

// runKeyCommandText mirrors runKeyCommand (Windows-only) for this test.
func runKeyCommandText(exe string, port int) string {
	s := `"` + exe + `"`
	for _, a := range backgroundArgs(port) {
		s += " " + a
	}
	return s
}

func TestParseInstallFlagsPortSet(t *testing.T) {
	if _, port, set := parseInstallFlags(nil); set || port != defaultPort {
		t.Errorf("no flags: port %d, set %v", port, set)
	}
	if _, port, set := parseInstallFlags([]string{"--port", "9000"}); !set || port != 9000 {
		t.Errorf("--port 9000: port %d, set %v", port, set)
	}
	if yes, _, set := parseInstallFlags([]string{"--yes"}); !yes || set {
		t.Errorf("--yes: yes %v, set %v", yes, set)
	}
}
