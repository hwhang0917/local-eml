// Package hwprobe finds out how much memory a local AI model could use on
// this computer: the GPUs' own memory, or on Apple Silicon and machines
// without a GPU, the system RAM. It runs only local commands and reads local
// files (nvidia-smi, /sys, sysctl); nothing goes over the network.
package hwprobe

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GPU is one graphics card with memory of its own.
type GPU struct {
	Name   string `json:"name"`
	Vendor string `json:"vendor"` // nvidia, amd
	VRAM   uint64 `json:"vram"`   // bytes
}

// Hardware is what a model could run on.
type Hardware struct {
	GPUs []GPU `json:"gpus"`
	// RAM is the total system memory in bytes, 0 if unknown.
	RAM uint64 `json:"ram"`
	// Unified is set on Apple Silicon, where the GPU shares system memory.
	Unified bool `json:"unified"`
}

// probeTimeout bounds each command, so a hung driver can't hold the page.
const probeTimeout = 4 * time.Second

var (
	once   sync.Once
	cached Hardware
)

// Probe inspects the machine once per process; hardware doesn't change while
// Local Eml runs.
func Probe(ctx context.Context) Hardware {
	once.Do(func() { cached = probe(ctx) })
	return cached
}

func probe(ctx context.Context) Hardware {
	h := Hardware{RAM: totalRAM()}
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		h.Unified = true
		return h
	}
	h.GPUs = append(h.GPUs, nvidiaGPUs(ctx)...)
	if runtime.GOOS == "linux" {
		h.GPUs = append(h.GPUs, amdGPUs("/sys/class/drm")...)
	}
	return h
}

// nvidiaSMI finds nvidia-smi: on PATH, or where WSL mounts the Windows driver.
func nvidiaSMI() string {
	if p, err := exec.LookPath("nvidia-smi"); err == nil {
		return p
	}
	for _, p := range []string{"/usr/lib/wsl/lib/nvidia-smi", `C:\Windows\System32\nvidia-smi.exe`} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func nvidiaGPUs(ctx context.Context) []GPU {
	bin := nvidiaSMI()
	if bin == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--query-gpu=name,memory.total", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil
	}
	return parseNvidiaSMI(out)
}

// parseNvidiaSMI reads lines like "NVIDIA GeForce RTX 4070, 12282" (MiB).
func parseNvidiaSMI(out []byte) []GPU {
	var gpus []GPU
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		name, mib, ok := strings.Cut(sc.Text(), ",")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(mib), 10, 64)
		if err != nil || n == 0 {
			continue
		}
		gpus = append(gpus, GPU{Name: strings.TrimSpace(name), Vendor: "nvidia", VRAM: n << 20})
	}
	return gpus
}

// amdGPUs reads the amdgpu driver's VRAM size from sysfs. Integrated Radeon
// chips report a small carve-out (under 2 GiB) and are left out: a model
// would run from system memory there anyway.
func amdGPUs(drm string) []GPU {
	cards, _ := filepath.Glob(filepath.Join(drm, "card[0-9]*", "device", "mem_info_vram_total"))
	var gpus []GPU
	for _, f := range cards {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		if err != nil || n < 2<<30 {
			continue
		}
		name := "AMD Radeon"
		if p, err := os.ReadFile(filepath.Join(filepath.Dir(f), "product_name")); err == nil && len(bytes.TrimSpace(p)) > 0 {
			name = string(bytes.TrimSpace(p))
		}
		gpus = append(gpus, GPU{Name: name, Vendor: "amd", VRAM: n})
	}
	return gpus
}
