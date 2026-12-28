## Setup

Clone this repository, then install Go 1.26 or later and the libpcap headers (see [Compilation](Compilation.md)).

## Testing

```
make test
```

To run one test:

```
go test . -run TestEmitterFiltered
```

## Building

```
make build
```

To build a container image:

```
docker build -t sweetengine .
```
