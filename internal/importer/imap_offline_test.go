package importer

import (
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/netguard"
)

// Offline mode refuses IMAP before the server's name is even looked up.
func TestDialIMAPRefusedOffline(t *testing.T) {
	netguard.SetOffline(true)
	t.Cleanup(func() { netguard.SetOffline(false) })
	for _, port := range []int{993, 143} {
		_, _, err := dialIMAP(IMAPConfig{Host: "imap.example.invalid", Port: port, Username: "u", Password: "p"}, nil)
		if err == nil || !strings.Contains(err.Error(), netguard.ErrOffline.Error()) {
			t.Fatalf("port %d: got %v, want the offline refusal", port, err)
		}
	}
}
