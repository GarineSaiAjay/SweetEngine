# Replaying HTTP traffic

`--output-http` sends each request to another server. It works with captured
traffic and with recordings:

```sh
sudo sweet --input-raw :8000 --output-http http://staging.example.com
sweet --input-file day.sweet --output-http http://staging.example.com
```

> **Use a test system.** Replayed requests carry real data, cookies and tokens,
> and do real things.

## The target address

Give a scheme, host and port only. **Do not add a path, not even a trailing
`/`:** if the address has one, every request is sent to that path instead of its
own.

| Address | A captured `GET /users/7` is sent as |
|---|---|
| `http://staging:8080` | `GET /users/7` |
| `http://staging:8080/` | `GET /` |

To change paths, use [`--http-rewrite-url`](Request-rewriting.md).

The `Host` header is replaced with the target's. Add `--http-original-host` to
keep the captured one, for example when one server handles several domains.

## Several targets

Every request goes to every target:

```sh
sweet --input-raw :80 \
  --output-http http://staging.example.com \
  --output-http http://dev.example.com
```

With `--split-output` they take turns instead. Write the option alone: in
`--split-output true`, the word `true` makes `sweet` ignore every option after it.

## Authentication

A user name and password in the address (`http://user:pass@host`) are **not**
sent. Set the header yourself:

```sh
sweet --input-file day.sweet --output-http http://staging.example.com \
  --http-set-header "Authorization: Basic $(printf 'user:pass' | base64)"
```

This replaces whatever `Authorization` the request had. For tokens that differ
between systems, use [middleware](Middleware.md).

## HTTPS targets

`https://` addresses work. For a self-signed certificate, add
`--output-http-skip-verify`.

## Redirects

Redirects are not followed, because a real client would send its next request
itself and you have captured it already. To follow them:

```sh
sweet --input-file day.sweet --output-http http://staging --output-http-redirects 2
```

## Timeouts

A request is given 5 seconds. Change that with `--output-http-timeout 30s`.

## Workers and throughput

Requests are sent by a pool of workers that grows as requests queue up and
shrinks when they are idle.

- `--output-http-workers 50` sets the most requests in flight at once. There is
  no limit by default, so set one to protect a small test system.
- `--output-http-workers-min` sets how many stay running (1).
- `--output-http-queue-len` sets how many may wait (1000). When the queue is
  full, `sweet` waits, which delays everything behind it.

Because workers run in parallel, **requests can arrive in a different order from
the one they were captured in**, especially when they are close together. If
order matters, use [sessions](Sessions.md).

## Looking at the results

The test system's responses are discarded by default.

```sh
sweet --input-file day.sweet --output-http http://staging \
  --output-http-track-response --output-stdout
```

This prints them, as message type `3`. They can also go to a file, to
[middleware](Middleware.md) or to [Elasticsearch](Exporting-to-ElasticSearch.md).

To see how full the queue is, add `--stats --output-http-stats`.

## Related

[Filtering](Request-filtering.md) · [Rewriting](Request-rewriting.md) ·
[Rate limiting](Rate-limiting.md) · [All options](Options.md)
