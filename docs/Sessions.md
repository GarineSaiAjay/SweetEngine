# Keep-alive session pinning

With `--recognize-tcp-sessions`, each captured TCP connection is replayed over a
connection of its own, and its requests are sent one at a time, in order.
Different sessions run concurrently.

```sh
# Capture and replay directly
sudo ./sweet --input-raw :8000 --output-http http://staging.example.com --recognize-tcp-sessions

# Record now, replay later: set the flag in both places
sudo ./sweet --input-raw :8000 --output-file capture.sweet --recognize-tcp-sessions
./sweet --input-file capture.sweet --output-http http://staging.example.com --recognize-tcp-sessions
```

> **Pinning preserves transport affinity, not authentication or session state.**
> Cookies, tokens and CSRF values in the captured requests are sent as they
> were. Rewrite them with the [header options](Request-rewriting.md) or
> [middleware](Middleware.md).

## How connections are identified

At capture time, each connection is identified by its client and server
addresses and ports, and given a session ID. A new SYN, a FIN or RST, or
`--input-raw-session-timeout` (5 minutes) of silence means that later packets on
the same ports are a new session. Session IDs are stored in capture files.

With the flag set while capturing, a close is recorded as a message of type `4`,
and replay closes the matching connection after its queued requests.

## Replay options

| Option | Default | Meaning |
|---|---|---|
| `--output-http-session-timeout` | 5m | Close an idle session's connection |
| `--output-http-max-sessions` | 1000 | Most connections open at once |
| `--output-http-queue-len` | 1000 | Most requests waiting, across sessions |
| `--output-http-timeout` | 5s | Longest wait for one response |

At the session limit, the session idle longest is closed to make room. If all are
busy, replay waits. `--output-http-workers` does not apply.

With `--split-output`, each session goes to the same output.

## Limits

- One connection per session cannot always be kept. If the target closes it, or a
  request times out, the next request uses a new one. Reconnects are counted, and
  reported when SweetEngine exits.
- **Middleware** does not receive close messages or carry session IDs, so
  connections are grouped by client address and port, and close when idle.
- `--output-tcp` also drops session IDs, with the same grouping. Use
  `--output-tcp-sticky` and `--recognize-tcp-sessions` to keep a session on one
  connection to the aggregator.
- Pipelined requests with chunked bodies sharing a packet, or a request starting
  in the middle of a packet, are not separated.
- Pipelined requests are sent one at a time rather than pipelined.
- If capture starts in the middle of a connection, its ID begins at the first
  request seen.
- This page is about HTTP. For other protocols see [Binary protocols](Binary.md).
