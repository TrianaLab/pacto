#!/usr/bin/env bash
# go-test-parts.sh PKG PARTS TIMEOUT [go test flags...]
#
# Runs one package's tests as PARTS processes at once: the test binary is built once, its top-level tests are dealt
# round-robin (in name order) to the parts, and each part runs its share with -test.run '^(A|B|...)$'. A package whose
# tests share process globals (examples/demo: orgNow, scale) cannot use t.Parallel; separate processes share nothing.
# examples/demo ran its 465 tests serially under -race past go test's 40-minute timeout on every CI run (one core of a
# four-core runner busy). Fails when any part fails, after every part has finished, and prints each part's output whole.
set -euo pipefail
pkg=$1 parts=$2 timeout=$3
shift 3
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
go test -c -o "$dir/pkg.test" "$@" "$pkg"
pkgdir=$(go list -f '{{.Dir}}' "$pkg")
names=$(cd "$pkgdir" && "$dir/pkg.test" -test.list '.*' | grep -E '^(Test|Example|Fuzz)' | sort)
if [ -z "$names" ]; then
	echo "$pkg: no tests"
	exit 0
fi
for ((i = 0; i < parts; i++)); do
	run=$(echo "$names" | awk -v n="$parts" -v i="$i" 'NR % n == i' | paste -sd'|' -)
	[ -n "$run" ] || continue
	(
		cd "$pkgdir"
		if "$dir/pkg.test" -test.timeout "$timeout" -test.run "^($run)\$" >"$dir/part$i.log" 2>&1; then echo 0; else echo $?; fi >"$dir/part$i.rc"
	) &
done
wait
rc=0
for ((i = 0; i < parts; i++)); do
	[ -f "$dir/part$i.rc" ] || continue
	echo "==> $pkg part $((i + 1))/$parts: exit $(cat "$dir/part$i.rc")"
	cat "$dir/part$i.log"
	[ "$(cat "$dir/part$i.rc")" = 0 ] || rc=1
done
exit $rc
