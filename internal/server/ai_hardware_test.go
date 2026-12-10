package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/hwprobe"
)

func TestSuggestModel(t *testing.T) {
	gpu := func(gib uint64) hwprobe.Hardware {
		return hwprobe.Hardware{RAM: 32 * gb, GPUs: []hwprobe.GPU{{Name: "g", Vendor: "nvidia", VRAM: gib * gb}}}
	}
	cases := []struct {
		name  string
		h     hwprobe.Hardware
		model string
		accel string
		small bool
	}{
		{"8 GB GPU", gpu(8), "qwen3:4b", "nvidia", false},
		// Reported on an RTX 3080 Ti: qwen3:14b loaded only 80% on the GPU.
		{"12 GB GPU", gpu(12), "qwen3:8b", "nvidia", false},
		{"16 GB GPU", gpu(16), "qwen3:14b", "nvidia", false},
		{"24 GB GPU", gpu(24), "qwen3:14b", "nvidia", false},
		{"32 GB GPU", gpu(32), "qwen3:32b", "nvidia", false},
		{"6 GB GPU", gpu(6), "qwen3:1.7b", "nvidia", true},
		{"16 GB Mac", hwprobe.Hardware{RAM: 16 * gb, Unified: true}, "qwen3:8b", "apple", false},
		{"64 GB Mac", hwprobe.Hardware{RAM: 64 * gb, Unified: true}, "qwen3:32b", "apple", false},
		{"16 GB no GPU", hwprobe.Hardware{RAM: 16 * gb}, "qwen3:8b", "cpu", false},
		// Dense 14B and 32B are too slow on a CPU; the 30B mixture of
		// experts isn't.
		{"64 GB no GPU", hwprobe.Hardware{RAM: 64 * gb}, "qwen3:30b", "cpu", false},
		{"32 GB no GPU", hwprobe.Hardware{RAM: 32 * gb}, "qwen3:8b", "cpu", false},
	}
	for _, c := range cases {
		s := suggestModel(c.h)
		if s.Model != c.model || s.Accel != c.accel || s.TooSmall != c.small {
			t.Errorf("%s: got %s/%s small=%v, want %s/%s small=%v", c.name, s.Model, s.Accel, s.TooSmall, c.model, c.accel, c.small)
		}
	}
	if s := suggestModel(hwprobe.Hardware{}); !s.Unknown || s.Model == "" {
		t.Errorf("unknown hardware: %+v", s)
	}
}

func TestAILoadedReadsOllamaPS(t *testing.T) {
	s, _ := newDriftServer(t)
	ol := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ps" {
			_, _ = io.WriteString(w, `{"models":[{"name":"qwen3:8b","model":"qwen3:8b","size":7000000000,"size_vram":4200000000}]}`)
		}
	}))
	t.Cleanup(ol.Close)
	if code, body := putAI(t, s, `{"url":"`+ol.URL+`","model":"qwen3:8b"}`); code != http.StatusOK {
		t.Fatal(code, body)
	}
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/ai/loaded", nil))
	if !strings.Contains(rec.Body.String(), `"loaded":true`) || !strings.Contains(rec.Body.String(), `"size_vram":4200000000`) {
		t.Fatalf("%s", rec.Body)
	}
	rec = httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/ai/hardware", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"model":"qwen3:`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
