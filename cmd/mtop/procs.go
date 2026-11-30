package main

import (
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Proc is one process row. CPU is percent of one core (can exceed 100).
type Proc struct {
	PID  int
	Name string
	CPU  float64
	Mem  uint64 // resident bytes
}

// procCollector turns cumulative CPU time from successive `ps` runs into
// current CPU%. One `ps` call per tick is far cheaper than per-process
// lookups, which on macOS without cgo would spawn `ps` once per process.
type procCollector struct {
	prevAt  time.Time
	prevCPU map[int]float64 // pid -> cumulative CPU seconds
}

func newProcCollector() *procCollector {
	c := &procCollector{}
	c.collect() // prime counters
	return c
}

func (c *procCollector) collect() []Proc {
	out, err := exec.Command("ps", "-axo", "pid=,time=,rss=,comm=").Output()
	if err != nil {
		return nil
	}
	now := time.Now()
	dt := now.Sub(c.prevAt).Seconds()
	procs, cpu := parsePS(string(out))
	for i := range procs {
		if prev, ok := c.prevCPU[procs[i].PID]; ok && dt > 0 {
			procs[i].CPU = max(0, cpu[procs[i].PID]-prev) / dt * 100
		}
	}
	c.prevAt, c.prevCPU = now, cpu
	sortProcs(procs)
	return procs
}

// sortProcs orders by CPU, then resident memory.
func sortProcs(p []Proc) {
	sort.SliceStable(p, func(i, j int) bool {
		if a, b := p[i].CPU, p[j].CPU; a != b {
			return a > b
		}
		return p[i].Mem > p[j].Mem
	})
}

// parsePS parses `ps -axo pid=,time=,rss=,comm=` output. comm may contain
// spaces and, on macOS, is a full path.
func parsePS(s string) ([]Proc, map[int]float64) {
	var procs []Proc
	cpu := map[int]float64{}
	for _, ln := range strings.Split(s, "\n") {
		f := strings.Fields(ln)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		rss, err2 := strconv.ParseUint(f[2], 10, 64)
		t, ok := parseCPUTime(f[1])
		if err1 != nil || err2 != nil || !ok {
			continue
		}
		// Re-find comm in the raw line to keep any spaces in it.
		rest := strings.TrimSpace(ln)
		for range 3 {
			rest = strings.TrimSpace(rest[strings.IndexAny(rest, " \t"):])
		}
		if strings.HasPrefix(rest, "/") { // macOS full path; Linux names like kworker/0:1 stay
			rest = filepath.Base(rest)
		}
		procs = append(procs, Proc{PID: pid, Name: rest, Mem: rss * kib})
		cpu[pid] = t
	}
	return procs, cpu
}

// parseCPUTime parses ps TIME: "[dd-][hh:]mm:ss[.cc]" (Linux) or "mmm:ss.cc" (macOS).
func parseCPUTime(s string) (float64, bool) {
	var days float64
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil {
			return 0, false
		}
		days, s = float64(n), rest
	}
	var secs float64
	for _, part := range strings.Split(s, ":") {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, false
		}
		secs = secs*60 + v
	}
	return days*86400 + secs, true
}
