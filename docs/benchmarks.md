# Benchmarks

The cockpit reads the numbers that your repositories already write. It looks in two places on
GitHub: files in a repository, whose history is the history of the numbers, and files in the
artifacts that CI stores. It never writes to either.

Without settings it knows where `cairo-vm-c` keeps its numbers. Settings under `bench` in the
cockpit's settings file replace that list:

```json
{
  "bench": [
    {
      "repo": "cairo-vm-c",
      "suite": "instructions",
      "name": "{1}",
      "unit": "instr.",
      "baseline": "Rust",
      "about": "Processor instructions for one call.",
      "from": [
        { "file": "bench/public/baseline.json", "pick": "instructions.tuned.*" },
        {
          "artifact": "bench-result",
          "file": "result.json",
          "pick": "builds.tuned.workloads.*.instructions.c",
          "against": "builds.tuned.workloads.*.instructions.rust"
        }
      ]
    }
  ]
}
```

## A source

| | |
|---|---|
| `repo` | which repository of the stack |
| `suite` | the group that the series belong to. Branches are ranked by one suite at a time |
| `name` | of each series; `{1}` is what the `*` matched |
| `unit` | written behind the numbers |
| `higher` | `true` if more is better |
| `baseline` | who set the target, such as `Rust` |
| `relative` | `true` turns a value into how many times better it is than `against`. Use it for times: two machines of CI differ, but two programs in one run don't |
| `about` | a sentence on how to read the numbers |

## Where the numbers are

| | |
|---|---|
| `file` | the file, in the repository or in the artifact |
| `artifact` | the name of a CI artifact. Without it, the file is in the repository |
| `branch` | where the file is; the default branch if empty |
| `pick` | the way to the numbers. `*` matches every key, `#` every element of a list, a number one of them. The median of a list counts |
| `against` | the way to the numbers to beat |
| `per` | the way to what both are divided by |
| `note` | what one must know to read these numbers right |

Without `pick`, the file holds JSON lines, one for each measurement:

```json
{"name": "compile ekubo", "value": 812, "spread": 9, "target": 700, "sha": "3f459aa", "branch": "main", "at": "2026-05-04T12:00:00Z"}
```

## What the cockpit makes of them

A branch is compared with the newest numbers of the default branch. A difference counts if it
is over 0.1% and larger than the spread of both. The list on the Bench screen ranks branches by
the mean change over a suite. The same comparison is in the decisions on the Board: a branch
that makes the suite over 1% slower is not recommended for a merge. `a` gives the branch at the
crosshair to an agent, together with the numbers.
