# Recording to files and replaying them

Record traffic now, replay it whenever you like, as often as you like.

```sh
sudo sweet --input-raw :80 --output-file day.sweet      # record
sweet --input-file 'day*' --output-http http://staging  # replay
```

Files use the binary [capture format](Capture-format.md). GoReplay `.gor` files
can still be read. To look inside a file:

```sh
sweet --input-file day_0.sweet --output-stdout
```

> Recordings contain passwords, tokens and personal data exactly as sent.

## Compression

End the name in `.zst` (recommended) or `.gz` to compress:

```sh
sudo sweet --input-raw :80 --output-file day.sweet.zst
```

## File names and parts

By default a recording is split into numbered parts, so `day.sweet` becomes
`day_0.sweet`, `day_1.sweet` and so on. A new part starts when the current one
reaches 32mb or 256 messages, whichever comes first. A later run continues the
numbering.

| Option | Effect |
|---|---|
| `--output-file-append` | Write exactly the name you gave, in one piece |
| `--output-file-size-limit 256mb` | Bigger parts |
| `--output-file-queue-limit 0` | Split by size only |
| `--output-file-max-size-limit 10gb` | Stop after this much in total |

`--output-file-append` adds no parts, but **an existing file of that name is
overwritten** when `sweet` starts.

### Dates in file names

```sh
sudo sweet --input-raw :80 --output-file '/var/captures/%Y-%m-%d-%H.sweet.zst'
```

starts a new file every hour.

| Code | Replaced by |
|---|---|
| `%Y` `%m` `%d` | Year, month, day |
| `%H` `%M` `%S` | Hour, minute, second |
| `%NS` | Nanoseconds |
| `%i` | An ID for this `sweet` process |
| `%t` `%r` | Message type and ID, giving one file per message |

## Replaying

`--input-file` takes a file name or a pattern. **Quote patterns**, so that your
shell does not expand them, and note that a directory name alone reads nothing.

```sh
sweet --input-file '/var/captures/2026-12-*' --output-http http://staging
```

Messages from all matching files are merged in time order, and sent with the
pauses they were recorded with. `sweet` keeps running when the files are
finished; add `--exit-after` to stop it.

| Option | Effect |
|---|---|
| `--input-file-max-wait 1s` | Shorten long quiet periods |
| `--input-file-loop` | Start again at the end |
| `--input-file-dry-run` | Report how many records and how long, without replaying |
| `--input-file-read-depth 1000` | Read further ahead if records are badly out of order |

```
$ sweet --input-file 'day*' --input-file-dry-run --output-null --exit-after 2s
Records found: 6
Files processed: 2
Bytes processed: 774
It will take `5.232069s` to replay at current speed.
```

## Load testing

Add a speed to the file name. `200%` is twice as fast, `50%` half as fast. No
requests are dropped.

```sh
sweet --input-file 'day*|1000%' --input-file-loop --exit-after 10m \
  --output-http http://loadtest.example.com \
  --stats --output-http-stats
```

A small recording looped at high speed makes a steady load with realistic
requests. If the target cannot keep up, requests queue and the real rate falls
below the one you asked for.

## Related

[Recording to S3](S3.md) · [Sessions](Sessions.md) ·
[Rate limiting](Rate-limiting.md) · [All options](Options.md)
