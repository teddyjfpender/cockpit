package fleet

import "time"

// Vitals is how this computer is doing. None of it is simulated.
type Vitals struct {
	At        time.Time
	System    string
	Cores     []float64 // load of each, 0 to 1
	Load      float64   // programs that want a core, over the last minute
	MemGB     float64
	MemUsed   float64
	DiskGB    float64
	DiskUsed  float64
	In, Out   float64 // network, bytes a second
	Rated     bool    // In and Out are known: the first look has nothing to compare with
	Up        time.Duration
	Processes []Process // the busiest first
}

// Total is the load over all cores, 0 to 1.
func (v *Vitals) Total() float64 {
	if len(v.Cores) == 0 {
		return 0
	}
	t := 0.0
	for _, c := range v.Cores {
		t += c
	}
	return t / float64(len(v.Cores))
}

// Process is a group of programs of one name.
type Process struct {
	Name  string
	Count int
	CPU   float64 // cores in use
	MemGB float64
	Agent bool // it is an AI tool
}

// Rented is a machine that the user really has at a cloud.
type Rented struct {
	Name     string
	Kind     string
	Region   string
	State    string // the provider's own word
	On       bool
	Cores    int
	MemGB    float64
	Since    time.Time
	Hourly   float64 // 0 if unknown
	Currency string
}

// Clouds lists the places that machines can be read from.
var Clouds = []Place{Hetzner, AWS, GCP}
