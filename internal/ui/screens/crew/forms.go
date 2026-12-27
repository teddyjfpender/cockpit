package crew

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/model"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// changing does something that makes opencode start afresh. If that would stop runs, it
// asks first.
func (s *Screen) changing(what string, then tea.Cmd) tea.Cmd {
	n := s.depot.Working()
	if n == 0 {
		return then
	}
	return frame.Send(frame.Ask{
		Title: what, Yes: "Go on", Danger: true, Then: then,
		Body: "opencode has to load its settings again. " + stops(n),
	})
}

func (s *Screen) sampled() bool { return !s.depot.Live() }

// signIn asks how, and for what that way needs.
func (s *Screen) signIn(p model.Provider) tea.Cmd {
	if s.sampled() {
		return frame.Complain(port.ErrSample)
	}
	ways := p.Ways
	if len(ways) == 0 {
		ways = []model.Way{{Label: "API key", Key: true}}
	}
	way, key := new(int), new(string)
	fields := map[string]*string{} // by way and key
	var groups []*huh.Group
	if len(ways) > 1 {
		opts := make([]huh.Option[int], len(ways))
		for i, w := range ways {
			opts[i] = huh.NewOption(w.Label, i)
		}
		groups = append(groups, huh.NewGroup(huh.NewSelect[int]().Title("How").Options(opts...).Value(way)))
	}
	for i, w := range ways {
		for _, q := range w.Fields {
			v := new(string)
			fields[strconv.Itoa(i)+q.Key] = v
			var field huh.Field
			if len(q.Options) > 0 {
				opts := make([]huh.Option[string], len(q.Options))
				for k, o := range q.Options {
					opts[k] = huh.NewOption(strings.TrimSuffix(o.Label+": "+o.Hint, ": "), o.Value)
				}
				field = huh.NewSelect[string]().Title(q.Label).Options(opts...).Value(v)
			} else {
				field = huh.NewInput().Title(q.Label).Placeholder(q.Hint).Value(v)
			}
			groups = append(groups, huh.NewGroup(field).WithHideFunc(func() bool {
				if *way != i {
					return true
				}
				other := fields[strconv.Itoa(i)+q.WhenKey]
				return q.WhenKey != "" && other != nil && (*other == q.WhenIs) == q.WhenNot
			}))
		}
	}
	hint := "opencode keeps it in a file that only you can read. The cockpit doesn't keep it."
	if len(p.Env) > 0 {
		hint = "Or leave this, and set " + strings.Join(p.Env, " or ") + " before you start. " + hint
	}
	groups = append(groups, huh.NewGroup(huh.NewInput().Title("API key").EchoMode(huh.EchoModePassword).Description(hint).Validate(huh.ValidateNotEmpty()).Value(key)).
		WithHideFunc(func() bool { return !ways[*way].Key }))
	return frame.Send(frame.Fill{Title: "SIGN IN TO " + strings.ToUpper(p.Name), Form: huh.NewForm(groups...), Then: func() tea.Cmd {
		w := ways[*way]
		if w.Key {
			k := strings.TrimSpace(*key)
			*key = ""
			return s.changing("Sign in to "+p.Name+"?", s.depot.SetKey(p, k))
		}
		in := map[string]string{}
		for _, q := range w.Fields {
			if v := *fields[strconv.Itoa(*way)+q.Key]; v != "" {
				in[q.Key] = v
			}
		}
		return s.changing("Sign in to "+p.Name+"?", s.depot.Consent(p, w.Index, in, func(c model.Consent) tea.Cmd { return s.consent(p, w, c) }))
	}})
}

// consent sends the user to the provider's page, and waits until they are done.
func (s *Screen) consent(p model.Provider, w model.Way, c model.Consent) tea.Cmd {
	open := frame.Send(frame.OpenURL{URL: c.URL})
	last := func(cmd tea.Cmd) tea.Cmd { return s.changing("Use "+p.Name+" now?", cmd) }
	if !c.Code {
		return tea.Batch(open, s.depot.Finish(p, w.Index, "", last))
	}
	code := new(string)
	form := huh.NewForm(huh.NewGroup(huh.NewInput().Title("The code from the page").Description(c.Text).Validate(huh.ValidateNotEmpty()).Value(code)))
	return tea.Batch(open, frame.Send(frame.Fill{Title: "SIGN IN TO " + strings.ToUpper(p.Name), Form: form, Then: func() tea.Cmd {
		return s.depot.Finish(p, w.Index, strings.TrimSpace(*code), last)
	}}))
}

