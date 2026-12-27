package github

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teddyjfpender/cockpit/internal/domain/diff"
	"github.com/teddyjfpender/cockpit/internal/domain/forge"
	"github.com/teddyjfpender/cockpit/internal/port"
)

const filePage = 100

// Viewer is the signed-in user.
func (c *Client) Viewer(ctx context.Context) (forge.User, error) {
	var u struct{ Login, Name string }
	if err := c.rest(ctx, http.MethodGet, "/user", nil, &u); err != nil {
		return forge.User{}, err
	}
	return forge.User{Login: u.Login, Name: u.Name}, nil
}

// Repos lists what the viewer owns, works on or belongs to.
func (c *Client) Repos(ctx context.Context) ([]forge.Repo, error) {
	const q = `query($n:Int!){viewer{repositories(first:$n,orderBy:{field:PUSHED_AT,direction:DESC},
 affiliations:[OWNER,COLLABORATOR,ORGANIZATION_MEMBER],
 ownerAffiliations:[OWNER,COLLABORATOR,ORGANIZATION_MEMBER]){nodes{` + repoFields
	query := q + headFields(commitFields) + `}}}}`
	var res struct {
		Viewer struct {
			Repositories struct {
				Nodes []gRepo `json:"nodes"`
			} `json:"repositories"`
		} `json:"viewer"`
	}
	if err := c.graph(ctx, query, map[string]any{"n": forge.ReposMax}, &res); err != nil {
		return nil, err
	}
	out := make([]forge.Repo, 0, len(res.Viewer.Repositories.Nodes))
	for _, n := range nodes(res.Viewer.Repositories.Nodes, func(g *gRepo) bool { return g.Name != "" }) {
		r := n.repo()
		r.CI = forge.Unread
		out = append(out, r)
	}
	return out, nil
}

// Repo reads one repository.
func (c *Client) Repo(ctx context.Context, ref forge.Ref) (forge.Repo, error) {
	var res struct {
		Repository gRepo `json:"repository"`
	}
	err := c.inRepo(ctx, ref, "", repoFields+headFields(commitWithCI), nil, &res)
	return res.Repository.repo(), err
}

// inRepo runs a query on one repository. params declares further variables.
func (c *Client) inRepo(ctx context.Context, ref forge.Ref, params, body string, vars map[string]any, out any) error {
	all := map[string]any{"o": ref.Owner, "r": ref.Name}
	maps.Copy(all, vars)
	return c.graph(ctx, `query($o:String!,$r:String!`+params+`){repository(owner:$o,name:$r){`+body+`}}`, all, out)
}

