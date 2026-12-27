// Package icon names the icons of the cockpit.
//
// Contract: they come from Nerd Fonts, and nearly all from one family, GitHub's Octicons,
// so that they look alike. A brand mark stands only for the thing itself. Screens draw an
// icon by its name and need not know what the terminal can show: where the icons are
// missing, the shell writes the counterparts from [Plain] in their place.
package icon

// States of anything that runs or waits.
const (
	Passed    = '\uf4a4' // oct-check_circle_fill
	Failed    = '\uf530' // oct-x_circle_fill
	Queued    = '\uf43a' // oct-clock
	Cancelled = '\uf468' // oct-circle_slash
	Skipped   = '\uf517' // oct-skip
	Unknown   = '\uf4c3' // oct-dot
	Healthy   = '\uf444' // oct-dot_fill
	Off       = '\uf4aa' // oct-circle
	Stopped   = '\uf46e' // oct-stop
	Warning   = '\uf421' // oct-alert
	Info      = '\uf449' // oct-info
	Bell      = '\uf49a' // oct-bell
	Blocked   = '\uf479' // oct-blocked
)

// Things on GitHub.
const (
	GitHub      = '\uf408' // oct-mark_github
	Repo        = '\uf401' // oct-repo
	Lock        = '\uf456' // oct-lock
	Star        = '\uf41e' // oct-star
	Branch      = '\uf418' // oct-git_branch
	Commit      = '\uf417' // oct-git_commit
	PullOpen    = '\uf407' // oct-git_pull_request
	PullDraft   = '\uf4dd' // oct-git_pull_request_draft
	PullMerged  = '\uf419' // oct-git_merge
	PullClosed  = '\uf4dc' // oct-git_pull_request_closed
	IssueOpen   = '\uf41b' // oct-issue_opened
	IssueClosed = '\uf41d' // oct-issue_closed
	Workflow    = '\uf52e' // oct-workflow
	Review      = '\uf441' // oct-eye
	Files       = '\uf4d2' // oct-file_diff
	Added       = '\uf457' // oct-diff_added
	Removed     = '\uf458' // oct-diff_removed
	Modified    = '\uf459' // oct-diff_modified
	Renamed     = '\uf45a' // oct-diff_renamed
	Log         = '\uf4ed' // oct-log
	Book        = '\uf405' // oct-book
	Checks      = '\uf45e' // oct-checklist
)

// Parts of the cockpit, and what people and agents do.
const (
	Home     = '\uf46d'     // oct-home
	Map      = '\U000f0d3d' // md-transit_connection_variant
	Graph    = '\uf437'     // oct-graph
	Meter    = '\uf463'     // oct-meter
	Inbox    = '\uf48d'     // oct-inbox
	Server   = '\uf473'     // oct-server
	Desktop  = '\uf4a9'     // oct-device_desktop
	Cloud    = '\uf4ac'     // oct-cloud
	Card     = '\uf439'     // oct-credit_card
	Calendar = '\uf455'     // oct-calendar
	Agent    = '\uf477'     // oct-hubot
	Crew     = '\uf4b8'     // oct-copilot
	Person   = '\uf415'     // oct-person
	People   = '\uf4fd'     // oct-people
	Discuss  = '\uf442'     // oct-comment_discussion
	Comment  = '\uf41f'     // oct-comment
	Send     = '\uf4fa'     // oct-paper_airplane
	Channel  = '\uf4df'     // oct-hash
	Tools    = '\uf425'     // oct-tools
	Terminal = '\uf489'     // oct-terminal
	Model    = '\uf4bc'     // oct-cpu
	Key      = '\uf43d'     // oct-key
	Play     = '\uf500'     // oct-play
	Flame    = '\uf490'     // oct-flame
	Loop     = '\uf4ea'     // oct-iterations
	Stack    = '\uf51e'     // oct-stack
	Idea     = '\uf400'     // oct-light_bulb
	Pencil   = '\uf448'     // oct-pencil
	Beaker   = '\uf499'     // oct-beaker
	Proof    = '\uf4a1'     // oct-verified
	Watch    = '\uf520'     // oct-stopwatch
	Shield   = '\uf49c'     // oct-shield
	Law      = '\uf495'     // oct-law
	Place    = '\uf450'     // oct-location
	Back     = '\uf4a8'     // oct-reply
	Search   = '\uf422'     // oct-search
	Rocket   = '\uf427'     // oct-rocket
	Brush    = '\uf48f'     // oct-paintbrush
	Tasks    = '\uf4a0'     // oct-tasklist
)

// Brands. They stand for the company or the language, and for nothing else.
const (
	AWS   = '\U000f0e0f' // md-aws
	GCP   = '\U000f11f6' // md-google_cloud
	Apple = '\uf302'     // linux-apple
	Linux = '\uf31a'     // linux-tux
)

// plain has the counterpart of every icon that is a mark of its own. The others only stand
// beside a word that says the same, and can be left out.
var plain = map[rune]rune{
	Passed: '✓', Failed: '✗', Queued: '◌', Cancelled: '⊘', Skipped: '»', Unknown: '·',
	Healthy: '●', Off: '○', Stopped: '○', Warning: '▲', Info: '●', Bell: '●', Blocked: '✗',
	PullOpen: '●', PullDraft: '○', PullMerged: '●', PullClosed: '✗', IssueOpen: '●', IssueClosed: '✓',
	Added: 'A', Removed: 'D', Modified: 'M', Renamed: 'R',
	Agent: '●', Person: '›', Idea: '·', Tools: '✓', Back: '○', Send: '›',
}

// Plain is what to write where a terminal has no icons: the counterpart, or a blank.
// ok is false if r is not an icon.
func Plain(r rune) (p rune, ok bool) {
	if !Is(r) {
		return r, false
	}
	if p, ok = plain[r]; ok {
		return p, true
	}
	return ' ', true
}

// Alone reports whether an icon says something that no word beside it says.
func Alone(r rune) bool { return plain[r] != 0 }

// Is reports whether r lies where Nerd Fonts keeps its icons.
func Is(r rune) bool { return r >= 0xe000 && r <= 0xf8ff || r >= 0xf0000 && r <= 0xf1fff }
