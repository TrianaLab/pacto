#!/usr/bin/env bash
# cover-exact.sh PROFILE: fail when any statement in a Go cover profile never ran.
#
# `go tool cover -func` prints a total rounded to one decimal, so 99.96% reads as
# "100.0%" and a gate on that string lets real uncovered statements through. This
# reads the profile itself: a block is covered when any entry for it (the same
# file:range can appear once per test binary) has a non-zero count; a block of
# zero statements (an empty function body) holds nothing to run. Every block
# that never ran is printed as file:startline.col,endline.col with its statements.
set -euo pipefail
profile=${1:?usage: cover-exact.sh PROFILE}
awk '
	NR == 1 && /^mode:/ { next }
	NF == 3 && $2 + 0 > 0 {
		stmts[$1] = $2
		if ($3 + 0 > 0) hit[$1] = 1
	}
	END {
		for (b in stmts) {
			total += stmts[b]
			if (!(b in hit)) { missed += stmts[b]; print "    uncovered: " b " (" stmts[b] " statements)" | "sort" }
		}
		close("sort")
		if (total == 0) { print "FAIL: the cover profile holds no statement"; exit 1 }
		if (missed > 0) { printf "FAIL: %d of %d statements never ran; the gate wants every one covered\n", missed, total; exit 1 }
		printf "    coverage: all %d statements covered\n", total
	}
' "$profile"
