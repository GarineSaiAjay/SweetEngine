# Command line options

Every option, grouped by purpose. `sweet --help` prints the same list from the
program you are running.

Options marked *repeatable* may be given more than once. Durations are written
like `500ms`, `5s` or `2m`, and sizes like `512kb`, `32mb` or `1gb`.

Switches such as `--split-output` take no value. To turn one off explicitly,
write `--split-output=false`, with the `=`.

## General

| Option | Default | Meaning |
|---|---|---|
| `--exit-after` | never | Stop after this long |
| `--split-output` | off | Give each message to one output, in turn |
| `--recognize-tcp-sessions` | off | [Replay each connection separately](Sessions.md) |
| `--middleware` | | [Program that changes messages](Middleware.md) |
| `--prettify-http` | off | Decompress and unchunk bodies, for reading |
| `--copy-buffer-size` | 5mb | Largest message passed on; the rest is cut off |
| `--verbose` | 0 | Debug messages; higher numbers print more |
| `--stats` | off | Allow queue statistics to be printed |
| `--http-pprof` | | Serve profiling data on this address |
| `--cpuprofile`, `--memprofile` | | Write a profile to this file |

`sweet version` prints the version, and `sweet file-server address` serves the
current directory for testing.

## Capturing: `--input-raw`

`--input-raw [host]:port` *(repeatable)*. See [Capturing](Capturing-and-replaying-traffic.md).

| Option | Default | Meaning |
|---|---|---|
| `--input-raw-track-response` | off | Also capture the server's responses |
| `--input-raw-protocol` | http | `http`, or `binary` for [any TCP protocol](Binary.md) |
| `--input-raw-engine` | libpcap | `libpcap`, `raw_socket`, `pcap_file` or `vxlan` |
| `--input-raw-realip-header` | | Add the client's address to requests in this header |
| `--input-raw-bpf-filter` | built from the address | Your own packet filter |
| `--input-raw-expire` | 2s | Silence after which a message is considered finished |
| `--input-raw-allow-incomplete` | off | Keep messages that have missing packets |
| `--input-raw-session-timeout` | 5m | Silence after which a connection counts as new |
| `--input-raw-buffer-size` | system, 32mb in binary mode | Kernel buffer for packets not yet read |
| `--input-raw-buffer-timeout` | 2s | How long packets may wait in that buffer |
| `--input-raw-override-snaplen` | off | Capture up to 64 KB of each packet |
| `--input-raw-timestamp-type` | | libpcap timestamp source |
| `--input-raw-promisc` | off | Promiscuous mode |
| `--input-raw-monitor` | off | Wi-Fi monitor mode |
| `--input-raw-ignore-interface` | | Do not listen on this interface *(repeatable)* |
| `--input-raw-vlan`, `--input-raw-vlan-vid` | off | Read VLAN-tagged packets, optionally only some VLANs |
| `--input-raw-vxlan-port`, `--input-raw-vxlan-vni` | 4789 | VXLAN settings |
| `--input-raw-stats` | off | Collect statistics on reassembled messages |

## Replaying HTTP: `--output-http`

`--output-http url` *(repeatable)*. See [Replaying HTTP](Replaying-HTTP-traffic.md).

| Option | Default | Meaning |
|---|---|---|
| `--output-http-timeout` | 5s | Longest wait for a request and its response |
| `--output-http-workers` | unlimited | Most requests in flight at once |
| `--output-http-workers-min` | 1 | Workers kept running |
| `--output-http-worker-timeout` | 2s | How often idle workers are stopped |
| `--output-http-queue-len` | 1000 | Requests that may wait for a worker |
| `--output-http-redirects` | 0 | Redirects to follow |
| `--output-http-skip-verify` | off | Accept any TLS certificate |
| `--output-http-track-response` | off | Pass replayed responses to other outputs |
| `--output-http-response-buffer` | 100kb | Accepted, but does not limit tracked responses |
| `--output-http-session-timeout` | 5m | Close an idle session's connection |
| `--output-http-max-sessions` | 1000 | Most session connections open at once |
| `--output-http-stats`, `--output-http-stats-ms` | off, 5000 | Print queue statistics (also needs `--stats`) |
| `--output-http-elasticsearch` | | [Send results to Elasticsearch](Exporting-to-ElasticSearch.md) |

## Changing and choosing requests

All *repeatable*. See [Filtering](Request-filtering.md),
[Rewriting](Request-rewriting.md) and [Rate limiting](Rate-limiting.md).

