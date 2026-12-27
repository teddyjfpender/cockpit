# Contributing

```sh
make hooks    # once: use the git hooks in .githooks
make check    # lint, race detector, every test: what CI runs
```

golangci-lint v2 is needed for both.

- **pre-commit** looks for tokens, checks the format, vets, lints and checks the architecture.
- **commit-msg** wants a first line of at most 72 characters, without a full stop.
- **pre-push** runs `make check`.

## Rules the tests hold you to

- Imports follow the table in `test/arch/arch_test.go`. Changing the table is a design decision.
- Every package says in its comment what it is for. No file is longer than 650 lines.
- Every screen draws in every window size and every theme, and survives random input.
- One seed gives one picture. Take time from `f.Now`, and chance from the simulator's generator.

## Rules for the eye

- A state is always a word, never only a colour.
- If something is unknown, say why. Never show a zero that isn't one.
- Made-up data says that it is made up.
- Nothing moves unless something happened. No line or dot suggests traffic that wasn't measured.
- A schematic is there at once. A chart may draw itself from left to right, the first time only.
- The way into a map passes the same levels as the way out.
- A screen switches at once. Attention is asked for with a word and a count, not with an effect.
- A number or a word has one colour. Green and red mean better and worse; without a direction it
  is `Bright`, which is white on dark themes and black on light ones. No gradients.
- Icons are named in `ui/icon`. Every one that says something by itself has a plain counterpart
  there, and nothing else outside the usual fonts is drawn.
- Colours come from the theme and movement from the three springs in `engine/motion`.
- Anything other people can see, or that costs money, asks first, with the safe answer selected.

## Looking at a change

```sh
go run ./tools/shot -do "3 down enter wait:1" -size 180x52 -theme abyss -o map.png
go run ./tools/shot -do "2 wait:1" -film 4 -o swarm.gif
make shots    # draws docs/images again
```
