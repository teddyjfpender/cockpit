//go:build !windows

package clouds

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// put makes a program that only answers the one question the cockpit may ask.
func put(t *testing.T, dir, name, question, answer string) {
	t.Helper()
	script := "#!/bin/sh\ncase \"$*\" in \"" + question + "\"*) cat <<'X'\n" + answer + "\nX\n;; *) echo \"never do this: $*\" >&2; exit 1;; esac\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestServers(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "hcloud", "server list", `[{"name":"forge","status":"running","created":"2026-05-01T10:00:00Z","datacenter":{"location":{"name":"fsn1"}},
 "server_type":{"name":"ccx63","cores":48,"memory":192,"prices":[{"location":"hel1","price_hourly":{"gross":"9"}},{"location":"fsn1","price_hourly":{"gross":"0.5500"}}]}}]`)
	put(t, dir, "aws", "ec2 describe-instances", `{"Reservations":[{"Instances":[
 {"InstanceId":"i-1","InstanceType":"c8g.4xlarge","State":{"Name":"stopped"},"Placement":{"AvailabilityZone":"us-east-1a"},"LaunchTime":"2026-05-01T10:00:00+00:00","CpuOptions":{"CoreCount":16,"ThreadsPerCore":1},"Tags":[{"Key":"Name","Value":"bench"}]},
 {"InstanceId":"i-2","State":{"Name":"terminated"}}]}]}`)
	put(t, dir, "gcloud", "compute instances list", `[{"name":"prover","machineType":"https://x/zones/z/machineTypes/c4-highmem-16","status":"RUNNING","zone":"https://x/zones/europe-west4-a","creationTimestamp":"2026-05-01T10:00:00.000-07:00"}]`)
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	want := map[fleet.Place]fleet.Rented{
		fleet.Hetzner: {Name: "forge", Kind: "ccx63", Region: "fsn1", State: "running", On: true, Cores: 48, MemGB: 192, Hourly: 0.55, Currency: "€"},
		fleet.AWS:     {Name: "bench", Kind: "c8g.4xlarge", Region: "us-east-1a", State: "stopped", Cores: 16},
		fleet.GCP:     {Name: "prover", Kind: "c4-highmem-16", Region: "europe-west4-a", State: "running", On: true},
	}
	for p, w := range want {
		rs, err := CLIs{}.Servers(t.Context(), p)
		if err != nil || len(rs) != 1 {
			t.Errorf("%s: got %+v, %v", p, rs, err)
			continue
		}
		if rs[0].Since.IsZero() {
			t.Errorf("%s: it doesn't say since when", p)
		}
		w.Since = rs[0].Since
		if rs[0] != w {
			t.Errorf("%s: got %+v", p, rs[0])
		}
	}
}

func TestTroubleIsPassedOn(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	if _, err := (CLIs{}).Servers(t.Context(), fleet.Hetzner); !errors.Is(err, port.ErrNotInstalled) {
		t.Errorf("got %v", err)
	}
	put(t, dir, "hcloud", "something else", "")
	if _, err := (CLIs{}).Servers(t.Context(), fleet.Hetzner); err == nil || !strings.Contains(err.Error(), "hcloud says: never do this") {
		t.Errorf("got %v", err)
	}
	put(t, dir, "hcloud", "server list", "not json")
	if _, err := (CLIs{}).Servers(t.Context(), fleet.Hetzner); err == nil {
		t.Error("nonsense was read")
	}
	if rs, err := aws(nil); rs != nil || err != nil {
		t.Errorf("got %v, %v", rs, err)
	}
}
