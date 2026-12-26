#!/bin/sh
# Adds the packages in dist to the release of a tag, for the release workflow: tools/publish.sh <tag>
# Each platform calls it by itself. The first one makes the release; a second try replaces its files.
set -e
tag=$1
version=${tag#v}
[ -n "$version" ] || { echo "a tag is needed" >&2; exit 2; }
set --
for file in dist/*.zip dist/*.tar.gz; do
	[ -s "$file" ] && set -- "$@" "$file"
done
[ $# -gt 0 ] || { echo "no packages in dist" >&2; exit 1; }

there() { gh release view "$tag" > /dev/null 2>&1; }
create() {
	before=
	case $version in *-*) before=--prerelease ;; esac
	gh release create "$tag" --verify-tag $before --title "Stars! $version" --notes "You need your own copy of \`stars26i.exe\` (Stars! 2.6i). Nothing of the original is in the packages.

| System | Package |
|--|--|
| Windows | \`stars-$version-windows-amd64.zip\` |
| macOS 12 or later, Apple processor | \`stars-$version-macos-arm64.zip\` |
| macOS 12 or later, Intel processor | \`stars-$version-macos-amd64.zip\` |
| Linux, Intel or AMD processor | \`stars-$version-linux-amd64.tar.gz\` |
| Linux, ARM processor (local network play only) | \`stars-$version-linux-arm64.tar.gz\` |
| \`starshost\` and \`starsmcp\` for the command line | \`starshost-$version-<system>-<processor>.zip\` |

Each system is built by itself: a package that is not below yet is still being built, or its build has failed.
The packages are not signed, so Windows and macOS warn at the first start.

[Release notes](https://github.com/$GITHUB_REPOSITORY/blob/$tag/docs/RELEASE_NOTES.md)"
}
# Another platform may make it at the same moment.
there || create || { sleep "${WAIT:-5}"; there; }
gh release upload "$tag" --clobber "$@"
