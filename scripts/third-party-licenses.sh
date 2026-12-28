#!/bin/sh
# Writes the license texts of everything linked into sweet.
# Usage: third-party-licenses.sh OUTPUT
set -eu
out=$1
cd "$(dirname "$0")/.."
list=$(mktemp)
trap 'rm -f "$list"' EXIT

for os in linux darwin; do
	GOOS=$os CGO_ENABLED=1 go list -deps \
		-f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' \
		./cmd/sweet
done | sort -u >"$list"

section() {
	printf '\n================================================================================\n%s\n================================================================================\n\n' "$1"
}

{
	echo "SweetEngine includes the following software."
	section "Go standard library and runtime"
	cat "$(go env GOROOT)/LICENSE"
	section "libpcap"
	cat licenses/libpcap.txt
	section "musl (statically linked Linux builds)"
	cat licenses/musl.txt
	while read -r path version dir; do
		section "$path $version"
		found=
		for file in "$dir"/*; do
			case $(basename "$file" | tr '[:upper:]' '[:lower:]') in
			license* | licence* | copying* | notice*)
				[ -f "$file" ] || continue
				cat "$file"
				found=1
				;;
			esac
		done
		if [ -z "$found" ]; then
			echo "no license file in $path $version" >&2
			exit 1
		fi
	done <"$list"
} >"$out"
