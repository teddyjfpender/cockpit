package opencode

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
)

// The types here are the parts of opencode's answers that the cockpit reads. Fields that
// hold keys are left out on purpose.

type wireModel struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Released     string `json:"release_date"`
	Status       string `json:"status"`
	Capabilities struct {
		Reasoning bool `json:"reasoning"`
		Tools     bool `json:"toolcall"`
		Input     struct {
			Image bool `json:"image"`
		} `json:"input"`
	} `json:"capabilities"`
	Cost struct {
		In  float64 `json:"input"`
		Out float64 `json:"output"`
	} `json:"cost"`
	Limit struct {
		Context float64 `json:"context"`
		Output  float64 `json:"output"`
	} `json:"limit"`
}

type wireProvider struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Source  string   `json:"source"`
	Env     []string `json:"env"`
	Options struct {
		URL string `json:"baseURL"`
	} `json:"options"`
	Models map[string]wireModel `json:"models"`
}

type wireWay struct {
	Type    string `json:"type"`
	Label   string `json:"label"`
	Prompts []struct {
		Key         string `json:"key"`
		Message     string `json:"message"`
		Placeholder string `json:"placeholder"`
		Options     []struct {
			Label string `json:"label"`
			Value string `json:"value"`
			Hint  string `json:"hint"`
		} `json:"options"`
		When *struct {
			Key   string `json:"key"`
			Op    string `json:"op"`
			Value string `json:"value"`
		} `json:"when"`
	} `json:"prompts"`
}

func (w wireProvider) provider(ready bool, ways []wireWay) model.Provider {
	p := model.Provider{ID: w.ID, Name: w.Name, Ready: ready, Env: w.Env, URL: w.Options.URL}
	if ready {
		p.Source, p.Custom = w.Source, w.Source == "config"
	}
	for _, m := range w.Models {
		p.Models = append(p.Models, model.Model{
			ID: m.ID, Name: m.Name, Context: int(m.Limit.Context), Output: int(m.Limit.Output), In: m.Cost.In, Out: m.Cost.Out,
			Priced: !p.Custom || m.Cost.In > 0 || m.Cost.Out > 0, // 0 for one's own model only means that nobody said
			Thinks: m.Capabilities.Reasoning, Tools: m.Capabilities.Tools, Sees: m.Capabilities.Input.Image, Status: m.Status, Released: m.Released,
		})
	}
	model.Sort(p.Models)
	for i, x := range ways {
		way := model.Way{Index: i, Label: x.Label, Key: x.Type == "api"}
		for _, q := range x.Prompts {
			f := model.Field{Key: q.Key, Label: q.Message, Hint: q.Placeholder}
			for _, o := range q.Options {
				f.Options = append(f.Options, model.Choice{Value: o.Value, Label: o.Label, Hint: o.Hint})
			}
			if q.When != nil {
				f.WhenKey, f.WhenIs, f.WhenNot = q.When.Key, q.When.Value, q.When.Op == "neq"
			}
			way.Fields = append(way.Fields, f)
		}
		p.Ways = append(p.Ways, way)
	}
	return p
}

type wireRun struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Dir     string `json:"directory"`
	Parent  string `json:"parentID"`
	Agent   string `json:"agent"`
	Summary struct {
		Adds  float64 `json:"additions"`
		Dels  float64 `json:"deletions"`
		Files float64 `json:"files"`
	} `json:"summary"`
	Cost   float64 `json:"cost"`
	Tokens struct {
		In    float64 `json:"input"`
		Out   float64 `json:"output"`
		Think float64 `json:"reasoning"`
		Cache struct {
			Read  float64 `json:"read"`
			Write float64 `json:"write"`
		} `json:"cache"`
	} `json:"tokens"`
	Model struct {
		ID       string `json:"id"`
		Provider string `json:"providerID"`
	} `json:"model"`
	Time struct {
		Created  float64 `json:"created"`
		Updated  float64 `json:"updated"`
		Archived float64 `json:"archived"`
	} `json:"time"`
}

func (w wireRun) run() model.Run {
	if strings.HasPrefix(w.Title, "New session - ") { // opencode has not named it yet
		w.Title = "Untitled run"
	}
	return model.Run{
		ID: w.ID, Title: w.Title, Dir: w.Dir, Agent: w.Agent, Model: model.Ref{Provider: w.Model.Provider, Model: w.Model.ID}, Parent: w.Parent,
		Cost: w.Cost, In: int(w.Tokens.In + w.Tokens.Cache.Read + w.Tokens.Cache.Write), Out: int(w.Tokens.Out + w.Tokens.Think),
		Files: int(w.Summary.Files), Adds: int(w.Summary.Adds), Dels: int(w.Summary.Dels),
		Started: fromMillis(w.Time.Created), Changed: fromMillis(w.Time.Updated), Archived: w.Time.Archived > 0,
	}
}

type wireStatus struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

func (w wireStatus) state() port.StateEvent {
	switch w.Type {
	case "busy":
		return port.StateEvent{To: model.Working}
	case "retry":
		return port.StateEvent{To: model.Retrying, Why: w.Message}
	}
	return port.StateEvent{To: model.Idle}
}