func (s *Screen) signOut(p model.Provider) tea.Cmd {
	switch {
	case s.sampled():
		return frame.Complain(port.ErrSample)
	case !p.Ready:
		return frame.Say(p.Name + " is not signed in")
	case p.Source == "env":
		return frame.Say("The key comes from the environment: take " + strings.Join(p.Env, " or ") + " out of it")
	case p.Source == "custom":
		return frame.Say(p.Name + " is part of opencode")
	}
	body := "opencode forgets the key. Agents can't use its models until you sign in again."
	if p.Custom {
		body = "opencode forgets its key and turns it off in your settings. Its address and models stay there. Add it again to turn it back on."
	}
	if n := s.depot.Working(); n > 0 {
		body += "\n\n" + stops(n)
	}
	return frame.Send(frame.Ask{Title: "Sign out of " + p.Name + "?", Body: body, Yes: "Sign out", Danger: true, Then: s.depot.Remove(p)})
}

// addOwn adds a provider in steps: what kind, where it is, and which of its models.
func (s *Screen) addOwn() tea.Cmd {
	if s.sampled() {
		return frame.Complain(port.ErrSample)
	}
	return s.depot.Nearby(func(up map[string][]model.Model) tea.Cmd {
		at := new(int)
		opts := make([]huh.Option[int], len(model.Presets))
		for i, p := range model.Presets {
			word := p.Name + ": " + p.What
			if ms, ok := up[p.ID]; ok && p.Local {
				word = p.Name + ": RUNNING, " + count(len(ms), "model")
			}
			opts[i] = huh.NewOption(word, i)
		}
		slices.SortStableFunc(opts, func(a, b huh.Option[int]) int { // what runs already comes first
			_, x := up[model.Presets[a.Value].ID]
			_, y := up[model.Presets[b.Value].ID]
			switch {
			case x == y:
				return 0
			case x:
				return -1
			}
			return 1
		})
		form := huh.NewForm(huh.NewGroup(huh.NewSelect[int]().Title("What do you want to add?").Description("The big providers are in the list already: they only need a key.").Options(opts...).Value(at)))
		return frame.Send(frame.Fill{Title: "YOUR OWN PROVIDER", Form: form, Then: func() tea.Cmd { return s.ownPlace(model.Presets[*at]) }})
	})
}

// Ways to give a key.
const (
	noKey   = "none"
	typeKey = "type"
	envKey  = "env"
)

func (s *Screen) ownPlace(p model.Preset) tea.Cmd {
	c := &model.Custom{Name: p.Name, URL: p.URL, Dialect: p.Dialect}
	how, headers := new(string), new(string)
	*how = noKey
	if !p.Local {
		c.Name, *how = "", typeKey
	}
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Name").Placeholder("My GPU server").Value(&c.Name).Validate(huh.ValidateNotEmpty()),
			huh.NewInput().Title("Address").Placeholder("https://models.example.com/v1").Description("As far as /v1. What comes after is added.").Value(&c.URL).Validate(model.CheckURL),
			huh.NewSelect[string]().Title("Key").Options(huh.NewOption("It needs none", noKey), huh.NewOption("Type or paste it", typeKey), huh.NewOption("Take it from an environment variable", envKey)).Value(how),
		),
		huh.NewGroup(huh.NewInput().Title("API key").EchoMode(huh.EchoModePassword).Description("opencode keeps it in a file that only you can read. The cockpit doesn't keep it.").Value(&c.Key).Validate(huh.ValidateNotEmpty())).
			WithHideFunc(func() bool { return *how != typeKey }),
		huh.NewGroup(huh.NewInput().Title("Environment variable").Placeholder("MY_SERVER_KEY").Description("It has to be set before the cockpit starts.").Value(&c.Env).Validate(model.CheckEnv)).
			WithHideFunc(func() bool { return *how != envKey }),
		huh.NewGroup(huh.NewText().ExternalEditor(false).Title("Extra headers, if it needs any").Placeholder("X-Team: compiler").Lines(3).Value(headers).Validate(func(v string) error {
			_, err := model.ParseHeaders(v)
			return err
		})).WithHideFunc(func() bool { return p.Local }),
	)
	return frame.Send(frame.Fill{Title: "YOUR OWN PROVIDER", Form: form, Then: func() tea.Cmd {
		c.Name, c.URL = strings.TrimSpace(c.Name), strings.TrimSuffix(strings.TrimSpace(c.URL), "/")
		c.Headers, _ = model.ParseHeaders(*headers) // the form has checked it
		if *how != typeKey {
			c.Key = ""
		}
		if *how != envKey {
			c.Env = ""
		}
		c.Key = strings.TrimSpace(c.Key)
		c.ID = s.freeID(c.Name)
		return tea.Batch(frame.Say("Asking "+c.Name+" for its models"), s.depot.Probe(*c, func(ms []model.Model, err error) tea.Cmd { return s.ownModels(c, ms, err) }))
	}})
}

