# How it works

Every `sweet` command connects one or more **inputs** to one or more **outputs**.

```
sweet  --input-raw :80   --output-http http://staging   --output-file day.sweet
       └── where from    └── where to                   └── and also here
```

Messages from every input are sent to every output. With `--split-output`, each
message goes to only one of them, in turn.

## Inputs

| Option | Reads from |
|---|---|
| `--input-raw [host]:port` | [Live network traffic](../Capturing-and-replaying-traffic.md) |
| `--input-file path` | A [recording](../Saving-and-Replaying-from-file.md), or an [S3 prefix](../S3.md) |
| `--input-tcp address` | Another [`sweet` instance](../Distributed-configuration.md) |
| `--input-http address` | Requests your application sends to it |
| `--input-kafka-host` with `--input-kafka-topic` | [Kafka](../Distributed-configuration.md#kafka) |
| `--input-dummy` | A test request every second |

## Outputs

| Option | Sends to |
|---|---|
| `--output-http url` | [A web server](../Replaying-HTTP-traffic.md) |
| `--output-binary host:port` | [A TCP server](../Binary.md), byte for byte |
| `--output-file path` | [A file](../Saving-and-Replaying-from-file.md) or [S3](../S3.md) |
| `--output-stdout` | Your terminal |
| `--output-tcp address` | Another `sweet` instance |
| `--output-ws url` | A WebSocket server |
| `--output-kafka-host` with `--output-kafka-topic` | Kafka |
| `--output-null` | Nowhere, for testing inputs |

## Words used in these guides

**Message.** One request, one response, or in binary mode one piece of a
connection. Each has an ID; a request and its responses share it.

**Original response.** What your server really answered. Captured only with
`--input-raw-track-response`.

**Replayed response.** What the test system answered. It is discarded unless you
ask for it with `--output-http-track-response`.

**Session.** One captured TCP connection. See [Sessions](../Sessions.md).

## What capture can and cannot see

`sweet` reads copies of network packets, like `tcpdump`. So:

- your application needs no changes, and is not affected if `sweet` stops;
- it must run where it can see the traffic: on the server, or fed by a
  [mirror](../Capturing-and-replaying-traffic.md#traffic-mirroring);
- **encrypted traffic cannot be read.** Capture behind whatever terminates TLS;
- under very heavy load packets can be missed, and those messages are lost.
