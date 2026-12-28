# Notice

SweetEngine is a modified version of [GoReplay](https://github.com/buger/goreplay),
Copyright (c) 2011-present Leonid Bugaev. It is licensed under the LGPLv3
(see `LICENSE.txt`, `COPYING.LESSER` and `COPYING`). It is an independent
project, not affiliated with or endorsed by GoReplay.

Based on commit 251e45a of https://github.com/probelabs/goreplay.

## Changes from upstream (2026-12-28)

- Removed the commercially licensed files (`pro.go`, `*_pro.go`) and `COMM-LICENSE`,
  which `LICENSE.txt` mentions. They are not part of SweetEngine.
- Removed the upstream website, packaging and CI configuration.
- Removed the previous S3 reader and the PRO license checks.
- Added a binary capture format (`capturefile/`), now written by `--output-file`.
- Added S3 capture and replay, and zstd compression, using AWS SDK for Go v2.
- Added TCP session tracking and pinned replay, splitting of pipelined requests,
  and fixes for data races.
- Added binary capture and replay of raw connection bytes.
- Renamed the module, package and binary, and rebranded help text, docs and examples.

The guides in `docs/` are adapted from GoReplay's and are licensed under CC BY-SA 4.0.
