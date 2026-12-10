//go:build !linux && !darwin && !windows

package hwprobe

func totalRAM() uint64 { return 0 }
