# Benchmarks

Measured in December 2026 for version 0.1.0, on an Apple M4 Pro (12 cores).
These are single runs on one machine over loopback, which also ran the captured
server, the replay target and the load generator. Use them to compare modes, not
to size a deployment: measure with your own traffic.

## Live capture and replay

`test/load` sends requests over 50 keep-alive connections for 10 seconds, with
1 KB responses, and counts what reaches the replay target. CPU and memory are
those of `sweet` alone.

Linux (Docker on the same machine, kernel 7.0):

| Requests/s | Default | `--output-http-workers 50` | `--recognize-tcp-sessions` |
|---|---|---|---|
| 1,000 | 100% | 100% | 100% |
| 5,000 | 100% | 100% | 100% |
| 10,000 | 100% | 100% | 100% |
| 20,000 | 100%, 0.95 cores | 100%, 0.94 cores | 100%, 0.85 cores |

Memory was between 200 and 600 MB.

macOS 27:

| Requests/s | Default | `--output-http-workers 50` | `--recognize-tcp-sessions` |
|---|---|---|---|
| 1,000 | 98.8% | 100% | 100% |
| 5,000 | 99.5% | 100% | 100% |
| 10,000 | 99.97% | 100% | 100% |
| 20,000 | 98.1%, 3.1 cores | 100%, 1.4 cores | 100%, 1.4 cores |

On macOS the default mode loses some requests: it opens new connections in
bursts, the target resets some, and failed requests are not retried. Limit the
workers, or use sessions. `--verbose 1` logs each failure.

```sh
go build -o sweet ./cmd/sweet
sudo go run ./test/load -sweet ./sweet -rate 5000
sudo go run ./test/load -sweet ./sweet -rate 5000 -- --output-http-workers 50
```

## Parts

macOS, from `make bench`:

| Benchmark | Result |
|---|---|
| Write a capture record (1 KB payload) | 351 ns, 2.9 GB/s |
| Read a capture record (1 KB payload) | 903 ns, 1.1 GB/s |
| Replay an HTTP request in 8 sessions | 15.7 µs |
| Replay 16 KB of binary data | 3.9 µs, 4.1 GB/s |
| Parse a packet | 52 ns |

Capture record figures write to and read from memory, without compression.
