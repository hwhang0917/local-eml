package server

import (
	"slices"
	"testing"
)

func TestSplitPickedFolder(t *testing.T) {
	top, sub, ok := splitPickedFolder([]string{"mail", "mail/Inbox", "mail\\Inbox\\2019"})
	if !ok || top != "mail" || !slices.Equal(sub, []string{"", "Inbox", "Inbox/2019"}) {
		t.Fatalf("got %q %q %v", top, sub, ok)
	}
	for _, dirs := range [][]string{nil, {""}, {"a", "b"}} {
		if _, _, ok := splitPickedFolder(dirs); ok {
			t.Errorf("%q: want not a picked folder", dirs)
		}
	}
}