// Pulls lists pull requests, most recently updated first.
func (c *Client) Pulls(ctx context.Context, ref forge.Ref, f port.PullFilter) ([]forge.Pull, error) {
	states := map[port.PullFilter][]string{
		port.OnlyOpen: {"OPEN"}, port.OnlyClosed: {"MERGED", "CLOSED"}, port.AnyState: {"OPEN", "MERGED", "CLOSED"},
	}[f]
	var res struct {
		Repository struct {
			PullRequests struct {
				Nodes []gPull `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	}
	const body = `pullRequests(first:$n,states:$s,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{` + pullFields +
		` commits(last:1){nodes{commit{` + commitWithCI + `}}}}}`
	if err := c.inRepo(ctx, ref, ",$n:Int!,$s:[PullRequestState!]", body, map[string]any{"n": forge.PullsMax, "s": states}, &res); err != nil {
		return nil, err
	}
	out := make([]forge.Pull, 0, len(res.Repository.PullRequests.Nodes))
	for _, n := range nodes(res.Repository.PullRequests.Nodes, func(g *gPull) bool { return g.Number > 0 }) {
		out = append(out, n.pull(ref))
	}
	return out, nil
}

type gContext struct {
	Kind        string     `json:"__typename"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	DetailsURL  string     `json:"detailsUrl"`
	StartedAt   *time.Time `json:"startedAt"`
	CompletedAt *time.Time `json:"completedAt"`
	Context     string     `json:"context"`
	State       string     `json:"state"`
	TargetURL   string     `json:"targetUrl"`
	CheckSuite  *struct {
		WorkflowRun *struct {
			Workflow struct{ Name string } `json:"workflow"`
		} `json:"workflowRun"`
	} `json:"checkSuite"`
}

func (g gContext) check() forge.Check {
	if g.Kind == "StatusContext" {
		return forge.Check{Name: g.Context, State: stateOf(g.State, ""), URL: g.TargetURL}
	}
	k := forge.Check{Name: g.Name, State: stateOf(g.Status, g.Conclusion), URL: g.DetailsURL}
	k.Run, k.Job = jobOf(g.DetailsURL)
	if g.CheckSuite != nil && g.CheckSuite.WorkflowRun != nil {
		k.Workflow = g.CheckSuite.WorkflowRun.Workflow.Name
	}
	if g.StartedAt != nil && g.CompletedAt != nil {
		k.Took = max(0, g.CompletedAt.Sub(*g.StartedAt))
	}
	return k
}

const pullDetail = pullFields + ` body
 talk:comments(last:50){totalCount nodes{author{login} body createdAt}}
 reviews(last:50){nodes{author{login} body state createdAt comments{totalCount}}}
 reviewThreads(last:60){totalCount nodes{path line diffSide subjectType isResolved comments(first:12){totalCount nodes{author{login} body createdAt}}}}
 commits(last:60){totalCount nodes{commit{` + commitWithCI + `}}}
 head:commits(last:1){nodes{commit{statusCheckRollup{contexts(first:100){totalCount nodes{__typename
  ... on CheckRun{name status conclusion detailsUrl startedAt completedAt checkSuite{workflowRun{workflow{name}}}}
  ... on StatusContext{context state targetUrl}}}}}}}`

// Pull reads one pull request with its checks, reviews, comments and commits.
func (c *Client) Pull(ctx context.Context, ref forge.Ref, number int) (forge.PullDetail, error) {
	var res struct {
		Repository struct {
			PullRequest struct {
				gPull
				Talk struct {
					Nodes []gComment `json:"nodes"`
				} `json:"talk"`
				Reviews struct {
					Nodes []gComment `json:"nodes"`
				} `json:"reviews"`
				Threads struct {
					TotalCount int       `json:"totalCount"`
					Nodes      []gThread `json:"nodes"`
				} `json:"reviewThreads"`
				Head struct {
					Nodes []struct {
						Commit struct {
							Rollup *struct {
								Contexts struct {
									TotalCount int        `json:"totalCount"`
									Nodes      []gContext `json:"nodes"`
								} `json:"contexts"`
							} `json:"statusCheckRollup"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"head"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	if err := c.inRepo(ctx, ref, ",$n:Int!", `pullRequest(number:$n){`+pullDetail+`}`, map[string]any{"n": number}, &res); err != nil {
		return forge.PullDetail{}, err
	}
	g := res.Repository.PullRequest
	d := forge.PullDetail{Pull: g.pull(ref), CommitCount: g.Commits.TotalCount}
	for _, n := range g.Talk.Nodes {
		d.Comments = append(d.Comments, n.comment())
	}
	for _, n := range g.Reviews.Nodes {
		d.Reviews = append(d.Reviews, forge.Review{Author: n.Author.name(), Body: n.Body, Verdict: verdictOf(n.State), At: n.CreatedAt, Inline: n.Comments.TotalCount})
	}
	d.ThreadCount = g.Threads.TotalCount
	for i := range g.Threads.Nodes {
		d.Threads = append(d.Threads, g.Threads.Nodes[i].thread())
	}
	for _, v := range slices.Backward(g.Commits.Nodes) {
		d.Commits = append(d.Commits, v.Commit.commit())
	}
	for _, h := range g.Head.Nodes {
		if h.Commit.Rollup == nil {
			continue
		}
		d.CheckCount = h.Commit.Rollup.Contexts.TotalCount
		for _, n := range nodes(h.Commit.Rollup.Contexts.Nodes, func(g *gContext) bool { return g.Kind != "" }) {
			d.Checks = append(d.Checks, n.check())
		}
	}
	return d, nil
}

type gThread struct {
	Path       string `json:"path"`
	Line       *int   `json:"line"` // null once the line has changed
	DiffSide   string `json:"diffSide"`
	Subject    string `json:"subjectType"` // LINE or FILE
	IsResolved bool   `json:"isResolved"`
	Comments   struct {
		TotalCount int        `json:"totalCount"`
		Nodes      []gComment `json:"nodes"`
	} `json:"comments"`
}

func (g *gThread) thread() diff.Thread {
	t := diff.Thread{Path: g.Path, Old: g.DiffSide == "LEFT", Resolved: g.IsResolved, File: g.Subject == "FILE", More: max(0, g.Comments.TotalCount-len(g.Comments.Nodes))}
	if g.Line != nil {
		t.Line = *g.Line
	}
	for _, n := range g.Comments.Nodes {
		c := n.comment()
		t.Remarks = append(t.Remarks, diff.Remark{Author: c.Author, Body: c.Body, At: c.At})
	}
	return t
}

func verdictOf(s string) forge.Verdict {
	switch s {
	case "APPROVED":
		return forge.Approved
	case "CHANGES_REQUESTED":
		return forge.ChangesRequested
	case "DISMISSED":
		return forge.Dismissed
	case "PENDING":
		return forge.ReviewNeeded
	}
	return forge.Commented
}

func repoPath(ref forge.Ref) string {
	return "/repos/" + url.PathEscape(ref.Owner) + "/" + url.PathEscape(ref.Name)
}

// Files reads one page of the files of a pull request, each with its patch. GitHub
// gives at most 3000 files, and leaves out the patch of very large or binary ones.
func (c *Client) Files(ctx context.Context, ref forge.Ref, number, page int) (port.FilePage, error) {
	var res []struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
		Status           string `json:"status"`
		Additions        int    `json:"additions"`
		Deletions        int    `json:"deletions"`
		Patch            string `json:"patch"`
		ContentsURL      string `json:"contents_url"`
	}
	page = max(page, 1)
	path := fmt.Sprintf("%s/pulls/%d/files?per_page=%d&page=%d", repoPath(ref), number, filePage, page)
	if err := c.rest(ctx, http.MethodGet, path, nil, &res); err != nil {
		return port.FilePage{}, err
	}
	var head string
	out := make([]diff.File, 0, len(res))
	for _, r := range res {
		f := diff.File{
			Path: r.Filename, OldPath: r.PreviousFilename, Additions: r.Additions, Deletions: r.Deletions,
			Hunks: diff.ParseHunks(r.Patch),
		}
		switch r.Status {
		case "added":
			f.Status = diff.Added
		case "removed":
			f.Status = diff.Removed
		case "renamed":
			f.Status = diff.Renamed
		}
		// The address of a file's content names the commit. For a removed file it is
		// the one before, where the file still was.
		if u, err := url.Parse(r.ContentsURL); err == nil && r.Status != "removed" && head == "" {
			head = u.Query().Get("ref")
		}
		if len(f.Hunks) == 0 {
			f.Note = "GitHub sends no patch for this file: it is binary, or its change is too large."
			if r.Additions+r.Deletions == 0 {
				f.Note = "No lines changed: the file was moved, is empty, or is binary."
			}
		}
		out = append(out, f)
	}
	p := port.FilePage{Files: out, Head: head}
	if len(res) == filePage && page*filePage < 3000 {
		p.Next = page + 1
	}
	return p, nil
}

// Issues lists issues, most recently updated first.
func (c *Client) Issues(ctx context.Context, ref forge.Ref, f port.PullFilter) ([]forge.Issue, error) {
	states := map[port.PullFilter][]string{
		port.OnlyOpen: {"OPEN"}, port.OnlyClosed: {"CLOSED"}, port.AnyState: {"OPEN", "CLOSED"},
	}[f]
	var res struct {
		Repository struct {
			Issues struct {
				Nodes []gIssue `json:"nodes"`
			} `json:"issues"`
		} `json:"repository"`
	}
	const body = `issues(first:$n,states:$s,orderBy:{field:UPDATED_AT,direction:DESC}){nodes{` + issueFields + ` comments{totalCount}}}`
	if err := c.inRepo(ctx, ref, ",$n:Int!,$s:[IssueState!]", body, map[string]any{"n": forge.IssuesMax, "s": states}, &res); err != nil {
		return nil, err
	}
	out := make([]forge.Issue, 0, len(res.Repository.Issues.Nodes))
	for _, n := range nodes(res.Repository.Issues.Nodes, func(g *gIssue) bool { return g.Number > 0 }) {
		out = append(out, n.issue(ref))
	}
	return out, nil
}

// Issue reads one issue with its latest comments.
func (c *Client) Issue(ctx context.Context, ref forge.Ref, number int) (forge.Issue, error) {
	var res struct {
		Repository struct {
			Issue gIssue `json:"issue"`
		} `json:"repository"`
	}
	const body = `issue(number:$n){` + issueFields + ` comments(last:50){totalCount nodes{author{login} body createdAt}}}`
	err := c.inRepo(ctx, ref, ",$n:Int!", body, map[string]any{"n": number}, &res)
	return res.Repository.Issue.issue(ref), err
}

// Runs lists the latest workflow runs.
func (c *Client) Runs(ctx context.Context, ref forge.Ref) ([]forge.Run, error) {
	var res struct {
		WorkflowRuns []struct {
			ID           int64     `json:"id"`
			Name         string    `json:"name"`
			DisplayTitle string    `json:"display_title"`
			HeadBranch   string    `json:"head_branch"`
			HeadSHA      string    `json:"head_sha"`
			Event        string    `json:"event"`
			Status       string    `json:"status"`
			Conclusion   string    `json:"conclusion"`
			RunNumber    int       `json:"run_number"`
			RunStartedAt time.Time `json:"run_started_at"`
			UpdatedAt    time.Time `json:"updated_at"`
			HTMLURL      string    `json:"html_url"`
			Actor        *actor    `json:"actor"`
		} `json:"workflow_runs"`
	}
	if err := c.rest(ctx, http.MethodGet, repoPath(ref)+"/actions/runs?per_page="+strconv.Itoa(forge.RunsMax), nil, &res); err != nil {
		return nil, err
	}
	out := make([]forge.Run, 0, len(res.WorkflowRuns))
	for _, r := range res.WorkflowRuns {
		out = append(out, forge.Run{
			Ref: ref, ID: r.ID, Number: r.RunNumber, Workflow: r.Name, Title: r.DisplayTitle, Branch: r.HeadBranch,
			SHA: r.HeadSHA, Event: r.Event, Actor: r.Actor.name(), State: stateOf(r.Status, r.Conclusion),
			StartedAt: r.RunStartedAt, UpdatedAt: r.UpdatedAt, URL: r.HTMLURL,
		})
	}
	return out, nil
}

// Jobs reads the jobs and steps of the latest attempt of a run.
func (c *Client) Jobs(ctx context.Context, ref forge.Ref, run int64) ([]forge.Job, error) {
	type timed struct {
		Name        string    `json:"name"`
		Status      string    `json:"status"`
		Conclusion  string    `json:"conclusion"`
		StartedAt   time.Time `json:"started_at"`
		CompletedAt time.Time `json:"completed_at"`
	}
	var res struct {
		Jobs []struct {
			timed
			ID    int64   `json:"id"`
			URL   string  `json:"html_url"`
			Steps []timed `json:"steps"`
		} `json:"jobs"`
	}
	path := fmt.Sprintf("%s/actions/runs/%d/jobs?per_page=100", repoPath(ref), run)
	if err := c.rest(ctx, http.MethodGet, path, nil, &res); err != nil {
		return nil, err
	}
	out := make([]forge.Job, 0, len(res.Jobs))
	for _, r := range res.Jobs {
		j := forge.Job{ID: r.ID, URL: r.URL, Name: r.Name, State: stateOf(r.Status, r.Conclusion), StartedAt: r.StartedAt, EndedAt: r.CompletedAt}
		for _, s := range r.Steps {
			j.Steps = append(j.Steps, forge.Step{
				Name: s.Name, State: stateOf(s.Status, s.Conclusion), StartedAt: s.StartedAt, EndedAt: s.CompletedAt,
			})
		}
		out = append(out, j)
	}
	return out, nil
}

// Merged counts merges by day. A search counts without reading them, so that no day is cut
// short in a busy repository.
func (c *Client) Merged(ctx context.Context, ref forge.Ref, now time.Time, n int) ([]int, error) {
	var params, body strings.Builder
	vars := map[string]any{}
	for i := range n {
		from := now.Add(-time.Duration(n-i) * 24 * time.Hour).UTC()
		vars[fmt.Sprintf("d%d", i)] = fmt.Sprintf("repo:%s is:pr is:merged merged:%s..%s", ref, from.Format(time.RFC3339), from.Add(24*time.Hour-time.Second).Format(time.RFC3339))
		if i > 0 {
			params.WriteByte(',')
		}
		fmt.Fprintf(&params, "$d%d:String!", i)
		fmt.Fprintf(&body, "d%d:search(query:$d%d,type:ISSUE){issueCount} ", i, i)
	}
	res := map[string]struct {
		Count *int `json:"issueCount"`
	}{}
	if err := c.graph(ctx, "query("+params.String()+"){"+body.String()+"}", vars, &res); err != nil {
		return nil, err
	}
	out := make([]int, n)
	for i := range out {
		x := res[fmt.Sprintf("d%d", i)].Count
		if x == nil {
			return nil, fmt.Errorf("the merges of %s: %w", ref, port.ErrNotFound)
		}
		out[i] = *x
	}
	return out, nil
}
