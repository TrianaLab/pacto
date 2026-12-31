//go:build !race

package fleet_test

// raceEnabled is whether the race detector is on; a timed budget is skipped
// under it.
const raceEnabled = false
