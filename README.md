# SweetEngine

[![test](https://github.com/GarineSaiAjay/SweetEngine/actions/workflows/ci-test.yaml/badge.svg)](https://github.com/GarineSaiAjay/SweetEngine/actions/workflows/ci-test.yaml)

**Capture your real traffic. Replay it against the system you want to test.**

SweetEngine listens on a network port, records what clients send, and sends it
again to staging, a new version or a test database, live or later. Your
application needs no changes and no proxy in front of it.

```mermaid
flowchart LR
    clients([Clients]) --> prod[Your service]
    prod -. captured .-> sweet[sweet]
    sweet -- live --> staging[Test system]
    sweet -- record --> store[(File or S3)]
    store -- replay later --> staging
```

Use it to try a release on real requests before users do, to load test with a
realistic mix of traffic, or to reproduce a bug from the traffic that caused it.

## Features

- **HTTP capture and replay**, with [filtering](docs/Request-filtering.md),
  [rewriting](docs/Request-rewriting.md), [rate limiting](docs/Rate-limiting.md)
  and [middleware](docs/Middleware.md) in any language.
- **[Keep-alive sessions](docs/Sessions.md)**: each captured connection is
  replayed on its own connection, with its requests in order.
- **[Binary protocols](docs/Binary.md)**: replay gRPC, custom RPC and other TCP
  protocols byte for byte. Plaintext HTTP/2 follows the target's flow control.
- **[S3 storage](docs/S3.md)**: record straight to a bucket and replay from it,
  with compression and an optional disk spool. Tested with MinIO.
- **Files** in a [checksummed format](docs/Capture-format.md). GoReplay `.gor`
  files can still be read.

Kafka and Elasticsearch support is inherited from GoReplay.

## Install

```sh
# Homebrew (macOS and Linux)
brew install GarineSaiAjay/tap/sweetengine

# Docker
docker pull ghcr.io/garinesaiajay/sweetengine:0.1.1
```

`.deb`, `.rpm` and `.tar.gz` downloads for amd64 and arm64 are on the
[releases page](https://github.com/GarineSaiAjay/SweetEngine/releases). See
[Installation](docs/Installation.md) for each method.

## Quick start

Capturing needs root or [the right capabilities](docs/Running-as-non-root-user.md).
Replaying from a file does not.

```sh
# See what is arriving on port 8000
sudo sweet --input-raw :8000 --output-stdout

# Copy it to staging as it happens
sudo sweet --input-raw :8000 --output-http http://staging.example.com

# Record now, replay later at twice the speed
sudo sweet --input-raw :8000 --output-file capture.sweet --output-file-append
sweet --input-file 'capture.sweet|200%' --output-http http://staging.example.com
```

More recipes:

```sh
# Only some requests, one captured connection to one replayed connection
sudo sweet --input-raw :8000 --output-http http://staging.example.com \
  --http-allow-url /api --recognize-tcp-sessions

# Record to S3
sudo sweet --input-raw :8000 --output-file 's3://my-bucket/%Y-%m-%d/capture.sweet.zst'

# gRPC or another binary protocol
sudo sweet --input-raw :50051 --input-raw-protocol binary --input-raw-track-response \
  --output-binary staging.example.com:50051 --output-binary-wait reply
```

## Before you use it

- **Captures hold whatever was sent**, including passwords and tokens. Protect
  them as you would the system they came from.
- **Replay repeats real actions.** Point it at a system that cannot send mail,
  charge cards or touch production data.
- **TLS traffic cannot be replayed.** Capture where traffic is plaintext, such as
  behind your load balancer.
- **Logins with one-time challenges**, as in many databases, are rejected on
  replay.
- **Version 0.x**: options and formats may change before 1.0.

## Documentation

[All guides](docs/index.md) · [Tutorial](docs/getting-started/tutorial.md) ·
[All options](docs/Options.md) · [Troubleshooting](docs/Troubleshooting.md) ·
[Benchmarks](docs/Benchmarks.md) · [Changelog](CHANGELOG.md) ·
[Security policy](SECURITY.md)

## Build from source

Needs Go 1.26 or later, a C compiler and the libpcap headers (`libpcap-dev` on
Debian and Ubuntu).

```sh
make build
make test    # capture tests need the same privileges as capture
```

## Credits and license

**SweetEngine is built on [GoReplay](https://github.com/buger/goreplay) by Leonid
Bugaev.** It is an independent project, not affiliated with or endorsed by
GoReplay.

Licensed under LGPLv3. See [LICENSE.txt](LICENSE.txt) and [NOTICE.md](NOTICE.md).
The guides adapted from GoReplay's are licensed under CC BY-SA 4.0.
