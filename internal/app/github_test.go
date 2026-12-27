package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/teddyjfpender/cockpit/internal/adapter/sample"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/driver"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

const secret = "github_pat_never_show_this"

// account is a keyring with one account, whose repositories are the samples. It keeps a
// list of everything that would have changed something on GitHub.
type account struct {
	guest
	*sample.Forge
	mu    sync.Mutex
	wrote []string
}

func (a *account) Live() bool { return true }

func (a *account) Viewer(context.Context) (forge.User, error) {
	return forge.User{Login: "octocat"}, nil
}

func (a *account) SignInToken(_ context.Context, token string) (port.Forge, error) {
	if token != secret {
		return nil, port.ErrSignedOut
	}
	return a, nil
}

func (a *account) Available(context.Context) map[port.SignInMethod]error {
	return map[port.SignInMethod]error{port.ViaToken: nil, port.ViaCLI: errGuest, port.ViaDevice: errGuest, port.ViaEnv: errGuest}
}

func (a *account) add(format string, args ...any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wrote = append(a.wrote, fmt.Sprintf(format, args...))
	return nil
}

func (a *account) Merge(_ context.Context, r forge.Ref, n int, sha string) error {
	return a.add("merge %s #%d at %s", r.Name, n, sha)
}

func (a *account) Review(_ context.Context, r forge.Ref, n int, v forge.Verdict, sha, body string) error {
	return a.add("review %s #%d %v at %.7s %s", r.Name, n, v, sha, body)
}

func (a *account) Comment(_ context.Context, r forge.Ref, n int, body string) error {
	return a.add("comment %s #%d %s", r.Name, n, body)
}

func newAccount(t *testing.T) *account {
	t.Helper()
	f, err := sample.New()
	if err != nil {
		t.Fatal(err)
	}
	return &account{Forge: f}
}

func TestSignInWithATokenNeverShowsIt(t *testing.T) {
	a := newAccount(t)
	d := cockpit(t, 150, 44, func(o *Options) { o.Start, o.Keys = frame.GitHub, a })
	d.Run(0.3)
	d.Key("i")
	d.Run(0.5)
	at := -1
	lines := strings.Split(d.Text(), "\n")
	for y, l := range lines {
		if strings.Contains(l, "Access token") {
			at = y
		}
	}
	if at < 0 {
		t.Fatalf("no way to paste a token:\n%s", d.Text())
	}
	d.Click(strings.Index(lines[at], "Access token"), at)
	d.Run(0.3)
	for _, r := range secret {
		d.Key(string(r))
		if strings.Contains(d.Text(), secret[:6]) {
			t.Fatalf("the token is on the screen:\n%s", d.Text())
		}
	}
	d.Key("enter")
	d.Run(1)
	if !strings.Contains(d.Text(), "GITHUB LIVE") {
		t.Fatalf("not signed in:\n%s", d.Text())
	}
}

// Nothing other people can see may happen before a clear yes.
func TestAMergeNeedsAYes(t *testing.T) {
	a := newAccount(t)
	d := cockpit(t, 150, 44, func(o *Options) {
		o.Start, o.Keys = frame.GitHub, resumed{a}
		for _, r := range stack.Repos {
			o.Config.GitHub.Repos[r.ID] = "sample/" + string(r.ID)
		}
	})
	d.Run(0.5)
	d.Key("j", "j", "enter", "enter")
	d.Run(0.5)
	d.Key("M")
	d.Run(0.3)
	if !strings.Contains(d.Text(), "Merge sample/cairo-vm-c #41?") {
		t.Fatalf("no question:\n%s", d.Text())
	}
	d.Key("enter") // the safe answer is the one selected
	d.Run(0.3)
	if len(a.wrote) != 0 {
		t.Fatalf("enter alone did %v", a.wrote)
	}
	d.Key("M", "y")
	d.Run(0.5)
	if len(a.wrote) != 1 || !strings.HasPrefix(a.wrote[0], "merge cairo-vm-c #41 at ") {
		t.Fatalf("wrote %v", a.wrote)
	}
}

// resumed is an account that was signed in before.
type resumed struct{ *account }

func (r resumed) Resume(context.Context) (port.Forge, error) { return r.account, nil }

