# Middleware

Middleware is your own program, in any language, that sees each message and can
change it or drop it. Use it to remove personal data, refresh tokens, or anything
the [rewriting options](Request-rewriting.md) cannot express.

```sh
sweet --input-file day.sweet --middleware ./scrub.py --output-http http://staging
```

`sweet` writes messages to your program's standard input and reads them back from
its standard output.

```mermaid
flowchart LR
    I[inputs] -- stdin --> M[your program] -- stdout --> O[outputs]
    R[replayed responses] -- stdin --> M
```

## Protocol

Each message is one line: the whole message, **hex encoded**. Decoded, it is a
header line followed by the HTTP message.

```
1 932079936fa4306fc308d67588178d17d823647c 1439818823587396305 0
GET /a HTTP/1.1
Host: 127.0.0.1

```

The header holds, separated by spaces:

| Field | Meaning |
|---|---|
| Type | `1` request, `2` original response, `3` replayed response |
| ID | Shared by a request and its responses |
| Time | Nanoseconds since 1970 |
| Latency | How long a response took, in nanoseconds |

Original responses (`2`) arrive only with `--input-raw-track-response`, and
replayed ones (`3`) only with `--output-http-track-response`.

## Rules

- Write back each message you want to keep, header included, hex encoded, one per
  line. To drop a message, write nothing.
- **Flush after every line**, or `sweet` will appear to hang.
- Log to standard error; standard output carries only messages.
- Messages arrive as they happen. A response may come long after its request,
  with others in between, so match them by ID.
- If you change a body, update `Content-Length`.

## Example

This adds a header to every request:

```python
#!/usr/bin/env python3
import sys

for line in sys.stdin:
    header, message = bytes.fromhex(line.strip()).split(b"\n", 1)
    if header.startswith(b"1 "):
        message = message.replace(b"\r\n", b"\r\nX-Test: yes\r\n", 1)
    sys.stdout.write((header + b"\n" + message).hex() + "\n")
    sys.stdout.flush()
```

Make it executable with `chmod +x scrub.py`.

## Ready-made helpers

- [Echo examples](../examples/middleware) in shell, Python, Ruby, Java,
  JavaScript and Clojure.
- [token_modifier.go](../examples/middleware/token_modifier.go) learns the tokens
  the test system issues and substitutes them into later requests.
- A [Node.js package](../middleware/README.md).

## Limits

Middleware works with HTTP messages only. [Binary traffic](Binary.md) and
connection-closed events are not passed to it.
