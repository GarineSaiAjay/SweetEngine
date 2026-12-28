#!/bin/sh
# Builds release archives, and .deb and .rpm packages for Linux, in dist/.
# Usage: release.sh VERSION [linux] [darwin]
# Linux binaries are built with Docker. macOS binaries need a Mac.
set -eu
version=${1:?usage: release.sh VERSION [linux] [darwin]}
shift
platforms=${*:-linux darwin}
cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p dist

nfpm=github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2

# package ARCH DIRECTORY
package() {
	config=$2/nfpm.yaml
	# nfpm does not expand variables in file paths.
	sed -e "s|\${ARCH}|$1|" -e "s|\${VERSION}|$version|" -e "s|\${BUILD}|$2|" packaging/nfpm.yaml >"$config"
	for format in deb rpm; do
		go run "$nfpm" package --config "$config" --packager "$format" --target dist/
	done
}

# archive OS ARCH DIRECTORY
archive() {
	name=sweetengine_${version}_$1_$2
	mkdir -p "dist/$name"
	cp "$3/sweet" "$3/THIRD_PARTY_LICENSES.txt" README.md CHANGELOG.md SECURITY.md \
		NOTICE.md LICENSE.txt COPYING COPYING.LESSER "dist/$name/"
	cp -R docs "dist/$name/docs"
	COPYFILE_DISABLE=1 tar -C dist -czf "dist/$name.tar.gz" "$name"
	rm -rf "dist/$name"
}

for os in $platforms; do
	for arch in amd64 arm64; do
		build=dist/build_${os}_$arch
		case $os in
		linux)
			docker buildx build --platform "linux/$arch" --build-arg "VERSION=$version" \
				--target binary --output "type=local,dest=$build" .
			;;
		darwin)
			clang_arch=$arch
			[ "$arch" = amd64 ] && clang_arch=x86_64
			mkdir -p "$build"
			CGO_ENABLED=1 GOOS=darwin GOARCH=$arch CC="clang -arch $clang_arch" MACOSX_DEPLOYMENT_TARGET=13.0 \
				go build -trimpath -ldflags "-s -w -X github.com/GarineSaiAjay/SweetEngine.VERSION=$version" -o "$build/sweet" ./cmd/sweet
			sh scripts/third-party-licenses.sh "$build/THIRD_PARTY_LICENSES.txt"
			;;
		*)
			echo "unknown platform $os" >&2
			exit 1
			;;
		esac
		archive "$os" "$arch" "$build"
		[ "$os" = linux ] && package "$arch" "$build"
		rm -rf "$build"
	done
done

cd dist
if command -v sha256sum >/dev/null; then
	sum=sha256sum
else
	sum="shasum -a 256"
fi
# Only the files this run built: there are no packages without Linux.
for file in ./*.tar.gz ./*.deb ./*.rpm; do
	if [ -e "$file" ]; then $sum "$file"; fi
done >SHA256SUMS