// freeID makes an ID that is not taken by one of opencode's own providers.
func (s *Screen) freeID(name string) string {
	id := model.MakeID(name)
	if id == "" {
		id = "own"
	}
	for _, p := range s.depot.Providers().Val {
		if p.ID == id && !p.Custom {
			return model.MakeID("own-" + id)
		}
	}
	return id
}

func (s *Screen) ownModels(c *model.Custom, found []model.Model, err error) tea.Cmd {
	var ids []string
	typed, reads, writes := new(string), new(string), new(string)
	var pick huh.Field
	if len(found) > 0 {
		opts := make([]huh.Option[string], len(found))
		for i, m := range found {
			opts[i] = huh.NewOption(m.ID, m.ID).Selected(len(found) <= 5)
		}
		pick = huh.NewMultiSelect[string]().Title("It answers, and has " + count(len(found), "model")).Description("space chooses, / finds").Options(opts...).Height(min(len(found), 9) + 3).Filterable(true).Value(&ids).
			Validate(func(v []string) error {
				if len(v) == 0 {
					return errors.New("choose at least one")
				}
				return nil
			})
	} else {
		why := "It has no models yet."
		if err != nil {
			why = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		}
		pick = huh.NewInput().Title("Which models?").Description(why + "\nYou can go on, and name them yourself.").Placeholder("qwen3.8-27b, gpt-oss-120b").Value(typed).Validate(huh.ValidateNotEmpty())
	}
	number := func(v string) error {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); v != "" && (err != nil || n <= 0) {
			return errors.New("write a number, or nothing")
		}
		return nil
	}
	form := huh.NewForm(huh.NewGroup(pick), huh.NewGroup(
		huh.NewInput().Title("Tokens it can read at once").Description("With both limits, opencode shortens a long talk in time. Leave them empty if you don't know.").Placeholder("131072").Value(reads).Validate(number),
		huh.NewInput().Title("Tokens it can write at once").Placeholder("8192").Value(writes).Validate(func(v string) error {
			if (strings.TrimSpace(v) == "") != (strings.TrimSpace(*reads) == "") {
				return errors.New("give both limits, or neither")
			}
			return number(v)
		}),
	))
	return frame.Send(frame.Fill{Title: strings.ToUpper(c.Name), Form: form, Then: func() tea.Cmd {
		if len(found) == 0 {
			ids = strings.FieldsFunc(*typed, func(r rune) bool { return r == ',' || r == ' ' })
		}
		in, _ := strconv.Atoi(strings.TrimSpace(*reads)) // the form has checked them
		out, _ := strconv.Atoi(strings.TrimSpace(*writes))
		c.Models = nil
		for _, id := range ids {
			c.Models = append(c.Models, model.Model{ID: id, Context: in, Output: out})
		}
		return s.ownConfirm(*c)
	}})
}

func (s *Screen) ownConfirm(c model.Custom) tea.Cmd {
	if err := c.Check(); err != nil {
		return frame.Complain(err)
	}
	ids := make([]string, len(c.Models))
	for i, m := range c.Models {
		ids[i] = m.ID
	}
	key := "It needs no key."
	switch {
	case c.Key != "":
		key = "opencode keeps the key in its own file."
	case c.Env != "":
		key = "The key comes from " + c.Env + "."
	}
	body := fmt.Sprintf("%s\n%s\n\nThis goes into opencode's settings for all your projects, as %q. %s", c.URL, strings.Join(ids, ", "), c.ID, key)
	title := "Add " + c.Name + "?"
	for _, p := range s.depot.Providers().Val {
		if p.ID == c.ID {
			title = "Change " + c.Name + "?"
		}
	}
	n := s.depot.Working()
	if n > 0 {
		body += "\n\n" + stops(n)
	}
	s.added = c.ID
	return frame.Send(frame.Ask{Title: title, Body: body, Yes: "Add it", Danger: n > 0, Then: s.depot.Add(c)})
}

