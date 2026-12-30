# SweetEngine documentation

SweetEngine copies the traffic arriving at a running service and sends it to
another one, so that you can test with real requests. It watches the network
rather than sitting in front of your service, so it cannot slow requests down or
break them.

## Start here

1. [Installation](Installation.md)
2. [Tutorial](getting-started/tutorial.md): capture, replay and record on your own
   machine.
3. [How it works](getting-started/basics.md): inputs, outputs and the words the
   other guides use.

## I want to…

| Goal | Guide |
|---|---|
| Capture traffic from a server, VLAN, mirror or `.pcap` file | [Capturing](Capturing-and-replaying-traffic.md) |
| Send it to a test system | [Replaying HTTP](Replaying-HTTP-traffic.md) |
| Record it and replay it later, or load test | [Files](Saving-and-Replaying-from-file.md) |
| Keep captures in S3 or MinIO | [S3](S3.md) |
| Keep each client on its own connection | [Sessions](Sessions.md) |
| Replay gRPC or another TCP protocol | [Binary protocols](Binary.md) |
| Replay only some requests | [Filtering](Request-filtering.md) |
| Change URLs, headers or credentials | [Rewriting](Request-rewriting.md) |
| Replay part of the traffic, or cap the rate | [Rate limiting](Rate-limiting.md) |
| Change requests with my own code | [Middleware](Middleware.md) |
| Capture on many machines and replay from one | [Forwarding and Kafka](Distributed-configuration.md) |
| Compare or search replay results | [Elasticsearch](Exporting-to-ElasticSearch.md) |
| Run in Kubernetes | [Kubernetes](Kubernetes.md) |

## Reference

* [All command line options](Options.md)
* [Capture file format](Capture-format.md)
* [Benchmarks](Benchmarks.md)
* [Security policy](../SECURITY.md)

## When something is wrong

[Troubleshooting](Troubleshooting.md) and the [FAQ](FAQ.md).

## Working on SweetEngine

[Compiling](Compilation.md) and [development setup](Development-Setup.md).
