//go:build wails && windows

package main

import "golang.org/x/sys/windows/registry"

// webView2Client is the WebView2 Runtime's id in Edge's updater, where an
// installed runtime records its version.
const webView2Client = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

// windowAvailable reports whether the WebView2 Runtime is installed. Windows
// 11 ships it and Windows 10 gets it with Edge; without it app mode opens a
// browser window instead.
func windowAvailable() (ok bool, why string) {
	for _, loc := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\`},
		{registry.CURRENT_USER, `Software\Microsoft\EdgeUpdate\Clients\`},
	} {
		k, err := registry.OpenKey(loc.root, loc.path+webView2Client, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("pv")
		k.Close()
		if err == nil && v != "" && v != "0.0.0.0" {
			return true, ""
		}
	}
	return false, "the WebView2 Runtime is not installed"
}
