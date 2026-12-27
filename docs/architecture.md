# Architecture

```
cmd/cockpit ── flags, log
     │
internal/app ── the only place that knows which adapter stands behind which port
     ├── internal/adapter   github  opencode  clis  machine  clouds
     │         │                sample  sim  vault  desktop
     │         │ implements
     │   internal/port ── Forge, Keyring, Runner, Here, Swarm: the border to everything outside
     │         │ speaks in
     │   internal/domain    forge  diff  model  stack  swarm  brief  bench  work  fleet  crew  board
     │         │ is shown by
     └── internal/ui        shell ─ screens ─ desk ─ live, hub, depot, ground ─ widget ─ kit ─ frame
                │ draws with
         internal/engine    canvas  light  motion  plot  fx      internal/theme
```

`test/arch` checks which package may import which.

## The contracts

**Domain** holds types and rules, and does no input or output. `stack` holds the map: stations,
handoffs, journeys and the source paths that place a changed file on it.

**Port** is the border. The UI calls only these interfaces. `Forge` may block, so it is called
from commands. `Swarm` never blocks: it is asked for a world after each step of time.

**Adapters** implement ports and never see the UI.

**Live** (`internal/ui/live`) is the `port.Swarm` of a signed-in user. Once a second it hands what
hub and depot know to `domain/work`, whose rules make agents, stages, news and decisions of it.
Those rules do no input or output and are tested alone. What can't be known, such as the
progress of a pull request, stays empty and is not drawn. Answers are carried out by `Live.Act`,
which asks first and merges only the commit that the question named. Without GitHub, Live passes
everything on to the simulator, and the world says `Simulated`.

**Screens** never import each other. They ask the shell for things with messages from
`ui/frame`: `Go` to another screen, `Ask` before something serious, `Fill` in a form, `Do`
something to the swarm.

**Hub** keeps what GitHub answered. A screen says what it wants while it is visible, and the hub
decides whether that is still fresh. Every answer carries the generation of the account that
asked, so nothing from one account can appear under another.

**Depot** does the same for models and runs. It holds one `port.Runner`: samples, or opencode
once connected. Events and answers from an earlier connection are dropped. Another program that
runs agents needs an adapter for `port.Runners`, and nothing else changes.

**Ground** keeps what this computer says about itself: tools, load, and the clouds that the user
asked for. **Desk** has no data of its own. It sorts what waits in hub and depot into groups.

**Briefs** are how decisions scale. Agents ask; the lead of a group bundles what belongs
together, settles what is easy to undo, and brings the rest up with a recommendation and the
cost of being wrong. In the simulation a lead does that. For real work the rules of
`domain/work` do, and each option says what the cockpit does (`brief.Act`). The other side of a discussion, a real agent, is a run in the depot; the two
are kept apart, so that nothing simulated can pass for an answer from your repository.

## A frame

1. The shell's tick moves the simulation and every spring by the time that has passed.
2. The current screen draws itself onto a canvas of cells: `Draw(f *frame.Frame)`. It keeps its
   own selection, and asks the frame for anything that eases: `f.Ease("name", target, feel)`.
3. Pictures are drawn as light: `light.Field` adds floating-point colour at two by four pixels a
   cell, blooms, and flushes to octants or braille.
4. While drawing, a screen marks what can be clicked with `f.Hit(rect, id, msg)`. There is no
   second description of the layout for the mouse.
5. Overlays are laid over the result. Where the terminal has no icons, plain marks replace them
   in one pass, so screens need not ask. Bubble Tea sends the terminal what changed.

A frame of 180 by 50 cells takes about half a millisecond (`make bench`). The frame rate falls
when nothing moves or the terminal is out of focus.

## Tests

| | |
|---|---|
| `internal/app` | the whole cockpit without a terminal: sizes, themes, random input, sign-in, merging |
| `test/e2e` | the built program in a pseudo-terminal, read back through a terminal emulator |
| `test/arch` | imports, package comments, file sizes |
| `internal/domain/diff`, `internal/engine/canvas` | fuzzing |

## Benchmark data

`bench.Source` says where a repository keeps its numbers, and `docs/benchmarks.md` how to write
one down. The hub reads the versions of those files through `Forge.History` and
`Forge.Artifacts`, and `Source.Read` makes series of them. A point knows its branch, so that
commits of different branches are never drawn as one line. How long CI takes needs no source:
`bench.FromCI` makes a series of each workflow from the runs that passed.
