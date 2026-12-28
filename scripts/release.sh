#!/bin/sh
# Builds release archives in dist/.
# Usage: release.sh VERSION [linux] [darwin]
# Linux binaries are built with Docker. macOS binaries need a Mac.
set -eu
version=${1:?usage: release.sh VERSION [linux] [darwin]}
shift
platforms=${*:-linux darwin}
cd "$(dirname "$0")/.."
rm -rf dist
mkdir -p dist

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
		rm -rf "$build"
	done
done

cd dist
if command -v sha256sum >/dev/null; then
	sha256sum ./*.tar.gz >SHA256SUMS
else
	shasum -a 256 ./*.tar.gz >SHA256SUMS
fi
