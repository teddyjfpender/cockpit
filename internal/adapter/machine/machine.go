// Package machine implements port.Machine: it measures the computer that the cockpit
// runs on. Of other programs it reads names only, never arguments, which may hold
// secrets.
package machine

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"

	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const gb = 1 << 30

// Computer implements port.Machine. Rates are measured from one reading to the next.
type Computer struct {
	mu      sync.Mutex
	at      time.Time
	in, out uint64
}

var _ port.Machine = (*Computer)(nil)

// Vitals implements port.Machine.
func (c *Computer) Vitals(ctx context.Context) (fleet.Vitals, error) {
	v := fleet.Vitals{At: time.Now(), System: runtime.GOOS}
	cores, err := cpu.PercentWithContext(ctx, 0, true)
	if err != nil {
		return v, fmt.Errorf("measure the processor: %w", err)
	}
	for _, x := range cores {
		v.Cores = append(v.Cores, min(max(x/100, 0), 1))
	}
	m, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return v, fmt.Errorf("measure the memory: %w", err)
	}
	v.MemGB, v.MemUsed = float64(m.Total)/gb, float64(m.Total-m.Available)/gb
	// What follows is worth less than the page, so a system without it is fine.
	if d, err := disk.UsageWithContext(ctx, root()); err == nil {
		v.DiskGB, v.DiskUsed = float64(d.Total)/gb, float64(d.Total-d.Free)/gb
	}
	if l, err := load.AvgWithContext(ctx); err == nil {
		v.Load = l.Load1
	}
	if i, err := host.InfoWithContext(ctx); err == nil {
		v.Up = time.Duration(i.Uptime) * time.Second
		v.System = strings.TrimSpace(i.Platform + " " + i.PlatformVersion)
	}
	if n, err := net.IOCountersWithContext(ctx, false); err == nil && len(n) == 1 {
		v.In, v.Out, v.Rated = c.rate(v.At, n[0].BytesRecv, n[0].BytesSent)
	}
	if runtime.GOOS != "windows" {
		if b, err := exec.CommandContext(ctx, "ps", "-axo", "pcpu=,rss=,comm=").Output(); err == nil {
			v.Processes = processes(string(b))
		}
	}
	return v, nil
}

func root() string {
	switch runtime.GOOS {
	case "windows":
		return `C:\`
	case "darwin":
		return "/System/Volumes/Data" // / is a small read-only volume there
	}
	return "/"
}

func (c *Computer) rate(now time.Time, in, out uint64) (down, up float64, known bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	was, wasIn, wasOut := c.at, c.in, c.out
	c.at, c.in, c.out = now, in, out
	dt := now.Sub(was).Seconds()
	if was.IsZero() || dt <= 0 || in < wasIn || out < wasOut { // counters start again at times
		return 0, 0, false
	}
	return float64(in-wasIn) / dt, float64(out-wasOut) / dt, true
}

// agents are the programs that run AI agents.
var agents = []string{"claude", "codex", "opencode", "agy", "antigravity", "grok", "cursor-agent", "crush", "gemini", "ollama", "llama-server"}

// processes adds up the programs of each name.
func processes(ps string) []fleet.Process {
	by := map[string]*fleet.Process{}
	for l := range strings.SplitSeq(ps, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		used, err1 := strconv.ParseFloat(strings.Replace(f[0], ",", ".", 1), 64)
		rss, err2 := strconv.ParseFloat(f[1], 64)
		if err1 != nil || err2 != nil {
			continue
		}
		name := path.Base(strings.Join(f[2:], " "))
		p := by[name]
		if p == nil {
			p = &fleet.Process{Name: name, Agent: slices.Contains(agents, name)}
			by[name] = p
		}
		p.Count++
		p.CPU += used / 100
		p.MemGB += rss / (1 << 20)
	}
	out := make([]fleet.Process, 0, len(by))
	for _, p := range by {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b fleet.Process) int {
		return cmp.Or(cmp.Compare(b.CPU, a.CPU), cmp.Compare(b.MemGB, a.MemGB), cmp.Compare(a.Name, b.Name))
	})
	return out
}
