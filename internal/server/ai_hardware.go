package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/hwhang0917/local-eml/internal/hwprobe"
)

// Suggesting a model for this computer. Ask only works with models that can
// call tools, so the suggestion comes from a short list of those rather than
// from a general catalogue. Qwen 3 is the list: every size calls tools in
// Ollama, and it handles Korean and Japanese mail well. Sizes are Ollama's
// default (4-bit) downloads.

const gb = 1 << 30

type aiCatalogModel struct {
	Name string  `json:"name"`
	Size float64 `json:"size_gb"`
	// CPUOK: fast enough without a GPU. qwen3:30b is a mixture of experts
	// that only runs about 3B parameters per word, so it stays usable on a
	// CPU with enough RAM; the dense 14B and 32B don't.
	CPUOK bool `json:"cpu_ok"`
}

var aiCatalog = []aiCatalogModel{
	{"qwen3:4b", 2.5, true},
	{"qwen3:8b", 5.2, true},
	{"qwen3:14b", 9.3, false},
	{"qwen3:30b", 19, true},
	{"qwen3:32b", 20, false},
}

// aiFallbackModel is suggested when nothing on the list fits, with a warning
// that answers will be poor.
var aiFallbackModel = aiCatalogModel{"qwen3:1.7b", 1.4, true}

// aiOverheadGB is what a model needs beyond its download: the conversation
// memory for Ask's 16K-token context plus working space, roughly.
const aiOverheadGB = 2.5

type aiSuggestion struct {
	// Accel: nvidia, amd, apple or cpu.
	Accel    string           `json:"accel"`
	Hardware hwprobe.Hardware `json:"hardware"`
	// Budget is the memory a model may use, in bytes.
	Budget uint64  `json:"budget"`
	Model  string  `json:"model"`
	SizeGB float64 `json:"size_gb"`
	// TooSmall: even the smallest listed model doesn't fit; the suggestion
	// is a tiny model that will answer badly.
	TooSmall bool `json:"too_small,omitempty"`
	// Unknown: memory couldn't be read at all.
	Unknown bool `json:"unknown,omitempty"`
}

// suggestModel picks the largest listed model that fits the memory a model
// can use on this hardware.
func suggestModel(h hwprobe.Hardware) aiSuggestion {
	s := aiSuggestion{Hardware: h}
	var vram uint64
	for _, g := range h.GPUs {
		vram += g.VRAM
	}
	switch {
	case len(h.GPUs) > 0:
		s.Accel = h.GPUs[0].Vendor
		s.Budget = vram
	case h.Unified:
		// macOS lets the GPU use about two thirds of memory, three
		// quarters on larger machines.
		s.Accel = "apple"
		s.Budget = h.RAM * 2 / 3
		if h.RAM > 36*gb {
			s.Budget = h.RAM * 3 / 4
		}
	default:
		// Without a GPU the model shares RAM with everything else.
		s.Accel = "cpu"
		s.Budget = h.RAM / 2
	}
	if s.Budget == 0 {
		s.Unknown = true
		s.Model, s.SizeGB = "qwen3:8b", 5.2
		return s
	}
	pick := aiFallbackModel
	s.TooSmall = true
	for _, m := range aiCatalog {
		if s.Accel == "cpu" && !m.CPUOK {
			continue
		}
		if uint64((m.Size+aiOverheadGB)*gb) <= s.Budget {
			pick, s.TooSmall = m, false
		}
	}
	s.Model, s.SizeGB = pick.Name, pick.Size
	return s
}

// GET /api/ai/hardware suggests a model for this computer.
func (s *Server) handleAIHardware(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, suggestModel(hwprobe.Probe(r.Context())))
}

// aiLoaded is how much of a loaded model sits in GPU memory.
type aiLoaded struct {
	Loaded   bool   `json:"loaded"`
	Model    string `json:"model,omitempty"`
	Size     uint64 `json:"size,omitempty"`
	SizeVRAM uint64 `json:"size_vram,omitempty"`
}

// GET /api/ai/loaded asks Ollama (/api/ps) whether the chosen model is loaded
// and how much of it is on the GPU. Part of it on the CPU makes answers much
// slower: a sign to pick a smaller model.
func (s *Server) handleAILoaded(w http.ResponseWriter, r *http.Request) {
	c, err := s.aiConfig(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := aiLoaded{}
	if c.Model != "" {
		if l, err := ollamaLoaded(r.Context(), c.URL, c.Model); err == nil {
			out = l
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func ollamaLoaded(ctx context.Context, base, model string) (aiLoaded, error) {
	if _, err := checkAIURL(base); err != nil {
		return aiLoaded{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/ps", nil)
	if err != nil {
		return aiLoaded{}, err
	}
	resp, err := aiClient.Do(req)
	if err != nil {
		return aiLoaded{}, err
	}
	defer resp.Body.Close()
	var ps struct {
		Models []struct {
			Name     string `json:"name"`
			Model    string `json:"model"`
			Size     uint64 `json:"size"`
			SizeVRAM uint64 `json:"size_vram"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&ps); err != nil {
		return aiLoaded{}, err
	}
	for _, m := range ps.Models {
		if m.Name == model || m.Model == model {
			return aiLoaded{Loaded: true, Model: model, Size: m.Size, SizeVRAM: m.SizeVRAM}, nil
		}
	}
	return aiLoaded{}, nil
}
