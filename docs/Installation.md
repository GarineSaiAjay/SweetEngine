# Installation

## Homebrew (macOS and Linux)

```sh
brew install GarineSaiAjay/tap/sweetengine
```

## Debian, Ubuntu, Fedora and RHEL

Download the package for your machine from the release, then:

```sh
sudo apt install ./sweetengine_VERSION-1_amd64.deb   # Debian, Ubuntu
sudo dnf install ./sweetengine-VERSION-1.x86_64.rpm  # Fedora, RHEL
```

On ARM the files end in `arm64.deb` and `aarch64.rpm`. They are not signed, so
check them against `SHA256SUMS`, and upgrade by installing the newer file.

## Release archives

Each release has archives for Linux and macOS, on amd64 and arm64, and a
`SHA256SUMS` file.

```sh
sha256sum -c SHA256SUMS --ignore-missing   # macOS: shasum -a 256 -c
tar -xzf sweetengine_VERSION_linux_amd64.tar.gz
sudo install sweetengine_VERSION_linux_amd64/sweet /usr/local/bin/
sweet version
```

Linux binaries are statically linked and need nothing else. macOS binaries need
macOS 13 or later and are not signed: if macOS refuses to run one, remove the
quarantine mark with `xattr -d com.apple.quarantine sweet`.

## Docker

Build the image from the source tree:

```sh
docker build -t sweetengine .
docker run --rm --network host --cap-add NET_RAW --cap-add NET_ADMIN \
  sweetengine --input-raw :8000 --output-stdout
```

Capture from a container sees the host's traffic only with `--network host`, on
Linux.

## From source

See [Compilation](Compilation.md).

## Permissions

Capture needs root, or on Linux the capabilities described in
[Running as a non-root user](Running-as-non-root-user.md). Replaying from a file
needs no privileges.