func TestAPlannedRepositoryAppearsWhenItIsMade(t *testing.T) {
	d := cockpit(t, 150, 44, func(o *Options) {
		o.Start, o.Keys = frame.GitHub, resumed{newAccount(t)}
		clear(o.Config.GitHub.Repos)
	})
	d.Run(1)
	if text := d.Text(); !strings.Contains(text, "GITHUB LIVE") || strings.Contains(text, "PLANNED") {
		t.Errorf("the samples have every repository, but:\n%s", text)
	}
}

// moving is an account whose list of repositories changes its order, and which can be told
// to fail.
type moving struct {
	*account
	mu    sync.Mutex
	repos []forge.Repo
	files int
	bad   error
	held  chan struct{} // Pull waits for it, if there is one
}

func (m *moving) SignInToken(context.Context, string) (port.Forge, error) { return m, nil }
func (m *moving) Resume(context.Context) (port.Forge, error)              { return m, nil }

func (m *moving) Repos(context.Context) ([]forge.Repo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.repos, nil
}

func (m *moving) Repo(_ context.Context, r forge.Ref) (forge.Repo, error) {
	return forge.Repo{Ref: r}, nil
}

func (m *moving) Issue(_ context.Context, r forge.Ref, n int) (forge.Issue, error) {
	return forge.Issue{Ref: r, Number: n, Title: "In " + r.Name, Open: true}, nil
}

func (m *moving) Pull(ctx context.Context, r forge.Ref, n int) (forge.PullDetail, error) {
	if m.held != nil {
		<-m.held
	}
	return m.account.Pull(ctx, r, n)
}

func (m *moving) Files(ctx context.Context, r forge.Ref, n, page int) (port.FilePage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n == 41 {
		m.files++
	}
	if m.bad != nil {
		return port.FilePage{}, m.bad
	}
	return m.account.Files(ctx, r, n, page)
}

func movingOn(t *testing.T, m *moving) *driver.Driver {
	t.Helper()
	d := cockpit(t, 160, 44, func(o *Options) {
		o.Start, o.Keys = frame.GitHub, m
		for _, r := range stack.Repos {
			o.Config.GitHub.Repos[r.ID] = "sample/" + string(r.ID)
		}
	})
	d.Run(0.3)
	return d
}

func TestACommentGoesWhereTheIssueIs(t *testing.T) {
	target, other := forge.Ref{Owner: "acme", Name: "target"}, forge.Ref{Owner: "zeta", Name: "other"}
	m := &moving{account: newAccount(t)}
	d := movingOn(t, m)
	d.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: target, Issue: 12}})
	see(t, d, "In target")
	m.mu.Lock()
	m.repos = []forge.Repo{{Ref: other}, {Ref: target}} // somebody has pushed to the other one
	m.mu.Unlock()
	d.Shell.Hub.Repos().At = time.Time{}
	d.Run(1.5)
	see(t, d, "In target", "other")
	d.Key("c")
	d.Type("hello")
	d.Key("enter")
	see(t, d, "Comment on acme/target #12?")
	d.Key("y")
	d.Run(0.3)
	if len(m.wrote) != 1 || m.wrote[0] != "comment target #12 hello" {
		t.Errorf("wrote %v", m.wrote)
	}
}

func TestNoVerdictBeforeThePullRequestIsRead(t *testing.T) {
	m := &moving{account: newAccount(t), held: make(chan struct{})}
	d := movingOn(t, m)
	d.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: sample.Ref(stack.VM), Pull: 41}})
	d.Run(0.3)
	for _, k := range []string{"M", "a"} {
		d.Key(k)
		see(t, d, "still being read")
		d.Key("y")
		d.Run(0.2)
	}
	close(m.held)
	d.Run(0.5)
	d.Key("M")
	see(t, d, "Merge sample/cairo-vm-c #41?")
	if len(m.wrote) != 0 {
		t.Errorf("wrote %v", m.wrote)
	}
}

func TestAFailedDiffIsNotAskedForAllTheTime(t *testing.T) {
	m := &moving{account: newAccount(t), bad: port.ErrRateLimited}
	d := movingOn(t, m)
	d.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: sample.Ref(stack.VM), Pull: 41}})
	d.Run(3)
	if m.files > 1 {
		t.Errorf("asked %d times in three seconds", m.files)
	}
}

