//go:build !windows

package system

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
)

// CPUInfo holds host CPU usage as a percentage (0-100).
type CPUInfo struct {
	UsagePercent float64
}

// The /proc/stat counters from the previous ReadCPUInfo call.
var (
	cpuMu     sync.Mutex
	lastIdle  int64
	lastTotal int64
)

// ReadCPUInfo returns the CPU usage since the previous call, read from
// /proc/stat. The first call returns the average since boot.
func ReadCPUInfo() (CPUInfo, error) {
	idle, total, err := readCPUSample()
	if err != nil {
		return CPUInfo{}, err
	}

	cpuMu.Lock()
	idleDelta := idle - lastIdle
	totalDelta := total - lastTotal
	lastIdle = idle
	lastTotal = total
	cpuMu.Unlock()

	if totalDelta <= 0 {
		return CPUInfo{}, nil
	}
	usage := (1.0 - float64(idleDelta)/float64(totalDelta)) * 100
	if usage < 0 {
		usage = 0
	}
	return CPUInfo{UsagePercent: usage}, nil
}

func readCPUSample() (idle, total int64, err error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, fmt.Errorf("cpu: open /proc/stat: %w", err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return 0, 0, fmt.Errorf("cpu: unexpected /proc/stat format")
		}
		var sum int64
		for i := 1; i < len(fields); i++ {
			v, _ := strconv.ParseInt(fields[i], 10, 64)
			sum += v
			if i == 4 { // idle is the 4th value (index 4)
				idle = v
			}
		}
		return idle, sum, nil
	}
	return 0, 0, fmt.Errorf("cpu: no cpu line in /proc/stat")
}
