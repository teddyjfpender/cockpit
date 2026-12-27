package model

import (
	"strings"
	"testing"
)

func TestAKeyNeverGoesOverAnOpenNetwork(t *testing.T) {
	for _, ok := range []string{"https://api.example.com/v1", "http://127.0.0.1:11434/v1", "http://localhost:1234/v1", "http://192.168.1.20:8000/v1", "http://gpu.local/v1", "http://[::1]:8080/v1"} {
		if err := CheckURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "models", "http://api.example.com/v1", "http://8.8.8.8/v1", "ftp://127.0.0.1", "https://me:secret@example.com", "https://example.com/v1?key=1", "http://127.0.0.1.example.com/v1"} {
		if CheckURL(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestHeadersCantHoldTheKey(t *testing.T) {
	h, err := ParseHeaders("X-Team: core\n\n X-Trace :on:1 ")
	if err != nil || h["X-Team"] != "core" || h["X-Trace"] != "on:1" {
		t.Errorf("got %v, %v", h, err)
	}
	for _, bad := range []string{"Authorization: Bearer x", "x-API-key: x", "no colon", "bad name: x", "X-Empty:"} {
		if _, err := ParseHeaders(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestMakeID(t *testing.T) {
	for name, want := range map[string]string{"My Lab (EU)": "my-lab-eu", "  vLLM ": "vllm", "日本": "", strings.Repeat("ab ", 30): "ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-a"} {
		if got := MakeID(name); got != want {
			t.Errorf("%q became %q, not %q", name, got, want)
		}
	}
}

func TestCustomNeedsWhatItNeeds(t *testing.T) {
	good := func() Custom {
		return Custom{ID: "lab", Name: "Lab", URL: "https://lab.example.com/v1", Dialect: Chat, Models: []Model{{ID: "tiny"}}}
	}
	c := good()
	if err := c.Check(); err != nil {
		t.Error(err)
	}
	for name, spoil := range map[string]func(*Custom){
		"id": func(c *Custom) { c.ID = "Lab!" }, "name": func(c *Custom) { c.Name = " " }, "url": func(c *Custom) { c.URL = "x" },
		"two keys": func(c *Custom) { c.Key, c.Env = "a", "B" }, "env": func(c *Custom) { c.Env = "a b" }, "models": func(c *Custom) { c.Models = nil },
		"limit": func(c *Custom) { c.Models[0].Context = 5 },
	} {
		c := good()
		spoil(&c)
		if c.Check() == nil {
			t.Errorf("a bad %s was accepted", name)
		}
	}
}

func TestSortPutsTheNewestFirst(t *testing.T) {
	ms := []Model{{ID: "old", Released: "2024-01"}, {ID: "gone", Released: "2027-01", Status: "deprecated"}, {ID: "new", Released: "2026-01"}}
	Sort(ms)
	if ms[0].ID != "new" || ms[2].ID != "gone" {
		t.Errorf("got %v", ms)
	}
}
