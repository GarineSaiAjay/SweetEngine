# Rate limiting

Send only part of the traffic, or cap it, so that a small test system is not
overwhelmed. Add `|` and a limit to any input or output, and **quote the whole
value**.

| Form | Meaning |
|---|---|
| `'http://staging\|10'` | At most 10 messages a second; the rest are dropped |
| `'http://staging\|25%'` | Each message has a 25% chance of being sent |
| `'day.sweet\|200%'` (file or Kafka input) | Replay twice as fast; nothing is dropped |

```sh
# staging gets at most ten requests a second
sweet --input-raw :80 --output-http 'http://staging|10'

# one instance forwards a tenth of production traffic to another
sweet --input-raw :80 --output-tcp 'replay.local:28020|10%'
```

## Keeping whole users

Random sampling breaks up a user's requests. These options choose users instead:
for a given value of a header or query parameter, every request is kept, or none.

```sh
sweet --input-raw :80 --output-http http://staging \
  --http-header-limiter 'X-API-Key: 25%'

sweet --input-raw :80 --output-http http://staging \
  --http-param-limiter 'user_id: 25%'
```

The choice depends only on the value, so it is the same on every machine and
every run. Requests without the header or parameter are all sent.

## Binary mode

Dropping pieces of a connection would corrupt it. With
[binary traffic](Binary.md), a percentage picks **whole connections**, and a
per-second limit is ignored.
