# Forwarding between machines, and Kafka

Capture on your production machines, and do the replaying, filtering or recording
on another one.

```sh
# on the machine that replays
sweet --input-tcp :28020 --output-http http://staging.example.com

# on each production machine
sudo sweet --input-raw :80 --output-tcp replay.internal:28020
```

> **The receiver has no authentication.** Anyone who can reach its port can make
> it send requests. Keep it on a private network and firewall it.

## Encryption

Traffic between the two is plain text unless you turn on TLS:

```sh
sweet --input-tcp :28020 --input-tcp-secure \
  --input-tcp-certificate cert.pem --input-tcp-certificate-key key.pem \
  --output-http http://staging.example.com

sudo sweet --input-raw :80 --output-tcp replay.internal:28020 --output-tcp-secure
```

For a self-signed certificate, add `--output-tcp-skip-verify` on the sender. This
encrypts the traffic but does not check who is receiving it.

## Order and several receivers

The sender uses 10 connections, so messages can arrive out of order.

| Option | Effect |
|---|---|
| `--output-tcp-workers 1` | One connection, keeping the order |
| `--output-tcp-sticky` | A request and its responses use the same connection |
| `--recognize-tcp-sessions --output-tcp-sticky` | So does each [session](Sessions.md) |

To spread load across several receivers, give several outputs and split:

```sh
sweet --input-file 'day*|1000%' --split-output \
  --output-tcp worker1:28020 --output-tcp worker2:28020
```

`--output-ws ws://host:port/path` forwards over WebSocket instead. It needs a
server of your own that accepts the messages.

## Kafka

Send captured messages to a topic:

```sh
sudo sweet --input-raw :80 \
  --output-kafka-host 'kafka1:9092,kafka2:9092' \
  --output-kafka-topic traffic
```

And replay from it:

```sh
sweet --input-kafka-host 'kafka1:9092' --input-kafka-topic traffic \
  --output-http http://staging.example.com
```

Both the host and the topic are required. `--output-kafka-json-format` on the
sender and `--input-kafka-json-format` on the reader use JSON. Reading starts
with new messages; `--input-kafka-offset -2` starts from the oldest. TLS and SASL
options are in the [options list](Options.md#kafka).

The Kafka support comes from GoReplay and has not been tested against a broker in
this project.
