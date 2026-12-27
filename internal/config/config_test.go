package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/teddyjfpender/cockpit/internal/domain/stack"
)

func TestSaveAndLoadKeepEverything(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "config.json")
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	c.Theme = "abyss"
	write := c.Save()
	c.Theme = "only tried"
	if err := c.SetSignIn("gh"); err != nil {
		t.Fatal(err)
	}
	if err := write(); err != nil { // it may run late, and must not undo the sign-in
		t.Fatal(err)
	}
	d, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if d.Theme != "abyss" || d.SignIn() != "gh" || d.Ref(stack.VM).Name != "cairo-vm-c" || !d.Ref(stack.SNOS).IsZero() {
		t.Errorf("read back %+v", d)
	}
}

func TestABadFileIsNamed(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	for _, body := range []string{"{", `{"github":{"repos":{"cairo-vm-c":"not a repo"}}}`} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); err == nil {
			t.Errorf("%s was accepted", body)
		}
	}
}
