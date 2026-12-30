# Tutorial

In about ten minutes you will capture requests, copy them to a second server,
record them and replay the recording. Everything runs on your own machine.

You need [`sweet` installed](../Installation.md), `curl` and three terminals.

## 1. Start two servers

`sweet` includes a small file server for trying things out. It serves the current
directory and logs every request it receives.

```sh
sweet file-server 127.0.0.1:8000    # terminal 1: your "production" server
sweet file-server 127.0.0.1:8001    # terminal 2: your "staging" server
```

## 2. Watch the traffic

```sh
# terminal 3
sudo sweet --input-raw 127.0.0.1:8000 --output-stdout
```

Reading network traffic needs special permission, hence `sudo`. To avoid it on
Linux, see [running without root](../Running-as-non-root-user.md).

From any other terminal, send a request:

```sh
curl http://127.0.0.1:8000/hello
```

Terminal 3 prints what `sweet` saw:

```
1 e0d447e07f000001cb0aa59f 1798652647438517000 0
GET /hello HTTP/1.1
Host: 127.0.0.1:8000
User-Agent: curl/8.7.1
Accept: */*

🐵🙈🙉
```

The first line describes the message: its type (`1` is a request), an ID and the
time in nanoseconds. The request follows, and the monkeys mark its end.

Stop `sweet` with Ctrl+C.

## 3. Copy requests to staging

```sh
sudo sweet --input-raw 127.0.0.1:8000 --output-http http://127.0.0.1:8001
```

Run `curl http://127.0.0.1:8000/hello` again. Both servers log the request.
`curl` only ever talks to the first one: the copy is sent separately, and the
second server's answer is thrown away.

## 4. Record

```sh
sudo sweet --input-raw 127.0.0.1:8000 \
  --output-file requests.sweet --output-file-append
```

Send a few requests, then press Ctrl+C. Without `--output-file-append`, the file
would be called `requests_0.sweet`, so that large captures can be split.

## 5. Replay the recording

```sh
sweet --input-file requests.sweet --output-http http://127.0.0.1:8001
```

No `sudo` is needed. Requests arrive with the same pauses between them as when
they were recorded. `sweet` keeps running after the last one, so stop it with
Ctrl+C, or add `--exit-after 30s`.

To replay twice as fast, quote the file name with a speed:

```sh
sweet --input-file 'requests.sweet|200%' --output-http http://127.0.0.1:8001
```

## Before you do this for real

- Replayed requests do real things. A replayed order is an order. Use a test
  system that cannot send email, take payments or reach production data.
- Recordings contain passwords, tokens and personal data exactly as sent.
  Protect the files, and delete them when you are done.

Next: [How it works](basics.md)
