#!/bin/sh
# Prints the Homebrew formula for a release, from its checksums.
# Usage: brew-formula.sh VERSION SHA256SUMS [BASE_URL]
set -eu
usage='usage: brew-formula.sh VERSION SHA256SUMS [BASE_URL]'
version=${1:?$usage}
sums=${2:?$usage}
base=${3:-https://github.com/GarineSaiAjay/SweetEngine/releases/download/v$version}

# download OS ARCH
download() {
	file=sweetengine_${version}_$1_$2.tar.gz
	sum=$(awk -v file="$file" '{ sub(/^\.\//, "", $2) } $2 == file { print $1 }' "$sums")
	if [ -z "$sum" ]; then
		echo "no checksum for $file in $sums" >&2
		exit 1
	fi
	printf '      url "%s/%s"\n      sha256 "%s"\n' "$base" "$file" "$sum"
}

# Assigned first, so that a missing checksum stops the script.
mac_arm=$(download darwin arm64)
mac_intel=$(download darwin amd64)
linux_arm=$(download linux arm64)
linux_intel=$(download linux amd64)

cat <<FORMULA
class Sweetengine < Formula
  desc "Capture live network traffic and replay it against another system"
  homepage "https://github.com/GarineSaiAjay/SweetEngine"
  version "$version"
  license "LGPL-3.0-only"

  on_macos do
    on_arm do
$mac_arm
    end
    on_intel do
$mac_intel
    end
  end

  on_linux do
    on_arm do
$linux_arm
    end
    on_intel do
$linux_intel
    end
  end

  def install
    bin.install "sweet"
    doc.install "docs", "NOTICE.md", "LICENSE.txt", "COPYING", "COPYING.LESSER", "THIRD_PARTY_LICENSES.txt"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/sweet version")
  end
end
FORMULA