type wireError struct {
	Name string `json:"name"`
	Data struct {
		Message string `json:"message"`
	} `json:"data"`
}

// words says what went wrong. A run that the person stopped did not fail.
func (w *wireError) words() string {
	switch {
	case w == nil || w.Name == "MessageAbortedError":
		return ""
	case w.Data.Message != "":
		return w.Data.Message
	}
	return strings.TrimSuffix(w.Name, "Error")
}

type wireMessage struct {
	ID    string     `json:"id"`
	Role  string     `json:"role"`
	Error *wireError `json:"error"`
	Time  struct {
		Created float64 `json:"created"`
	} `json:"time"`
	Summary wireSummary `json:"summary"`
}

// wireSummary is what the reply to a message has changed. In an answer, the same field is
// a flag.
type wireSummary struct{ Diffs []wireDiff }

func (w *wireSummary) UnmarshalJSON(b []byte) error {
	var s struct {
		Diffs []wireDiff `json:"diffs"`
	}
	if json.Unmarshal(b, &s) == nil {
		w.Diffs = s.Diffs
	}
	return nil
}

type wirePart struct {
	ID        string `json:"id"`
	Message   string `json:"messageID"`
	Type      string `json:"type"`
	Text      string `json:"text"`
	Synthetic bool   `json:"synthetic"`
	Tool      string `json:"tool"`
	Time      struct {
		Start float64 `json:"start"`
	} `json:"time"`
	State struct {
		Status string         `json:"status"`
		Title  string         `json:"title"`
		Error  string         `json:"error"`
		Input  map[string]any `json:"input"`
	} `json:"state"`
}

// telling are the inputs that say best what a tool is used for.
var telling = []string{"command", "filePath", "pattern", "url", "query", "description", "path"}

func (w wirePart) step(role string) (model.Step, bool) {
	s := model.Step{ID: w.ID, Reply: w.Message, Text: w.Text, At: fromMillis(w.Time.Start)}
	switch w.Type {
	case "text":
		s.Kind = model.Spoke
		if role == "user" {
			s.Kind = model.Said
		}
		return s, !w.Synthetic
	case "reasoning":
		s.Kind = model.Thought
		return s, true
	case "tool":
		s.Kind, s.Tool, s.State, s.Text = model.Used, w.Tool, w.State.Status, w.State.Title
		for _, k := range telling {
			if v, ok := w.State.Input[k].(string); ok && s.Text == "" {
				s.Text = v
			}
		}
		if w.State.Error != "" {
			s.Text = strings.TrimPrefix(s.Text+": "+w.State.Error, ": ")
		}
		return s, true
	}
	return s, false
}

