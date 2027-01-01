# Changelog

## 0.1.2 (2027-01-01)

### Changed
- Rewritten documentation, with a [list of every option](docs/Options.md).

### Fixed
- `--input-tcp` could overwrite messages still waiting to be processed, so that
  some requests were sent twice and others lost. It also left an extra newline on
  each message.
- The sample Kubernetes manifest passed its options in a form `sweet` rejects.

## 0.1.1 (2026-12-29)

### Added
- `.deb` and `.rpm` packages, and a Homebrew formula.

## 0.1.0 (2026-12-28)

First release. Built on [GoReplay](https://github.com/buger/goreplay); see
[NOTICE.md](NOTICE.md).

### Added
- Binary [capture format](docs/Capture-format.md) with checksums. GoReplay
  `.gor` files can still be read.
- [S3 capture and replay](docs/S3.md), with compression and a local spool.
- [Keep-alive session pinning](docs/Sessions.md): each captured connection is
  replayed on its own connection.
- [Binary protocol replay](docs/Binary.md) for gRPC and other TCP protocols.
- `sweet version`.
- HTTP/2-aware replay, so that gRPC follows the target's flow control.
- A 32 MB capture buffer in binary mode, and a message when dropped packets cut
  a recording short.

### Fixed
- Data races in file input and packet capture.
- Pipelined requests arriving in one packet were lost.
- TCP sequence number wraparound could misorder data.
- HTTP replay opened a new connection for most requests, and lost many under
  load.
- `--input-http` was documented but could not be used.

### Removed
- GoReplay PRO features and license checks.

### Known limits
- TLS traffic is not decrypted.
- Protocols with one-time login challenges usually fail to replay.
