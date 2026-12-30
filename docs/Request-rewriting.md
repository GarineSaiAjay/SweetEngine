# Rewriting requests

Adjust requests so that they make sense on the test system. For logic these
options cannot express, use [middleware](Middleware.md).

## Headers

Add or replace a header:

```sh
sweet --input-raw :80 --output-http http://staging \
  --http-set-header 'User-Agent: Replayed by SweetEngine' \
  --http-set-header 'Enable-Feature-X: true'
```

Change part of a header, written as `Header: pattern,replacement`:

```sh
sweet --input-raw :80 --output-http http://staging \
  --http-rewrite-header 'Referer: (.*)\.example\.com,$1.test.example.com'
```

If a request lacks the header of one rewrite rule, the rules after it are skipped
for that request, so list the headers that are always present first.

## Query parameters

```sh
sweet --input-raw :80 --output-http http://staging --http-set-param api_key=test
```

## Paths

Written as `pattern:replacement`. Parts captured with `( )` can be used as `$1`,
`$2`. Use single quotes, or the shell will replace `$1` itself.

```sh
sweet --input-raw :80 --output-http http://staging \
  --http-rewrite-url '/v1/user/([^/]+)/ping:/v2/user/$1/ping'
```

The first rule that matches is applied; the others are ignored.

## The Host header

`Host` is normally set to the target of `--output-http`. You can instead:

- keep the captured value, with `--http-original-host`;
- set your own, with `--http-set-header 'Host: test.example.com'`.

## Order of operations

`--http-set-header` and `--http-set-param` are applied first, then
[filters](Request-filtering.md) (which therefore see the new values), then URL
and header rewrites.