type wireAsk struct {
	ID         string         `json:"id"`
	Run        string         `json:"sessionID"`
	Permission string         `json:"permission"`
	Patterns   []string       `json:"patterns"`
	Always     []string       `json:"always"`
	Metadata   map[string]any `json:"metadata"`
	Questions  []struct {
		Question string `json:"question"`
		Multiple bool   `json:"multiple"`
		Custom   *bool  `json:"custom"`
		Options  []struct {
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"options"`
	} `json:"questions"`
}

// leaves says in words what an agent wants to be allowed.
var leaves = map[string]string{
	"bash": "May I run a command?", "edit": "May I change a file?", "read": "May I read a file?", "webfetch": "May I open a web page?",
	"websearch": "May I search the web?", "external_directory": "May I work outside the project?", "task": "May I start another agent?",
	"doom_loop": "I am repeating myself. May I go on?", "skill": "May I use a skill?",
}

func (w wireAsk) ask(dir string) *model.Ask {
	a := &model.Ask{ID: w.ID, Run: w.Run, Dir: dir}
	if len(w.Questions) == 0 {
		a.Leave = true
		q := model.Question{Text: leaves[w.Permission]}
		if q.Text == "" {
			q.Text = "May I use " + w.Permission + "?"
		}
		for _, k := range []string{"command", "filepath", "filePath", "url"} {
			if v, ok := w.Metadata[k].(string); ok && v != "" {
				q.Detail = append(q.Detail, v)
				break
			}
		}
		if len(q.Detail) == 0 || w.Permission == "external_directory" {
			q.Detail = append(q.Detail, w.Patterns...)
		}
		q.Options = []model.Choice{{Value: model.Once, Label: "Yes, this once"}}
		if len(w.Always) > 0 {
			q.Options = append(q.Options, model.Choice{Value: model.Always, Label: "Yes, until opencode ends", Hint: strings.Join(w.Always, ", ")})
		}
		q.Options = append(q.Options, model.Choice{Value: model.Reject, Label: "No"})
		a.Questions = []model.Question{q}
		return a
	}
	for _, x := range w.Questions {
		q := model.Question{Text: x.Question, Several: x.Multiple, Free: x.Custom == nil || *x.Custom}
		for _, o := range x.Options {
			q.Options = append(q.Options, model.Choice{Value: o.Label, Label: o.Label, Hint: o.Description})
		}
		a.Questions = append(a.Questions, q)
	}
	return a
}

// event reads one event. It reports false for what the cockpit has no use for.
func (c *Client) event(data []byte) (port.RunEvent, bool) {
	var e struct {
		Dir     string `json:"directory"`
		Payload struct {
			Type       string          `json:"type"`
			Properties json.RawMessage `json:"properties"`
		} `json:"payload"`
	}
	var p struct {
		Run     string          `json:"sessionID"`
		Request string          `json:"requestID"`
		Part    json.RawMessage `json:"part"`
		PartID  string          `json:"partID"`
		Field   string          `json:"field"`
		Delta   string          `json:"delta"`
		Info    json.RawMessage `json:"info"`
		Status  wireStatus      `json:"status"`
		Error   *wireError      `json:"error"`
	}
	if json.Unmarshal(data, &e) != nil || json.Unmarshal(e.Payload.Properties, &p) != nil {
		return port.RunEvent{}, false
	}
	switch e.Payload.Type {
	case "session.created", "session.updated":
		var w wireRun
		if json.Unmarshal(p.Info, &w) != nil || w.ID == "" {
			break
		}
		r := w.run()
		return port.RunEvent{Run: &r, ID: r.ID}, true
	case "session.deleted":
		return port.RunEvent{Gone: p.Run}, p.Run != ""
	case "session.status":
		s := p.Status.state()
		return port.RunEvent{ID: p.Run, State: &s}, true
	case "session.error":
		why := p.Error.words()
		return port.RunEvent{ID: p.Run, State: &port.StateEvent{To: model.Failed, Why: why}}, why != "" && p.Run != ""
	case "message.updated":
		var m wireMessage
		if json.Unmarshal(p.Info, &m) == nil {
			c.note(m)
			return port.RunEvent{ID: p.Run, Changed: true}, p.Run != "" && len(m.Summary.Diffs) > 0
		}
	case "message.part.updated":
		var w wirePart
		if json.Unmarshal(p.Part, &w) != nil {
			break
		}
		if s, ok := w.step(c.role(w.Message)); ok {
			return port.RunEvent{ID: p.Run, Step: &s}, true
		}
	case "message.part.delta":
		return port.RunEvent{ID: p.Run, Delta: &port.Delta{Step: p.PartID, Text: p.Delta}}, p.Field == "text"
	case "permission.asked", "question.asked":
		var w wireAsk
		if json.Unmarshal(e.Payload.Properties, &w) == nil {
			return port.RunEvent{ID: w.Run, Ask: w.ask(e.Dir)}, true
		}
	case "permission.replied", "question.replied", "question.rejected":
		return port.RunEvent{ID: p.Run, Told: p.Request}, true
	case "global.disposed":
		return port.RunEvent{Models: true}, true
	}
	return port.RunEvent{}, false
}

func (c *Client) note(m wireMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.roles) > 20000 { // only the latest messages still change
		clear(c.roles)
	}
	c.roles[m.ID] = m.Role
}

func (c *Client) role(message string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.roles[message]
}

// packages are the libraries that opencode speaks to a server with.
var packages = map[model.Dialect]string{
	model.Chat: "@ai-sdk/openai-compatible", model.Responses: "@ai-sdk/openai", model.Messages: "@ai-sdk/anthropic",
}

// settings writes a custom provider the way opencode's settings file has it. The key is
// not part of it.
func settings(c model.Custom) (map[string]any, error) {
	pkg, ok := packages[c.Dialect]
	if !ok {
		return nil, fmt.Errorf("no way to speak %q", c.Dialect)
	}
	options := map[string]any{"baseURL": c.URL}
	if len(c.Headers) > 0 {
		options["headers"] = c.Headers
	}
	models := map[string]any{}
	for _, m := range c.Models {
		name := m.Name
		if name == "" {
			name = m.ID // opencode drops a model without any setting
		}
		x := map[string]any{"name": name}
		if m.Context > 0 && m.Output > 0 {
			x["limit"] = map[string]int{"context": m.Context, "output": m.Output}
		}
		models[m.ID] = x
	}
	p := map[string]any{"name": c.Name, "npm": pkg, "options": options, "models": models}
	if c.Env != "" {
		p["env"] = []string{c.Env}
	}
	return p, nil
}

type wireDiff struct {
	File      string  `json:"file"`
	Patch     string  `json:"patch"`
	Additions float64 `json:"additions"`
	Deletions float64 `json:"deletions"`
	Status    string  `json:"status"`
}

func (w wireDiff) file() diff.File {
	f := diff.File{Path: w.File, Additions: int(w.Additions), Deletions: int(w.Deletions), Status: map[string]diff.Status{"added": diff.Added, "deleted": diff.Removed}[w.Status]}
	if f.Hunks = diff.ParseHunks(w.Patch); len(f.Hunks) == 0 {
		f.Note = "opencode shows no lines of it: it may be empty, binary or very large"
	}
	return f
}
