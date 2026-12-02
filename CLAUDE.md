# drive-scan-viewer

Web viewer for ncdu scans of the company NAS (baobab-style folder list + ring chart), plus helper tools.
README.md is the user documentation; keep it in step with any behaviour change.

## PUBLIC repository

`github.com/equa/drive-scan-viewer` is public. Never commit real scan data, real share paths, user or
folder names from scans, or log output. Use placeholders such as `/<drive path>/Users/x`. `data/`,
`*.json`, `*.json.gz` and `*.log` are gitignored for this reason. Stage files by name, never `git add -A`.

## Layout

- `app/server.py` – stdlib HTTP server, JSON API, `PATH_MAP` display rewrite of paths.
- `app/ncdu.py` – streaming loader for ncdu JSON exports, packs entries into flat arrays
  (pre-order: subtree of node `n` is the id range `[n, n + items[n])`).
- `app/static/` – vanilla JS/CSS frontend, no build step.
- `Containerfile`, `compose.yml` – podman deployment, `data/` mounted read-only at `/data`.
- `tools/scan-users.py` – runs `nice -19 ncdu -0 -e -x -o` once per sub-folder of ROOT (or `--as-one`),
  writes `<clean_name>.json` via a `.part` file + rename, logs to `DATA_DIR/scan-users.log`.
- `tools/g-drive-cleanup.py` – move items into `0_ARCHIVE___` / `0_TRASH___` at the drive top.
- `tools/g-drive-cleanup/` – Go (stdlib only) version with Explorer right-click menu; the user-facing tool.

## Conventions

- Python ≥ 3.10, standard library only (no pip dependencies). Go: standard library only.
- Plain, short comments; English UI and docs.

## Environment

- Scans run on the **host**, where the NAS is mounted (SMB/CIFS: every entry has uid 0 and the same
  mode). This dev container has neither the NAS mount nor `ncdu`; `/work` is shared with the host.
- Host ncdu is 2.11 (`-t N` threads exist since 2.5; with `-o` JSON a threaded scan buffers the whole tree
  in memory before writing).
- Scan sizes for scale: one large user dir ≈ 31k dirs / 88k files / 11 MB JSON, ~50 s over SMB.
- Go toolchain: `~/.local/go/bin`. Tests: `cd tools/g-drive-cleanup && go test ./...`.
- Run the viewer locally: `DATA_DIR=data python3 app/server.py` (port 8080).

## ncdu JSON shape

`[1, 2, {progname, progver, timestamp}, [rootinfo, child...]]`; a directory is an array whose first item is
its info object, a file is an info object. With `-e` every entry (directories too) has its own `mtime`,
`uid`, `gid`, `mode`. Sizes are `asize` / `dsize`.
