#!/bin/sh
# Prints the licences of Go, the font and the modules that programs are built from, for the system of GOOS and
# GOARCH: tools/notices.sh <package>...
set -e
show() {
	printf '\n==== %s ====\n\n' "$1"
	cat "$2"
}
show "Go" "$(go env GOROOT)/LICENSE"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' "$@" | sort -u |
	while read -r module version folder; do
		found=
		for file in "$folder"/LICEN[CS]E* "$folder"/COPYING* "$folder"/NOTICE*; do
			[ -f "$file" ] || continue
			found=1
			show "$module $version" "$file"
		done
		[ -n "$found" ] || { echo "no licence in $module" >&2; exit 1; }
	done
if go list -deps "$@" | grep -q '/ui/font$'; then
	show "font of the user interface" ui/font/LICENSE.txt
fi
