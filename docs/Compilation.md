# Compiling

Most people can [install a release](Installation.md) instead.

You need Go 1.26 or later, a C compiler and the
[libpcap](https://www.tcpdump.org/) headers.

```sh
# Debian and Ubuntu
sudo apt-get install -y build-essential libpcap-dev
# Fedora
sudo dnf install -y gcc make libpcap-devel
# macOS: install the Xcode command line tools, which include libpcap
xcode-select --install

git clone https://github.com/GarineSaiAjay/SweetEngine.git
cd SweetEngine
make build
```

This produces `sweet` in the current directory. Without `make`:

```sh
go build -o sweet ./cmd/sweet
```

To build a container image instead:

```sh
docker build -t sweetengine .
```
