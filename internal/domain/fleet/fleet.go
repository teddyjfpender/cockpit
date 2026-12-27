// Package fleet describes the computers a swarm runs on, and what they cost.
package fleet

// Place is a provider of computers.
type Place string

// Places.
const (
	Local   Place = "local"
	Hetzner Place = "hetzner"
	AWS     Place = "aws"
	GCP     Place = "gcp"
)

// Places lists them in the order they are shown.
var Places = []Place{Local, Hetzner, AWS, GCP}

// String is the name shown for a place.
func (p Place) String() string {
	return map[Place]string{Local: "THIS COMPUTER", Hetzner: "HETZNER", AWS: "AWS", GCP: "GCP"}[p]
}

// Status is what a host is doing.
type Status uint8

// Host statuses.
const (
	Up Status = iota
	Starting
	Draining
	Stopped
	Unreachable
)

// String is the word shown for a status.
func (s Status) String() string {
	return [...]string{"UP", "STARTING", "DRAINING", "STOPPED", "UNREACHABLE"}[s]
}

// Service is a program that runs on a host.
type Service struct {
	Name    string
	Healthy bool
	CPU     float64 // 0 to 1
	MemGB   float64
	Note    string
}

// Host is one computer.
type Host struct {
	Name     string
	Place    Place
	Region   string
	Kind     string // the provider's name for the machine type
	Status   Status
	Cores    []float64 // load of each, 0 to 1
	MemGB    float64
	MemUsed  float64
	DiskUsed float64 // 0 to 1
	NetMbps  float64
	Agents   int
	Slots    int // how many agents it is meant to hold
	Hourly   float64
	UpHours  float64
	Services []Service
	CPU      []float64 // recent average load, oldest first
}

// Load is the average over all cores.
func (h *Host) Load() float64 {
	if len(h.Cores) == 0 {
		return 0
	}
	sum := 0.0
	for _, c := range h.Cores {
		sum += c
	}
	return sum / float64(len(h.Cores))
}

// Bill is the spending of one source: a cloud, or a model provider.
type Bill struct {
	Name     string
	Model    bool // a model provider rather than a cloud
	Month    float64
	Forecast float64
	Daily    []float64 // this month so far
}

// Budget is the limit the swarm must stay inside.
type Budget struct {
	Monthly float64
	Bills   []Bill
}

// Spent is this month's total so far.
func (b Budget) Spent() float64 {
	t := 0.0
	for _, x := range b.Bills {
		t += x.Month
	}
	return t
}

// Forecast is the expected total at the end of the month.
func (b Budget) Forecast() float64 {
	t := 0.0
	for _, x := range b.Bills {
		t += x.Forecast
	}
	return t
}
