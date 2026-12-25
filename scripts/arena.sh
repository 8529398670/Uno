#!/usr/bin/env bash
# Play the computer players against each other, checking the rules after every
# move. How it counts is in server/engine/arena.go.
#
#   scripts/arena.sh                             hard, normal and easy, 2000 single rounds
#   scripts/arena.sh -levels hard,easy           any 2 to 10 levels
#   scripts/arena.sh -rules stacking,jump_in     house rules
#   scripts/arena.sh -target 500 -games 500      whole games
#   scripts/arena.sh -all -games 100             every mix of house rules at every table size
set -euo pipefail
cd "$( dirname "${BASH_SOURCE[0]}" )/.."
exec go run ./server/engine/arena "$@"