// Agents that opencode comes with.
var agents = []huh.Option[string]{
	huh.NewOption("Build: may change files, and asks where it must", "build"),
	huh.NewOption("Plan: reads and thinks, and changes nothing", "plan"),
}

// hand takes a task from another screen. It may have to wait for opencode.
func (s *Screen) hand(t frame.OnTask) tea.Cmd {
	s.task, s.view, s.diff = t, runs, nil
	if s.depot.Live() {
		return s.want()
	}
	return tea.Batch(s.want(), frame.Say("Connect opencode with c, and an agent can do it"))
}

// waiting is the task that another screen has brought, once it can be started.
func (s *Screen) waiting() tea.Cmd {
	if s.task.Text == "" || !s.depot.Live() || !s.depot.Providers().Known || !s.depot.Runs().Known {
		return nil
	}
	t := s.task
	s.task = frame.OnTask{}
	return s.launch(t)
}

// launch starts a real run, after the user has filled in and confirmed what it does.
func (s *Screen) launch(from frame.OnTask) tea.Cmd {
	if s.sampled() {
		return frame.Complain(port.ErrSample)
	}
	can := s.depot.Models()
	if len(can) == 0 {
		return frame.Complain(errors.New("no model is ready: sign in to a provider first"))
	}
	t := &model.Task{Agent: "build", Model: s.depot.Last(), Text: from.Text}
	if p := s.current(); s.view == models && p != nil && p.Ready && len(p.Models) > 0 {
		t.Model = model.Ref{Provider: p.ID, Model: p.Models[min(s.models.Cursor, len(p.Models)-1)].ID}
	}
	if t.Model.IsZero() {
		t.Model = can[0]
	}
	opts := make([]huh.Option[model.Ref], len(can))
	for i, r := range can {
		opts[i] = huh.NewOption(r.String(), r)
	}
	dirs := s.depot.Dirs()
	if r := s.depot.Run(s.run); s.view == runs && r != nil {
		t.Dir = r.Dir
	} else if len(dirs) > 0 {
		t.Dir = dirs[0]
	}
	if from.Repo != "" {
		t.Dir = "" // the wrong project would be worse than none
		for _, d := range dirs {
			if base(d) == from.Repo {
				t.Dir = d
				break
			}
		}
	}
	about := ""
	if from.More != "" {
		about = "What you came from goes along with it. You see all of it before it starts."
	}
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewText().ExternalEditor(false).Title("What should it do?").Description(about).Lines(6).Value(&t.Text).Validate(huh.ValidateNotEmpty()),
			huh.NewInput().Title("In which directory?").Placeholder("~/code/project").Suggestions(dirs).Value(&t.Dir).Validate(huh.ValidateNotEmpty()),
		),
		huh.NewGroup(
			huh.NewSelect[model.Ref]().Title("On which model?").Description("/ finds").Options(opts...).Height(9).Filtering(false).Value(&t.Model),
			huh.NewSelect[string]().Title("As which agent?").Options(agents...).Value(&t.Agent),
		),
	)
	return frame.Send(frame.Fill{Title: "NEW RUN", Form: form, Then: func() tea.Cmd {
		t.Dir = strings.TrimSpace(t.Dir)
		if from.More != "" {
			t.Text = strings.TrimSpace(t.Text) + "\n\n" + from.More
		}
		return frame.Send(frame.Ask{
			Title: "Start this run?", Yes: "Start", Body: fmt.Sprintf("In %s\non %s. %s\n\n%s", t.Dir, t.Model, s.price(t.Model), seen(t.Text)),
			Then: s.depot.Launch(*t, func(id string) tea.Cmd {
				s.view = runs
				s.openRun(id)
				return s.want()
			}),
		})
	}})
}

// price says in words what a model costs.
func (s *Screen) price(r model.Ref) string {
	for _, p := range s.depot.Providers().Val {
		for _, m := range p.Models {
			if p.ID != r.Provider || m.ID != r.Model {
				continue
			}
			switch {
			case !m.Priced:
				return "Its price is not known."
			case m.In == 0 && m.Out == 0:
				return "It costs nothing."
			}
			return fmt.Sprintf("It costs $%g to read and $%g to write a million tokens, unless your plan covers it.", m.In, m.Out)
		}
	}
	return "Its price is not known."
}