| Option | Effect |
|---|---|
| `--http-allow-url`, `--http-disallow-url` | Keep or drop by path |
| `--http-allow-header`, `--http-disallow-header` | Keep or drop by header |
| `--http-allow-method` | Keep only these methods |
| `--http-basic-auth-filter` | Keep by the decoded Basic auth credentials |
| `--http-header-limiter`, `--http-param-limiter` | Keep a fixed share of users |
| `--http-rewrite-url`, `--http-rewrite-header` | Replace by pattern |
| `--http-set-header`, `--http-set-param` | Set a header or query parameter |
| `--http-original-host` | Keep the captured `Host` header |

## Replaying TCP: `--output-binary`

`--output-binary host:port` *(repeatable)*. See [Binary protocols](Binary.md).

| Option | Default | Meaning |
|---|---|---|
| `--output-binary-wait` | none | Wait for replies: `none`, `reply` or `bytes` |
| `--output-binary-timeout` | 5s | Longest wait to connect, write or for a reply |
| `--output-binary-max-sessions` | 1000 | Most connections open at once |
| `--output-binary-session-timeout` | 5m | Close a connection with no data for this long |
| `--output-binary-track-response` | off | Pass the target's data to other outputs |
| `--output-binary-debug` | off | Log read errors |

## Files and S3

`--input-file path` and `--output-file path` *(repeatable)*. See
[Files](Saving-and-Replaying-from-file.md) and [S3](S3.md).

| Option | Default | Meaning |
|---|---|---|
| `--input-file-loop` | off | Start again at the end |
| `--input-file-max-wait` | none | Shorten longer pauses to this |
| `--input-file-read-depth` | 100 | Records read ahead, to sort them by time |
| `--input-file-dry-run` | off | Report what a replay would do |
| `--output-file-append` | off | Write one file, not numbered parts |
| `--output-file-size-limit` | 32mb | Size of each part |
| `--output-file-queue-limit` | 256 | Messages in each part |
| `--output-file-max-size-limit` | 1tb | Stop writing after this much in total |
| `--output-file-flush-interval` | 1s | How often buffered data is written |
| `--output-s3-segment-age` | 1m | Upload at least this often |
| `--output-s3-part-size` | 8mb | Multipart upload part size |
| `--output-s3-spool` | off | Directory for writing to disk before upload |
| `--output-s3-spool-limit` | 1gb | Largest size of that directory |

## Between instances

See [Forwarding and Kafka](Distributed-configuration.md).

| Option | Default | Meaning |
|---|---|---|
| `--input-tcp`, `--output-tcp` | | Receive from or send to another `sweet` |
| `--input-tcp-secure`, `--output-tcp-secure` | off | Use TLS |
| `--input-tcp-certificate`, `--input-tcp-certificate-key` | | Receiver's certificate and key |
| `--output-tcp-skip-verify` | off | Accept any certificate |
| `--output-tcp-workers` | 10 | Parallel connections |
| `--output-tcp-sticky` | off | Send related messages down one connection |
| `--output-tcp-stats` | off | Print queue statistics (also needs `--stats`) |
| `--output-ws`, `--output-ws-workers`, `--output-ws-sticky`, `--output-ws-skip-verify`, `--output-ws-stats` | 10 workers | The same over WebSocket |

## Kafka

| Option | Meaning |
|---|---|
| `--input-kafka-host`, `--output-kafka-host` | Brokers, separated by commas |
| `--input-kafka-topic`, `--output-kafka-topic` | Topic |
| `--input-kafka-json-format`, `--output-kafka-json-format` | Use JSON instead of the text format |
| `--input-kafka-offset` | `-1` newest (default), `-2` oldest; a speed may follow, as `-2\|200%` |
| `--input-kafka-use-sasl`, `--output-kafka-use-sasl` | Turn on SASL |
| `--input-kafka-mechanism`, `--output-kafka-mechanism` | SASL mechanism |
| `--input-kafka-username`, `--output-kafka-username` | SASL user |
| `--input-kafka-password`, `--output-kafka-password` | SASL password |
| `--kafka-tls-ca-cert`, `--kafka-tls-client-cert`, `--kafka-tls-client-key` | TLS files |

## Testing inputs and outputs

| Option | Meaning |
|---|---|
| `--input-dummy` | Produce a request every second |
| `--input-http` | Accept requests over HTTP and pass them on |
| `--output-stdout` | Print messages |
| `--output-null` | Discard messages |
