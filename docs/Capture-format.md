# Capture format, version 1

`--output-file` writes this format. `--input-file` reads it, and also reads
GoReplay's text (`.gor`) files. A `.gz` or `.zst` suffix compresses the whole
file with gzip or zstd.

The Go package `sweetengine/capturefile` implements it behind the
`CaptureReader` and `CaptureWriter` interfaces.

All integers are big-endian. Checksums are CRC-32C.

## File header (16 bytes)

| Bytes | Content |
|---|---|
| 8 | `SWEETCAP` |
| 2 | Format version: 1 |
| 2 | Reserved, zero |
| 4 | Checksum of the 12 bytes above |

## Record

| Bytes | Content |
|---|---|
| 4 | Body length |
| 4 | Checksum of the length |
| n | Body |
| 4 | Checksum of the body |

The body is a 2-byte header length, the header, then the payload.

| Header field | Bytes | Content |
|---|---|---|
| Type | 1 | `1` request, `2` response, `3` replayed response, `4` connection closed, `5` raw client data, `6` raw server data, `7` raw replayed data |
| Direction | 1 | 0 unknown, 1 client to server, 2 server to client |
| Flags | 1 | Bit 0: latency is present |
| Timestamp | 8 | Unix time in nanoseconds |
| Latency | 8 | Nanoseconds |
| Sequence | 8 | Order of writing |
| ID | 2 + n | Links a request with its responses |
| Session ID | 2 + n | Connection, empty if unknown |
| Source | 2 + n | `host:port`, empty if unknown |
| Destination | 2 + n | `host:port`, empty if unknown |

A later writer may add fields at the end of the header; readers skip them.
Files may be concatenated.

## Errors

| Error | Meaning |
|---|---|
| `ErrTruncated` | The file ends inside a header or record. Earlier records are still returned. |
| `ErrCorrupt` | A checksum or length is wrong. |
| `ErrUnsupportedVersion` | The file is from a newer format. |
| `ErrMalformed` | A text record cannot be parsed. Reading continues. |

A file cut exactly between two records cannot be told apart from a complete one.
