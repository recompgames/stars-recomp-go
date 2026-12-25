#!/bin/sh
# Fails when a tracked file must not be in the repository: a path of somebody's computer, a file of the
# original game, or data of the original program. Run it anywhere in the repository.
cd "$(git rev-parse --show-toplevel)" || exit 2
bad=0
complain() {
	[ -z "$2" ] && return
	bad=1
	printf '%s\n' "$2" | sed "s|^|$1: |"
}

# Without -I, so that binary files are searched, too.
complain "path of a computer" "$(git ls-files -z | xargs -0 grep -lE '/(Volumes|Users)/[A-Za-z0-9._-]+' 2>/dev/null)"

complain "file of the original" "$(git ls-files | grep -iE '\.(exe|hst|xy|bmp|hlp|m[0-9][^/]*|x[0-9][^/]*|h[0-9][^/]*|r[0-9][^/]*)$')"

# The hash of the program may be named, but not in a big binary file.
complain "data of the original program" "$(git ls-files -z |
	xargs -0 grep -lF 5770dade2db0e11918631d5c128c0bf7ab48e371f7b2267a4ff02531bb8e198e 2>/dev/null |
	while IFS= read -r file; do
		[ "$(LC_ALL=C tr -d '\11\12\15\40-\176' <"$file" | wc -c)" -gt 1048576 ] && printf '%s\n' "$file"
	done)"
exit $bad
