package metrics

import (
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const sampleCacheTTL = 500 * time.Millisecond

type Snapshot struct {
	CPUPercent    float64 `json:"cpu_percent"`
	CPUUsedCores  float64 `json:"cpu_used_cores"`
	CPULimitCores float64 `json:"cpu_limit_cores"`
	MemUsedBytes  uint64  `json:"mem_used_bytes"`
	MemLimitBytes uint64  `json:"mem_limit_bytes"`
	MemPercent    float64 `json:"mem_percent"`
}

// Collector samples container CPU and memory usage from cgroups (v2/v1) with host fallbacks.
type Collector struct {
	mu           sync.Mutex
	lastSample   time.Time
	lastCPUUsage uint64
	hasCPUUsage  bool
	lastSnapshot Snapshot
}

func NewCollector() *Collector {
	return &Collector{}
}

func (c *Collector) Sample() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	if !c.lastSample.IsZero() && now.Sub(c.lastSample) < sampleCacheTTL {
		return c.lastSnapshot
	}

	limitCores := readCPULimitCores()
	if limitCores <= 0 {
		limitCores = float64(runtime.NumCPU())
	}
	if limitCores <= 0 {
		limitCores = 1
	}

	var cpuUsedCores float64
	var cpuPercent float64
	if usageNs, ok := readCPUUsageNs(); ok {
		if c.hasCPUUsage && !c.lastSample.IsZero() {
			deltaWallNs := now.Sub(c.lastSample).Nanoseconds()
			if deltaWallNs > 0 && usageNs >= c.lastCPUUsage {
				deltaUsageNs := usageNs - c.lastCPUUsage
				cpuUsedCores = float64(deltaUsageNs) / float64(deltaWallNs)
				cpuPercent = clamp((cpuUsedCores/limitCores)*100, 0, 100)
			}
		}
		c.lastCPUUsage = usageNs
		c.hasCPUUsage = true
	}

	memUsed, memLimit := readMemoryUsage()
	var memPercent float64
	if memLimit > 0 {
		memPercent = clamp((float64(memUsed)/float64(memLimit))*100, 0, 100)
	}

	snap := Snapshot{
		CPUPercent:    round1(cpuPercent),
		CPUUsedCores:  round2(cpuUsedCores),
		CPULimitCores: round2(limitCores),
		MemUsedBytes:  memUsed,
		MemLimitBytes: memLimit,
		MemPercent:    round1(memPercent),
	}

	c.lastSample = now
	c.lastSnapshot = snap
	return snap
}

func readCPULimitCores() float64 {
	// cgroup v2: /sys/fs/cgroup/cpu.max -> "<quota> <period>" or "max <period>"
	if raw, err := os.ReadFile("/sys/fs/cgroup/cpu.max"); err == nil {
		if cores, ok := parseCPUMax(string(raw)); ok {
			return cores
		}
	}

	// cgroup v1: cpu.cfs_quota_us / cpu.cfs_period_us
	quotaRaw, errQ := os.ReadFile("/sys/fs/cgroup/cpu/cpu.cfs_quota_us")
	periodRaw, errP := os.ReadFile("/sys/fs/cgroup/cpu/cpu.cfs_period_us")
	if errQ == nil && errP == nil {
		quota, err1 := strconv.ParseInt(strings.TrimSpace(string(quotaRaw)), 10, 64)
		period, err2 := strconv.ParseInt(strings.TrimSpace(string(periodRaw)), 10, 64)
		if err1 == nil && err2 == nil && quota > 0 && period > 0 {
			return float64(quota) / float64(period)
		}
	}

	return float64(runtime.NumCPU())
}

