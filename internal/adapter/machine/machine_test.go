package machine

import (
	"testing"
	"time"
)

func TestVitals(t *testing.T) {
	c := &Computer{}
	v, err := c.Vitals(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Cores) == 0 || v.MemGB <= 0 || v.MemUsed <= 0 || v.MemUsed > v.MemGB || v.Total() < 0 || v.Total() > 1 {
		t.Errorf("got %+v", v)
	}
}

func TestRate(t *testing.T) {
	c := &Computer{}
	now := time.Now()
	if _, _, known := c.rate(now, 1000, 1000); known {
		t.Error("the first reading has no rate")
	}
	if in, out, known := c.rate(now.Add(2*time.Second), 5000, 2000); !known || in != 2000 || out != 500 {
		t.Errorf("got %v, %v", in, out)
	}
	if _, _, known := c.rate(now.Add(3*time.Second), 10, 10); known {
		t.Error("the counters began again")
	}
}

func TestProcesses(t *testing.T) {
	ps := processes("  50.0 1048576 /usr/local/bin/claude\n 25,0 1048576 claude\n 90.0 2048 /Applications/Big Thing.app/Contents/MacOS/Big Thing\n\nnonsense\n")
	if len(ps) != 2 || ps[0].Name != "Big Thing" || ps[0].Agent {
		t.Fatalf("got %+v", ps)
	}
	if p := ps[1]; p.Count != 2 || p.CPU != 0.75 || p.MemGB != 2 || !p.Agent {
		t.Errorf("got %+v", p)
	}
}
