# SweetEngine

SweetEngine records live network traffic and replays it against another system,
for shadow testing, load testing and debugging.

**SweetEngine is built on [GoReplay](https://github.com/buger/goreplay) by Leonid Bugaev,
licensed under LGPLv3.** It is an independent project, not affiliated with or endorsed by GoReplay.

## Status

Early development: expect changes before 1.0.

| Feature | State |
|---|---|
| Capture and replay of HTTP, file input and output, middleware, Kafka, Elasticsearch | Inherited from GoReplay |
| [Capture format](docs/Capture-format.md) and storage interfaces | Done |
| [S3 capture and replay](docs/S3.md) | Done |
| [Keep-alive TCP session pinning](docs/Sessions.md) | Done |
| [Binary protocol replay](docs/Binary.md) | Done |

## Install

See [Installation](docs/Installation.md). Release notes are in the
[changelog](CHANGELOG.md).

## Build

Requires Go 1.25 or later and libpcap headers (`libpcap-dev` on Debian and Ubuntu).

```sh
make build
make test
```

## Usage

```sh
# Print captured traffic (capture needs root)
sudo ./sweet --input-raw :8000 --output-stdout

# Replay it against a staging server
sudo ./sweet --input-raw :8000 --output-http http://staging.example.com
```

See the [documentation](docs/index.md), adapted in part from GoReplay's, and
the [benchmarks](docs/Benchmarks.md).

## Security

Captures hold real data. Read the [security policy](SECURITY.md), which also
says how to report a vulnerability.

## License

LGPLv3. See `LICENSE.txt` and `NOTICE.md`.
