package hwprobe

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNvidiaSMI(t *testing.T) {
	out := []byte("NVIDIA GeForce RTX 4070, 12282\nNVIDIA GeForce GTX 1050, 2048\nbroken line\n, \n")
	g := parseNvidiaSMI(out)
	if len(g) != 2 || g[0].Name != "NVIDIA GeForce RTX 4070" || g[0].VRAM != 12282<<20 || g[1].VRAM != 2048<<20 {
		t.Fatalf("%+v", g)
	}
}

func TestParseMeminfo(t *testing.T) {
	if got := parseMeminfo("MemFree: 1 kB\nMemTotal:       16303532 kB\n"); got != 16303532<<10 {
		t.Fatal(got)
	}
	if parseMeminfo("nothing") != 0 {
		t.Fatal("want 0")
	}
}

// A discrete card is listed; an integrated chip's small carve-out isn't.
func TestAMDFromSysfs(t *testing.T) {
	drm := t.TempDir()
	card := func(n, vram, name string) {
		d := filepath.Join(drm, n, "device")
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(d, "mem_info_vram_total"), []byte(vram+"\n"), 0o644)
		if name != "" {
			_ = os.WriteFile(filepath.Join(d, "product_name"), []byte(name+"\n"), 0o644)
		}
	}
	card("card0", "536870912", "")
	card("card1", "17163091968", "Radeon RX 7800 XT")
	g := amdGPUs(drm)
	if len(g) != 1 || g[0].Name != "Radeon RX 7800 XT" || g[0].VRAM != 17163091968 || g[0].Vendor != "amd" {
		t.Fatalf("%+v", g)
	}
}

func TestProbeRuns(t *testing.T) {
	h := Probe(t.Context())
	t.Logf("%+v", h)
}
