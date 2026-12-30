# Frequently asked questions

### Does it slow down my application?

No. It reads a copy of the network packets and is not in the request path. It
does use CPU and memory on the machine it runs on.

### Which systems does it run on?

Linux and macOS. It is tested on both. Windows is not supported.

### Why does capture need root?

Reading other programs' traffic is privileged. On Linux you can
[grant only that permission](Running-as-non-root-user.md).

### Can it capture HTTPS?

Not from the network. Capture behind your TLS termination, or have your
application send requests to [`--input-http`](Capturing-and-replaying-traffic.md#encrypted-traffic).

### What about logins and session tokens?

The test system does not know production's tokens. Set a test credential with
[`--http-set-header`](Request-rewriting.md), or translate tokens with
[middleware](Middleware.md).

### Are requests replayed in the original order?

With the original timing, but in parallel, so close requests can overtake each
other. [`--recognize-tcp-sessions`](Sessions.md) keeps each connection in order.

### Is it safe to replay production traffic?

Only against a system built for it. Replayed requests do real things: make sure
the target cannot send mail, charge cards or write to production data.

### Which protocols work?

HTTP/1.x by default. Other TCP protocols, including gRPC, in
[binary mode](Binary.md), within its limits.

### Can I read GoReplay recordings?

Yes. `--input-file` reads `.gor` files.

### Is there a request size limit?

5mb by default; raise it with `--copy-buffer-size`.

### Is it free?

Yes. It is open source under the [LGPLv3](../COPYING.LESSER).
