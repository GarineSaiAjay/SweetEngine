# Binary protocols

In binary mode SweetEngine records the bytes of each TCP connection without
parsing them, and replays them to a TCP target: one connection for each captured
one, with the client's data in order. Use it for gRPC, custom RPC protocols and
database wire protocols.

> **Captures can contain passwords, tokens and personal data.** Keep capture
> files as protected as the system they came from, encrypt them where they are
> stored (see [S3](S3.md)), and mask sensitive data before sharing them.
> SweetEngine does not mask binary data.

## Use

```sh
# Record, including what the server sends, which the wait modes need
sudo ./sweet --input-raw :50051 --input-raw-protocol binary \
  --input-raw-track-response --output-file capture.sweet

# Replay with the recorded timing, holding back until the server has replied
./sweet --input-file capture.sweet --output-binary staging:50051 \
  --output-binary-wait reply
```

`--input-raw` can also replay directly with `--output-binary`. Change replay
speed as usual, with `--input-file "capture.sweet|200%"`.

## HTTP/2 and gRPC

Plaintext HTTP/2 is recognised from the start of a connection, and SweetEngine
then acts as the client instead of copying bytes:

- Data is sent only as the target's flow control windows allow.
- The target's settings and pings are answered, and its data acknowledged.
  Captured window updates, pings and acknowledgements are not sent.
- A request waits until the responses the original client had received before it
  have arrived, unless `--output-binary-wait` is `none`. `reply` and `bytes`
  behave the same.
- The connection is closed only after the requests sent on it are answered.

Waiting for responses needs `--input-raw-track-response` while capturing.
Without it, requests follow the recorded timing.

Within a stream, the client's messages do not wait for the server's, so a
bidirectional call in which the client answers the server may not replay
faithfully. The target's limits on frame size, concurrent streams and header
table size are assumed to match the original server's.

## Waiting for the server

This applies to protocols other than HTTP/2.

Data that followed a server reply in the capture can be held back until the
target replies:

| `--output-binary-wait` | Waits for | Suits |
|---|---|---|
| `none` (default) | Nothing: recorded timing only | Protocols that do not wait for replies |
| `reply` | Any data from the server | Simple request and response protocols |
| `bytes` | As much data as the server sent in the capture | Protocols whose replies are the same size each time |

`bytes` is the strictest. A protocol whose replies vary in size, or which has
its own flow control, can stall it. If the target sends less than the original did, the
wait ends after `--output-binary-timeout` (5s) and replay carries on. Timed out
waits are counted and reported on exit.

## Options

| Option | Default | Meaning |
|---|---|---|
| `--output-binary-timeout` | 5s | Longest wait to connect, write, or for a reply |
| `--output-binary-max-sessions` | 1000 | Most connections open at once |
| `--output-binary-session-timeout` | 5m | Close a connection with no data for this long |
| `--output-binary-track-response` | off | Pass the target's data to other outputs |
| `--input-raw-session-timeout` | 5m | Silence after which a captured connection counts as new |

## Limits

- **TLS traffic cannot be replayed.** Capture sees only ciphertext. Record where
  traffic is plaintext, such as behind the TLS terminator.
- **Replay sends what was captured.** Protocols whose logins answer a one-time
  challenge, as many databases do, reject it, and so does anything that checks
  timestamps or nonces. gRPC is tested in plaintext only.
- **Start capturing before connections open.** A connection already open is
  recorded from the middle, which most servers cannot make sense of. For
  long-lived pooled connections, restart the clients, and raise both session
  timeouts if they can be silent for over 5 minutes.
- **A connection with missing data ends there.** If capture drops packets, the
  session is closed rather than replayed with a hole, and a message is logged.
  Binary mode uses a 32 MB capture buffer; raise it with
  `--input-raw-buffer-size` if that happens.
- **No reconnects.** If the target closes a connection or a write fails, the
  rest of that session is skipped, and counted.
- A connection waiting on a slow target can delay the others.
- HTTP options (filtering, rewriting) and middleware do not apply.
- Rate limits do not apply, as dropping part of a stream would
  corrupt it. A percentage limit, such as `"staging:50051|10%"`, picks whole
  connections.
- Replay from files. Relaying through `--output-tcp` frames messages with a text
  separator that binary data could contain.

## Protocol-specific encoding

Programs built on the SweetEngine package can set `BinaryOutputConfig.NewEncoder`
to change data as it is sent, for example to replace a login. Each connection
gets its own `Encoder`, so it can keep state. There is no command line option.
