# Capturing traffic

`--input-raw` reads requests off the network, like `tcpdump`, and puts them back
together. Your application is not changed or slowed down.

```sh
sudo sweet --input-raw :80 --output-http http://staging.example.com
```

Capture needs root, or [two Linux capabilities](Running-as-non-root-user.md).

## Choosing what to capture

| Value | Captures |
|---|---|
| `:80` | Port 80 on every interface |
| `10.0.0.5:80` | Port 80 on that address |
| `127.0.0.1:8080` | Port 8080 over loopback |

Repeat `--input-raw` to capture several ports.

For anything more specific, write your own
[packet filter](https://www.tcpdump.org/manpages/pcap-filter.7.html). It
replaces the one built from the address:

```sh
sudo sweet --input-raw :80 \
  --input-raw-bpf-filter 'tcp dst port 80 and not src host 10.0.0.9' \
  --output-stdout
```

## Capturing responses

Only requests are captured unless you add `--input-raw-track-response`. You need
it to store the original responses, to compare them in
[middleware](Middleware.md), or to send results to
[Elasticsearch](Exporting-to-ElasticSearch.md).

```sh
sudo sweet --input-raw :80 --input-raw-track-response --output-file day.sweet
```

## Keeping the client's address

Replayed requests come from the machine running `sweet`. To pass on the original
client address, name a header for it:

```sh
sudo sweet --input-raw :80 --input-raw-realip-header X-Real-IP \
  --output-http http://staging.example.com
```

## Encrypted traffic

HTTPS cannot be read from the network. Capture where the traffic is already
decrypted: between your load balancer or reverse proxy and your application,
often over loopback.

If that is not possible, your application can send a copy of each request to
`sweet` itself:

```sh
sweet --input-http 127.0.0.1:28019 --output-http http://staging.example.com
```

## Reading a `.pcap` file

Give the file name, a colon and the port:

```sh
sweet --input-raw traffic.pcap:80 --input-raw-engine pcap_file --output-stdout
```

## Traffic mirroring

`sweet` can receive mirrored packets wrapped in VXLAN, for example from AWS VPC
Traffic Mirroring. It listens on UDP port 4789 itself, so it needs no interface
of its own:

```sh
sweet --input-raw :80 --input-raw-engine vxlan --output-stdout
```

Use `--input-raw-vxlan-port` for another port, and `--input-raw-vxlan-vni` to
accept only some networks. For a SPAN port or a tunnel interface, the default
engine with `--input-raw-bpf-filter` is usually enough. VLAN-tagged traffic needs
`--input-raw-vlan`.

## Capture engines

| `--input-raw-engine` | Use |
|---|---|
| `libpcap` | The default, and right for most cases |
| `raw_socket` | Linux only, if libpcap gives trouble |
| `af_packet` | Linux only |
| `pcap_file` | Read a `.pcap` file |
| `vxlan` | Receive mirrored traffic |

## When requests go missing

- Watching the wrong place: check the address, and remember loopback.
- A busy server: raise `--input-raw-buffer-size`, for example to `32mb`.
- Virtual machines with network offloading: add `--input-raw-override-snaplen`.
- Messages cut short: see [Troubleshooting](Troubleshooting.md).

## Next

- [Replay what you capture](Replaying-HTTP-traffic.md)
- [Record it](Saving-and-Replaying-from-file.md)
- [Capture on many machines](Distributed-configuration.md)
- In Kubernetes, you can [capture by pod or deployment](Kubernetes.md)
