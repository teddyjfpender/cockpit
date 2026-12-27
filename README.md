# Cockpit

A terminal cockpit for a swarm of agents that builds the Starknet stack: seven
repositories, one map, and a loop that makes each generation faster than the last.

![The bridge](docs/images/cockpit.gif)

```sh
make run                          # or: go run ./cmd/cockpit
cockpit github                    # start on a screen
cockpit --theme blueprint         # dusk, interchange, blueprint, phosphor, abyss, cobra, charm, timetable
cockpit serve                     # the same cockpit over SSH, on 127.0.0.1:2222
cockpit doctor                    # what it finds on this computer: sign-ins, tools, clouds
```

It needs Go 1.26, a terminal with true colour, and at least 64 by 20 cells.

- **Icons** come from [Nerd Fonts](https://www.nerdfonts.com), mostly GitHub's Octicons. Kitty,
  Ghostty and WezTerm bring them along. Elsewhere plain marks take their place; `--icons on`
  changes that if your font has them. With a font whose name ends in "Nerd Font Mono" they are
  one cell wide, with one that ends in "Nerd Font" they are larger.
- **Pictures** are solid pixels in Kitty and Ghostty, and braille dots elsewhere; `--pixels solid`
  changes that if your font has Unicode 16 octants.

## What is real

| | |
|---|---|
| **GitHub** | Real once you sign in: repositories, pull requests, diffs, issues, CI runs and their logs. Until then, samples. |
| **Models and runs** (Crew) | Real once you connect [opencode](https://opencode.ai): its providers and your own, agents at work, their questions, what they changed. Until then, samples. |
| **The loop, Swarm, decisions and news** (Bridge, Swarm, Board) | Real with GitHub: open pull requests by what has to happen next, merges by day, and what waits for you, grouped by repository. A recommendation comes from fixed rules, not from a model, and says which facts it rests on. Until then, a simulated swarm. |
| **Benchmarks** (Bench) | Real with GitHub, for repositories that [say where their numbers are](docs/benchmarks.md); `cairo-vm-c` works as it is. Branches are ranked against the default branch. Until then, simulated. |
| **CI time** (Bench) | Real with GitHub: how long each workflow of the stack takes, run by run, and whether it got slower. |
| **Your work** (Bridge, Board) | Real with either of those: reviews, failing checks, conflicts, issues, and what your agents ask. |
| **Tools** (Crew) | Real: which AI programs are installed here, their versions, and whether they are signed in. |
| **Yours** (Fleet) | Real: the load of this computer, and your machines at Hetzner, AWS and GCP if you ask for them. Read only. |
| **A real agent in a discussion** (Board) | Real with opencode: it reads your repository and answers. It asks before it starts, because it costs money. |
| **Teams of agents with leads, and rented machines** | Simulated, and only shown until you sign in. Nothing is started, rented or billed. |

Real panels say `LIVE`. The rest say `SAMPLE` or `SIMULATED`. Nothing on a map moves to
suggest traffic that nobody measured.

## Screens

| Key | Screen | |
|---|---|---|
| `1` | Bridge | Everything at a glance: the loop, the swarm, the stack, speed and cost |
| `2` | Swarm | Work under way by stage, or as a list. `m` shows where it belongs in the schematic. `enter` opens a piece of work, `a` gives it to an agent |
| `3` | Schematic | Perseverance's schematic, extended to the full stack. `enter` opens a repository, then its parts, and `esc` goes back up; `[` and `]` step through the maps. Follow a journey, see what a change would affect |
| `4` | GitHub | Repositories, pull requests from summary to single words of a diff, issues, and CI down to the line of the log that failed. `,` and `.` step through review comments in the diff. `/` finds yours, or opens any `owner/name` |
| `5` | Bench | Which branch makes the stack faster, every series commit by commit, and how long CI takes. `a` gives a branch to an agent with its numbers |
| `6` | Board | Decisions, one for each group of pull requests, with a recommendation and its reasons. An answer merges, opens, or starts an agent, after a last question. `c` discusses one. Your own work, what waits, and what has happened |
| `7` | Fleet | This computer and your cloud machines, then the simulated fleet: cores, services and bills |
| `8` | Crew | Model providers, runs of real agents, and the AI tools on this computer: open them, sign in, compare |

`ctrl+k` finds anything, `?` lists the keys of a screen, `t` changes the look, `L` launches
agents. `space`, `<` and `>` stop and pace the simulated swarm. The mouse works everywhere.

![The schematic](docs/images/schematic.png)
![A diff](docs/images/diff.png)
![The swarm](docs/images/swarm.png)
![A decision, and its discussion](docs/images/board.png)
![Why CI failed](docs/images/ci-log.png)
![Model providers](docs/images/crew.png)

## Signing in to GitHub

Press `4`, then `i`, and choose:

- **GitHub CLI**: uses the login `gh` already has. Nothing new is stored.
- **Code in the browser**: needs the client ID of an OAuth app with device flow, in
  `COCKPIT_GITHUB_CLIENT_ID` or as `github.client_id` in the settings.
- **Access token**: goes into the system keychain.
- **Environment**: `GH_TOKEN` or `GITHUB_TOKEN`. Nothing is stored.

Tokens are never written to the settings, the log or the screen. Commenting, reviewing, merging
and running CI again always ask first, and a merge names the commit you were shown.

A repository of the stack that has no address in the settings counts as planned. It appears by
itself once you can reach a repository of that name.

## Models, and providers of your own

Press `8`, then `c` to connect opencode. The cockpit starts a private server of it, which ends
with the cockpit; `opencode.server` in the settings names a running one instead. Then:

- **Sign in** to any provider that opencode knows, with a key or in the browser. opencode keeps
  the credentials, not the cockpit.
- **Add your own**: anything that speaks the OpenAI protocol, such as vLLM, Ollama, LM Studio or
  a gateway. Give it an address and it can list the models itself.
- **Start a run**: a task, a folder and a model. Answer what the agent asks, and read its changes
  in the same viewer as a pull request.
- **Hand work over**: `w` on an issue, a pull request or a failed CI run makes it a task. You see
  everything that will be sent before it starts.

Changing providers makes opencode load again, which stops the runs of this cockpit, so it asks.

## Clouds

`Yours` on the Fleet screen reads machines through `hcloud`, `aws` and `gcloud`, with the logins
these already have. It reads a cloud only after you choose it, and never changes anything there.
The choice is kept as `clouds` in the settings; `x` takes it back.

## Working on it

[docs/architecture.md](docs/architecture.md) says how the parts fit, and
[CONTRIBUTING.md](CONTRIBUTING.md) how to change them. `make` lists the commands.
