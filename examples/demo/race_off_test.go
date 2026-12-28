//go:build !race

package main

// raceEnabled is whether the race detector is on; a timed budget is skipped
// under it.
const raceEnabled = false
