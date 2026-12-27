package overlay

import (
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/teddyjfpender/cockpit/internal/domain/crew"
	"github.com/teddyjfpender/cockpit/internal/domain/fleet"
	"github.com/teddyjfpender/cockpit/internal/domain/stack"
	"github.com/teddyjfpender/cockpit/internal/port"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// Launch is the form that puts new agents to work.
func Launch(w *port.World) tea.Msg {
	cmd := &port.Launch{Repo: stack.VM, Count: 1}
	count := "1"
	repos := make([]huh.Option[stack.RepoID], 0, len(stack.Repos))
	for _, r := range stack.Repos {
		repos = append(repos, huh.NewOption(fmt.Sprintf("%-15s %s", r.ID, r.Role), r.ID))
	}
	var tools []huh.Option[string]
	for _, t := range w.Tools {
		if t.Status == crew.Ready {
			tools = append(tools, huh.NewOption(t.Name, t.ID))
		}
	}
	var hosts []huh.Option[string]
	for _, h := range w.Hosts {
		if h.Status == fleet.Up {
			hosts = append(hosts, huh.NewOption(fmt.Sprintf("%-10s %d of %d slots in use", h.Name, h.Agents, h.Slots), h.Name))
		}
	}
	if len(tools) == 0 || len(hosts) == 0 {
		return frame.Toast{Text: "Launching needs a tool that is ready and a machine that is up", Bad: true}
	}
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Goal").Description("What should be true when they are done?").Placeholder("Ekubo swap under 300 µs, receipts unchanged").
				Value(&cmd.Goal).Validate(huh.ValidateNotEmpty()),
			huh.NewSelect[stack.RepoID]().Title("Repository").Options(repos...).Value(&cmd.Repo).Height(9),
		),
		huh.NewGroup(
			huh.NewSelect[string]().Title("Tool").Options(tools...).Value(&cmd.Tool),
			huh.NewSelect[string]().Title("Machine").Options(hosts...).Value(&cmd.Host),
			huh.NewSelect[string]().Title("How many").Options(huh.NewOptions("1", "2", "4", "8")...).Value(&count).Inline(true),
		),
	)
	return frame.Fill{Title: "LAUNCH AGENTS", Form: form, Then: func() tea.Cmd {
		cmd.Count, _ = strconv.Atoi(count)
		return frame.Send(frame.Do{Cmd: *cmd, Say: fmt.Sprintf("Launching %d on %s", cmd.Count, cmd.Repo)})
	}}
}