func readCPUUsageNs() (uint64, bool) {
	// cgroup v2: /sys/fs/cgroup/cpu.stat -> "usage_usec <val>"
	if raw, err := os.ReadFile("/sys/fs/cgroup/cpu.stat"); err == nil {
		if ns, ok := parseCPUStatUsageNs(string(raw)); ok {
			return ns, true
		}
	}

	// cgroup v1: /sys/fs/cgroup/cpuacct/cpuacct.usage (already in nanoseconds)
	if raw, err := os.ReadFile("/sys/fs/cgroup/cpuacct/cpuacct.usage"); err == nil {
		if ns, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); err == nil {
			return ns, true
		}
	}

	return 0, false
}

func readMemoryUsage() (used uint64, limit uint64) {
	hostTotal, hostAvail := readProcMeminfo()

	// cgroup v2
	if curRaw, err := os.ReadFile("/sys/fs/cgroup/memory.current"); err == nil {
		if cur, err := strconv.ParseUint(strings.TrimSpace(string(curRaw)), 10, 64); err == nil {
			used = cur
			if statRaw, err := os.ReadFile("/sys/fs/cgroup/memory.stat"); err == nil {
				inactive := parseMemoryStatInactiveFile(string(statRaw), "inactive_file")
				if inactive < used {
					used -= inactive
				}
			}
			if maxRaw, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
				maxStr := strings.TrimSpace(string(maxRaw))
				if maxStr != "" && maxStr != "max" {
					if maxVal, err := strconv.ParseUint(maxStr, 10, 64); err == nil {
						limit = maxVal
					}
				}
			}
			if limit == 0 || (hostTotal > 0 && limit > hostTotal) {
				limit = hostTotal
			}
			return used, limit
		}
	}

	// cgroup v1
	if curRaw, err := os.ReadFile("/sys/fs/cgroup/memory/memory.usage_in_bytes"); err == nil {
		if cur, err := strconv.ParseUint(strings.TrimSpace(string(curRaw)), 10, 64); err == nil {
			used = cur
			if statRaw, err := os.ReadFile("/sys/fs/cgroup/memory/memory.stat"); err == nil {
				inactive := parseMemoryStatInactiveFile(string(statRaw), "total_inactive_file")
				if inactive < used {
					used -= inactive
				}
			}
			if maxRaw, err := os.ReadFile("/sys/fs/cgroup/memory/memory.limit_in_bytes"); err == nil {
				if maxVal, err := strconv.ParseUint(strings.TrimSpace(string(maxRaw)), 10, 64); err == nil {
					limit = maxVal
				}
			}
			if limit == 0 || (hostTotal > 0 && limit > hostTotal) {
				limit = hostTotal
			}
			return used, limit
		}
	}

	// Fallback: /proc/meminfo
	if hostTotal > 0 {
		if hostAvail <= hostTotal {
			used = hostTotal - hostAvail
		}
		limit = hostTotal
	}
	return used, limit
}

func readProcMeminfo() (total uint64, available uint64) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		valKB, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total = valKB * 1024
		case "MemAvailable:":
			available = valKB * 1024
		}
	}
	return total, available
}

func parseCPUMax(content string) (float64, bool) {
	fields := strings.Fields(strings.TrimSpace(content))
	if len(fields) < 2 || fields[0] == "max" {
		return 0, false
	}
	quota, err1 := strconv.ParseInt(fields[0], 10, 64)
	period, err2 := strconv.ParseInt(fields[1], 10, 64)
	if err1 != nil || err2 != nil || quota <= 0 || period <= 0 {
		return 0, false
	}
	return float64(quota) / float64(period), true
}

func parseCPUStatUsageNs(content string) (uint64, bool) {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "usage_usec" {
			usec, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				return 0, false
			}
			return usec * 1000, true
		}
	}
	return 0, false
}

func parseMemoryStatInactiveFile(content, key string) uint64 {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == key {
			val, err := strconv.ParseUint(fields[1], 10, 64)
			if err == nil {
				return val
			}
		}
	}
	return 0
}

func clamp(val, min, max float64) float64 {
	if val < min {
		return min
	}
	if val > max {
		return max
	}
	return val
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
