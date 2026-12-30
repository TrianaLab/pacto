#!/bin/sh
# The organization the WebAssembly demo shows (examples/demo/orgfleet),
# published once the dashboard has looked at the fleet the seed published.
#
# The dashboard's feed records what changed between two snapshots it read and
# never invents what came before its first one. So this waits for the
# dashboard to answer with services (that read is its first look) and only
# then publishes, and every revision below is one the feed sees arrive.
#
# One document holds every file: a "=== <service>/<version> <path>" line names
# a file and the lines up to the next one are its content. Re-running it after
# a restart re-pushes what is already there, which is a no-op.
#
# POSIX sh: the image's shell is busybox ash.
set -eu

: "${PACTO_DEMO_ORG:?the organization archive}"
: "${PACTO_DEMO_PUBLISH_TO:?the OCI domain to publish to}"
: "${PACTO_DEMO_DASHBOARD_URL:?the dashboard whose first look comes first}"
: "${PACTO_DEMO_ORG_PUBLISHED:?the marker written once every revision is published}"

WORK=$(mktemp -d)
fail() { echo "organization: $*" >&2; exit 1; }

until wget -qO- "$PACTO_DEMO_DASHBOARD_URL/api/fleet/entities?kinds=service&limit=1" 2>/dev/null | grep -q '"total":[1-9]'; do
	sleep 2
done

echo "== publish the organization the browser demo shows =="
awk -v root="$WORK/org" '
	$1 == "===" {
		if (f != "") close(f)
		f = root "/" $2 "/" $3
		d = f
		sub(/\/[^\/]*$/, "", d)
		if (system("mkdir -p \"" d "\"") != 0) exit 1
		if (!seen[$2]++) print $2 >(root ".list")
		next
	}
	f == "" { exit 1 }
	{ print >f }
' "$PACTO_DEMO_ORG" || fail "$PACTO_DEMO_ORG is not a file archive"
n=0
while IFS= read -r rev; do
	out=$(pacto publish --ref "oci://$PACTO_DEMO_PUBLISH_TO/${rev%/*}" -p "$WORK/org/$rev" 2>&1) || {
		printf '%s\n' "$out" >&2
		fail "could not publish the organization's $rev"
	}
	n=$((n + 1))
done <"$WORK/org.list"
rm -rf "$WORK"
echo "  published or found the organization's $n revisions"
touch "$PACTO_DEMO_ORG_PUBLISHED"

# Stay up, so `docker compose up --wait` reads the marker as healthy.
trap 'exit 0' TERM
while :; do
	sleep 3600 &
	wait $!
done
