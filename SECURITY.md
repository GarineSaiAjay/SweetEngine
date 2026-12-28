# Security policy

## Reporting a vulnerability

Please report privately, not in a public issue: open the repository's
**Security** tab and choose **Report a vulnerability**. Include the version
(`sweet version`), how to reproduce the problem, and what an attacker gains.

You should get a reply within a week. Please allow time for a fix before
publishing details.

## Supported versions

Fixes go into the latest release.

## Running SweetEngine safely

SweetEngine handles real traffic, so treat it and its output as sensitive.

- **Captures contain whatever was sent**: passwords, tokens, cookies, personal
  data. Restrict access to capture files, encrypt them where they are stored,
  and delete them when done. To mask HTTP data, use the
  [rewriting options](docs/Request-rewriting.md) or
  [middleware](docs/Middleware.md). Binary captures cannot be masked.
- **Replay repeats real actions.** Point it at a test system that cannot send
  mail, charge cards or reach production data.
- Capture needs extra privileges. Prefer granting the
  [capability](docs/Running-as-non-root-user.md) to running as root.
- `--input-raw` reads other programs' traffic. Use it only on systems and data
  you are authorized to inspect.
- Network inputs such as `--input-tcp` and `--input-http` do not authenticate
  senders. Do not expose them to untrusted networks.
- `--http-pprof` exposes internal state. Keep it on a local address.
