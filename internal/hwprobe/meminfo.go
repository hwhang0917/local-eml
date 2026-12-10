package hwprobe

import (
	"strconv"
	"strings"
)

// parseMeminfo returns MemTotal from /proc/meminfo, in bytes.
func parseMeminfo(s string) uint64 {
	for _, line := range strings.Split(s, "\n") {
		rest, ok := strings.CutPrefix(line, "MemTotal:")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			return 0
		}
		kb, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			return 0
		}
		return kb << 10
	}
	return 0
}