func TestStayingSignedInAfterAll(t *testing.T) {
	d := movingOn(t, &moving{account: newAccount(t)})
	d.Key("i", "x")
	see(t, d, "Sign out of GitHub?")
	d.Key("n")
	see(t, d, "GITHUB LIVE")
	d.Key("i", "x", "y")
	see(t, d, "GITHUB SAMPLE")
}

// The scroll position of one question must not reach into the next, shorter one.
func TestAShortQuestionAfterALongOne(t *testing.T) {
	d := movingOn(t, &moving{account: newAccount(t)})
	d.Send(frame.Ask{Title: "Long?", Yes: "Yes", Body: strings.Repeat("line\n", 90)})
	d.Run(0.1)
	d.Key("end")
	d.Run(0.6)
	d.Key("n")
	d.Send(frame.Ask{Title: "Short?", Yes: "Yes", Body: "one line"})
	see(t, d, "Short?", "one line")
}

type keys struct{ got []string }

func (k *keys) Init() tea.Cmd  { return nil }
func (k *keys) View() tea.View { return tea.View{} }
func (k *keys) Update(m tea.Msg) (tea.Model, tea.Cmd) {
	if p, ok := m.(tea.KeyPressMsg); ok {
		k.got = append(k.got, p.String())
	}
	return k, nil
}

func TestVisitorsCantReadTheHostsClipboard(t *testing.T) {
	in := &keys{}
	var m tea.Model = visitor{in}
	for _, c := range []rune{'a', 'v', 'b'} {
		p := tea.KeyPressMsg{Code: c, Text: string(c)}
		if c == 'v' {
			p = tea.KeyPressMsg{Code: c, Mod: tea.ModCtrl}
		}
		m, _ = m.Update(p)
	}
	if strings.Join(in.got, " ") != "a b" {
		t.Errorf("got %v", in.got)
	}
}

func TestAFailedRunOpensAtItsError(t *testing.T) {
	d := cockpit(t, 160, 50, func(o *Options) { o.Start, o.Runners = frame.Crew, newYard() })
	d.Key("c")
	see(t, d, "OPENCODE LIVE")
	d.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: forge.Ref{Owner: "sample", Name: "perseverance"}}})
	d.Run(0.5)
	d.Key("tab", "tab", "tab")
	see(t, d, "RUNS")
	for range 12 {
		if strings.Contains(d.Text(), "run 897") {
			break
		}
		d.Key("down")
		d.Run(0.3)
	}
	d.Key("enter")
	d.Run(0.5)
	see(t, d, "JOBS", "1 error", "Process completed with exit code 2.", "receipts differ at field 7 of 31")
	d.Key("w")
	see(t, d, "Don't push")
	d.Key("enter")
	d.Type("/w")
	d.Key("enter", "enter", "enter")
	d.Run(0.3)
	see(t, d, "The log of its job") // all that is sent is shown first
	d.Key("pgdown", "pgdown", "pgdown")
	d.Run(0.5)
	see(t, d, "receipts differ at field 7 of 31")
	d.Key("esc", "4", "esc")
	d.Run(0.3)
	see(t, d, "RUNS")
}

// Opening something from elsewhere closes what is open: the keys act on what one sees.
func TestWhatIsOpenedIsWhatIsShown(t *testing.T) {
	d := cockpit(t, 170, 50, start(frame.GitHub))
	d.Run(0.5)
	ref := forge.Ref{Owner: "sample", Name: "cairo-vm-c"}
	d.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: ref, Pull: 41}})
	d.Run(0.5)
	see(t, d, "#41")
	d.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: ref}})
	d.Key("tab", "tab")
	d.Run(0.3)
	d.Key("enter")
	d.Run(0.5)
	see(t, d, "JOBS")
	d.Send(frame.Go{To: frame.GitHub, Arg: frame.OnGitHub{Ref: ref, Pull: 41}})
	d.Run(0.5)
	see(t, d, "#41")
	if strings.Contains(d.Text(), "JOBS") {
		t.Errorf("the run hides the pull request:\n%s", d.Text())
	}
}
