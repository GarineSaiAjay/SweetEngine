# Troubleshooting

Start by finding out which half is failing. This shows what `sweet` captures,
with debug messages:

```sh
sudo sweet --input-raw :80 --output-stdout --verbose 2
```

## Nothing is captured

- **Permission errors:** use `sudo`, or [set capabilities](Running-as-non-root-user.md).
- **Wrong address or port:** `--input-raw` takes the port your server listens on.
  A proxy on the same machine often reaches it over `127.0.0.1`.
- **HTTPS:** encrypted traffic cannot be read. See
  [encrypted traffic](Capturing-and-replaying-traffic.md#encrypted-traffic).
- **Containers:** run `sweet` in the same network namespace, or on the host
  interface the traffic crosses.

Compare with `sudo tcpdump -i any port 80`. If `tcpdump` sees nothing either, the
traffic is not there to capture.

## Captured, but not replayed

| Symptom | Check |
|---|---|
| Every request goes to `/` or one path | Remove the path or trailing `/` from [the target](Replaying-HTTP-traffic.md#the-target-address) |
| `401` or `403` from the target | A user and password in the address are [not sent](Replaying-HTTP-traffic.md#authentication); tokens may differ between systems |
| Options seem ignored | A word after a switch, as in `--split-output true`, stops all later options being read |
| Only some requests | A [filter or limit](Request-filtering.md); or `--split-output` |
| Wrong site answers | The `Host` header: see [rewriting](Request-rewriting.md#the-host-header) |

## Replaying a file does nothing

- A directory name reads nothing. Give a quoted pattern, such as `'captures/*'`.
- Without `--output-file-append`, the file is `day_0.sweet`, not `day.sweet`.
- The first request waits as long as it did in the recording. Run with
  `--input-file-dry-run` to see how long a replay takes.

## Requests are missing or cut short

- Packets dropped by the kernel: raise `--input-raw-buffer-size`, for example to
  `32mb`.
- Virtual machines: add `--input-raw-override-snaplen`.
- Messages over 5mb are cut; raise `--copy-buffer-size`.
- Slow or stalled clients: raise `--input-raw-expire` (2s).
- `--input-raw-allow-incomplete` keeps messages with gaps, which may be damaged.

## Replay is too slow

Turn on statistics:

```sh
sweet --input-file 'day*' --output-http http://staging --stats --output-http-stats
```

Each line shows `latest,mean,max,count,count/second,goroutines`, where the first
three are the queue length. A queue that keeps growing means requests arrive
faster than the target answers them.

- Check the target first: its CPU, database and logs.
- Check the network between them.
- If you set `--output-http-workers`, raise it.

For forwarding, use `--output-tcp-stats` in the same way.

## `too many open files`

Raise the limit before starting `sweet`:

```sh
ulimit -n 65536
```

## Still stuck

Open an [issue](https://github.com/GarineSaiAjay/SweetEngine/issues) with your
command, the version (`sweet version`), the operating system and the
`--verbose 2` output. Remove passwords, tokens and personal data first. Report
security problems [privately](../SECURITY.md).
