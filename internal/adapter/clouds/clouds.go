// Package clouds implements port.Clouds with the clouds' own programs: hcloud, aws and
// gcloud. They know how the user is signed in, so the cockpit never sees a key.
//
// Contract: only commands that list something are run.
package clouds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const patience = 40 * time.Second // gcloud is in no hurry

type cloud struct {
	program string
	args    []string
	read    func([]byte) ([]fleet.Rented, error)
}

var clouds = map[fleet.Place]cloud{
	fleet.Hetzner: {"hcloud", []string{"server", "list", "-o", "json"}, hetzner},
	fleet.AWS:     {"aws", []string{"ec2", "describe-instances", "--output", "json", "--no-cli-pager", "--max-items", "200", "--cli-connect-timeout", "10"}, aws},
	fleet.GCP:     {"gcloud", []string{"compute", "instances", "list", "--format", "json", "--limit", "200", "--quiet"}, gcp},
}

// CLIs implements port.Clouds.
type CLIs struct{}

var _ port.Clouds = CLIs{}

// Servers implements port.Clouds.
func (CLIs) Servers(ctx context.Context, p fleet.Place) ([]fleet.Rented, error) {
	c, ok := clouds[p]
	if !ok {
		return nil, fmt.Errorf("%s has no list of machines", p)
	}
	file, err := exec.LookPath(c.program)
	if err != nil {
		return nil, fmt.Errorf("install and sign in to %s first: %w", c.program, port.ErrNotInstalled)
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	cmd := exec.CommandContext(ctx, file, c.args...) //nolint:gosec // a command from the table above
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s takes too long: %w", c.program, ctx.Err())
		}
		if e, ok := errors.AsType[*exec.ExitError](err); ok {
			if why := why(string(e.Stderr)); why != "" {
				return nil, errors.New(c.program + " says: " + why)
			}
		}
		return nil, fmt.Errorf("run %s: %w", c.program, err)
	}
	rs, err := c.read(out)
	if err != nil {
		return nil, fmt.Errorf("read the answer of %s: %w", c.program, err)
	}
	return rs, nil
}

// why is the first line of an error that says something.
func why(stderr string) string {
	for l := range strings.SplitSeq(stderr, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			r := []rune(l)
			return string(r[:min(len(r), 240)])
		}
	}
	return ""
}

func hetzner(b []byte) ([]fleet.Rented, error) {
	type place struct {
		Name string `json:"name"`
	}
	var in []struct {
		Name     string    `json:"name"`
		Status   string    `json:"status"`
		Created  time.Time `json:"created"`
		Location place     `json:"location"`
		Center   struct {
			Location place `json:"location"`
		} `json:"datacenter"`
		Type struct {
			Name   string  `json:"name"`
			Cores  int     `json:"cores"`
			Memory float64 `json:"memory"`
			Prices []struct {
				Location string `json:"location"`
				Hourly   struct {
					Gross string `json:"gross"`
				} `json:"price_hourly"`
			} `json:"prices"`
		} `json:"server_type"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err //nolint:wrapcheck // Servers says what it is about
	}
	out := make([]fleet.Rented, 0, len(in))
	for _, x := range in {
		r := fleet.Rented{Name: x.Name, Kind: x.Type.Name, Region: x.Location.Name, State: x.Status, On: x.Status == "running", Cores: x.Type.Cores, MemGB: x.Type.Memory, Since: x.Created, Currency: "€"}
		if r.Region == "" {
			r.Region = x.Center.Location.Name
		}
		for _, p := range x.Type.Prices {
			if v, err := strconv.ParseFloat(p.Hourly.Gross, 64); err == nil && p.Location == r.Region {
				r.Hourly = v
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func aws(b []byte) ([]fleet.Rented, error) {
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil, nil // it says nothing if there is nothing
	}
	var in struct {
		Reservations []struct {
			Instances []struct {
				ID    string `json:"InstanceId"`
				Type  string `json:"InstanceType"`
				State struct {
					Name string `json:"Name"`
				} `json:"State"`
				Placement struct {
					Zone string `json:"AvailabilityZone"`
				} `json:"Placement"`
				Launched time.Time `json:"LaunchTime"`
				CPU      struct {
					Cores   int `json:"CoreCount"`
					Threads int `json:"ThreadsPerCore"`
				} `json:"CpuOptions"`
				Tags []struct{ Key, Value string } `json:"Tags"`
			} `json:"Instances"`
		} `json:"Reservations"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err //nolint:wrapcheck // as above
	}
	var out []fleet.Rented
	for _, r := range in.Reservations {
		for _, x := range r.Instances {
			if x.State.Name == "terminated" {
				continue // gone, but listed for another hour
			}
			m := fleet.Rented{Name: x.ID, Kind: x.Type, Region: x.Placement.Zone, State: x.State.Name, On: x.State.Name == "running", Cores: x.CPU.Cores * max(x.CPU.Threads, 1), Since: x.Launched}
			for _, t := range x.Tags {
				if t.Key == "Name" && t.Value != "" {
					m.Name = t.Value
				}
			}
			out = append(out, m)
		}
	}
	return out, nil
}

func gcp(b []byte) ([]fleet.Rented, error) {
	var in []struct {
		Name    string    `json:"name"`
		Type    string    `json:"machineType"`
		Status  string    `json:"status"`
		Zone    string    `json:"zone"`
		Created time.Time `json:"creationTimestamp"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err //nolint:wrapcheck // as above
	}
	out := make([]fleet.Rented, 0, len(in))
	for _, x := range in {
		out = append(out, fleet.Rented{Name: x.Name, Kind: path.Base(x.Type), Region: path.Base(x.Zone), State: strings.ToLower(x.Status), On: x.Status == "RUNNING", Since: x.Created})
	}
	return out, nil
}
