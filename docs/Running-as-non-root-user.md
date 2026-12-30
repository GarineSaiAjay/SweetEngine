# Running without root

Only capture (`--input-raw`) needs special permission. Replaying, reading files
and forwarding do not.

On Linux you can give `sweet` the two capabilities it needs, and let one group of
users run it. Assuming it is installed as `/usr/bin/sweet` (check with
`command -v sweet`):

```sh
sudo groupadd --system sweet
sudo usermod -aG sweet "$USER"          # log out and in again afterwards
sudo chgrp sweet /usr/bin/sweet
sudo chmod 0750 /usr/bin/sweet
sudo setcap cap_net_raw,cap_net_admin+eip /usr/bin/sweet
```

Run `setcap` last: changing the owner or group of a file removes its
capabilities. Upgrading `sweet` replaces the file, so repeat the last three
commands afterwards.

Anyone in the group can read all traffic on the machine, including passwords.
Add users accordingly.

On macOS, capture needs `sudo`, or read access to `/dev/bpf*`.
