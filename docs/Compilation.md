Compile SweetEngine from a checkout of this repository.

You need Go 1.25 or later and the [libpcap](https://www.tcpdump.org/) headers.

```bash
# Debian and Ubuntu. macOS already includes libpcap.
sudo apt-get install libpcap-dev -y

make build
```

This produces the `sweet` binary in the current directory.
