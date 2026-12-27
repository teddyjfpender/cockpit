#!/bin/sh
# Draws the pictures in docs/images. Signed out, so only sample data can appear in them.
set -e
cd "$(dirname "$0")/.."
bin=$(mktemp -d)/shot
go build -o "$bin" ./tools/shot
shot() { "$bin" -size 160x45 "$@" >/dev/null; }
out=docs/images
shot -do "1 wait:6" -o $out/bridge.png
shot -do "2 wait:6" -o $out/swarm.png
shot -do "2 tab wait:6" -o $out/roster.png
shot -do "3 wait:4" -o $out/schematic.png
shot -do "4 wait:2 enter wait:1 enter wait:2 d wait:2" -o $out/diff.png
shot -do "4 j j wait:1 enter enter wait:3" -o $out/pull.png
shot -do "4 j j j j j enter wait:1 enter wait:1 f wait:1" -o $out/ci-log.png
shot -do "5 wait:4" -o $out/bench.png
shot -do "5 tab wait:3" -o $out/ci-time.png
shot -size 170x48 -do "6 wait:2 c type:What_speaks_against_it? enter wait:4 type:Who_agrees? enter wait:4" -o $out/board.png
shot -do "6 tab wait:3" -o $out/work.png
shot -do "7 wait:8" -o $out/fleet.png
shot -do "8 wait:4" -o $out/crew.png
shot -do "8 tab wait:4" -o $out/runs.png
shot -do "8 tab wait:2 d wait:2" -o $out/run-diff.png
shot -do "8 tab tab wait:4" -o $out/tools.png
shot -theme timetable -do "3 wait:4" -o $out/timetable.png
"$bin" -size 120x36 -do "1 wait:2" -film 6 -o $out/cockpit.gif
