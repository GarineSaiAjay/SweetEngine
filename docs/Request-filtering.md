# Filtering requests

Keep or drop requests before they are sent anywhere. Patterns are
[regular expressions](https://pkg.go.dev/regexp/syntax). Quote them, so that your
shell leaves them alone.

| Option | Keeps |
|---|---|
| `--http-allow-url '^/api/'` | Paths matching the pattern |
| `--http-disallow-url '^/health'` | Paths **not** matching |
| `--http-allow-method GET` | Only the methods listed |
| `--http-allow-header 'api-version: ^1\.'` | Requests that have the header, with a matching value |
| `--http-disallow-header 'User-Agent: ^Bot'` | Requests without a matching header |
| `--http-basic-auth-filter '^customer[0-9]'` | Basic auth `user:password` matching |

## Examples

Only the API, without health checks:

```sh
sweet --input-raw :80 --output-http http://staging \
  --http-allow-url '^/api/' \
  --http-disallow-url '^/api/health'
```

Only requests that are unlikely to change data:

```sh
sweet --input-raw :80 --output-http http://staging \
  --http-allow-method GET --http-allow-method HEAD --http-allow-method OPTIONS
```

Do not replay what another replay already sent:

```sh
sweet --input-raw :80 --output-http http://staging \
  --http-disallow-header 'User-Agent: Replayed by SweetEngine'
```

## How filters combine

- A URL pattern is matched against the path and query, such as
  `/api/users?page=2`, not against the host name.
- Several `--http-allow-url` options mean **any** of them.
- Several `--http-allow-header` options mean **all** of them.
- Any matching `disallow` option drops the request.
- `--http-basic-auth-filter` lets requests with no Basic auth through.

To keep a percentage of users rather than matching a pattern, see
[rate limiting](Rate-limiting.md).
