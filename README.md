# NAS Usage Browser

A small web app for browsing [ncdu](https://dev.yorhel.nl/ncdu) scan results of the shared NAS,
in the style of GNOME Disk Usage Analyzer (baobab): a folder list next to a ring chart.
It does not scan anything itself. It reads ncdu JSON exports from `data/`.

## Making scans

```sh
nice -19 ncdu -e -x -o /path/to/data/users-username.json /<drive path>/Users/username   # one scan per directory works fine
nice -19 ncdu -e -x -o- /<drive path>/Projects | gzip > /path/to/data/projects.json.gz # compressed is also supported
```

`tools/scan-users.py [--max-dirs N | --as-one] [ROOT] [DATA_DIR]` runs one scan per sub-folder of `ROOT` (for example
every user directory) and logs to `DATA_DIR/scan-users.log`. Each file is renamed into place only when its
scan is done. `--max-dirs N` scans only N randomly chosen sub-folders, for a trial run.
`--as-one` scans `ROOT` itself into a single file named after it, for example to re-scan one user:
it gets the same file name as in a full run, so it replaces that user's previous scan.

Any `*.json` or `*.json.gz` file under `data/` (subfolders included) appears in the scan picker.
You can select several at once: they are shown side by side under an "All selected scans" root.
A changed file is reloaded automatically the next time someone opens it.

## Archiving and trashing

Create the two folders `0_ARCHIVE___` and `0_TRASH___` at the top of the drive (or of whatever level should
count as the top). `tools/g-drive-cleanup.py` finds them by searching upwards from the current directory and
moves things into them, keeping their path below the top. Because the paths are relative to the top, the same
script works on Linux (`/<drive path>`) and on Windows (`G:\`):

```sh
cd <top>/Users/x/Projects/A
g-drive-cleanup.py --archive cfd docs    # -> <top>/0_ARCHIVE___/Users/x/Projects/A/{cfd,docs}
g-drive-cleanup.py --trash old-runs      # -> <top>/0_TRASH___/Users/x/Projects/A/old-runs
g-drive-cleanup.py --restore cfd         # back again (--from archive|trash if it is in both)
```

`-n` shows the moves without making them. An existing target is an error unless `--keep-both` is given, which
adds a timestamp to the name. Moves are plain renames and fail rather than copy across drives. Each move is
logged to `cleanup.log` in the archive or trash folder.

`tools/g-drive-cleanup.ps1` does the same for Windows users without Python, with PowerShell-style options
(`-Archive`, `-Trash`, `-Restore`, `-From`, `-KeepBoth`, `-DryRun`):

```powershell
cd G:\Users\x\Projects\A
powershell -ExecutionPolicy Bypass -File \path\to\g-drive-cleanup.ps1 -Archive cfd docs
```

`-ExecutionPolicy Bypass` is only needed where script execution is restricted (the default on Windows);
`Get-Help .\g-drive-cleanup.ps1 -Full` shows the options.

### Right-click menu on Windows

`tools/g-drive-cleanup/` is a Go version for people who never open a terminal. It adds a "G-drive cleanup"
entry to the Explorer right-click menu for files and folders, with "Move to archive", "Move to trash" and
"Restore to original place" (for an item picked inside `0_ARCHIVE___` or `0_TRASH___`). It asks once before
moving, also when many items are selected, and shows errors in a dialog. Unlike the scripts it never refuses
a name clash: the moved item gets a timestamp added to its name instead.

Build it with Go 1.22 or later (standard library only). Any OS can build for any other, so all three can
be made on one machine:

```sh
cd tools/g-drive-cleanup
go test ./...

# Windows: -H=windowsgui gives dialogs and no console window
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui -s -w" -o g-drive-cleanup.exe .

# Linux
GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o g-drive-cleanup-linux .

# macOS: arm64 for Apple silicon, amd64 for Intel Macs
GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -o g-drive-cleanup-macos-arm64 .
GOOS=darwin GOARCH=amd64 go build -ldflags "-s -w" -o g-drive-cleanup-macos-amd64 .
```

`GOARCH=arm64` also builds for ARM Windows and Linux machines. On a Windows build machine, set the
variables in PowerShell first, e.g. `$env:GOOS="linux"; $env:GOARCH="amd64"`, then run `go build`.

The Linux and macOS builds are command-line tools: the same `archive|trash|restore PATH...` commands, with the
question asked in the terminal (`-y` skips it). The right-click menu is Windows-only, so `install` reports
that it is not available there. macOS blocks unsigned programs that were downloaded; remove the quarantine
flag with `xattr -d com.apple.quarantine g-drive-cleanup-macos-arm64`, or build on the Mac itself.

Users double-click `g-drive-cleanup.exe` once and answer "Yes": it copies itself to
`%LOCALAPPDATA%\Programs\g-drive-cleanup\` and adds the menu under `HKEY_CURRENT_USER`, so no admin rights are
needed. Double-clicking it again offers to remove the menu; to update, remove it and then double-click the
new exe to add it again. The menu shows for any selection, also files of mixed types, files together with
folders, and more than 15 items. On Windows 11 the entry is under "Show more
options". The exe is not signed, so SmartScreen may warn the first time it is run.

The Windows build embeds a manifest and version info from the `rsrc_windows_*.syso` files, which `go build`
picks up by itself. The manifest declares Windows 7–11 support, so Windows does not ask whether the program
"ran correctly" after it is used, and gives the dialogs the current look and high-DPI support. After changing
`winres/winres.json`, regenerate them with:

```sh
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64,arm64
```

## Running

```sh
podman compose up -d --build     # or: podman-compose up -d --build
# open http://<host>:8080
```

Without compose:

```sh
podman build -t nasbrowser -f Containerfile .
podman run -d --name nasbrowser -p 8080:8080 -v ./data:/data:ro,z nasbrowser
```

Locally without a container (Python ≥ 3.10, stdlib only):

```sh
DATA_DIR=data python3 app/server.py
```

## Features

- **Folders**: expandable tree with share of the current folder, size, item count, and the newest
  modification anywhere inside. Click a name to open it. Hovering a row highlights its ring segment.
- **Ring chart**: click a segment to open it, click the centre to go up. Tiny entries are merged into
  grey "N smaller items" segments. Folders are saturated and files are muted.
- **Colour by age**: the *Colour: Age* toggle colours every slice by the newest change anywhere
  inside it (< 1, 1–2, 2–4, 4–8, 8–10, > 10 years). A dark red slice means nothing in it has been
  touched for over 10 years. The legend shows how much space each age bucket holds. Hover an entry
  to dim the other slices.
- **File types**: space per extension. Click one to list its largest files.
- **Age**: space per year of last modification.
- **Cleanup**: largest files (filter by age, extension, or name) and *untouched folders*, the
  top-most folders with nothing modified for N years. These are the best candidates for archiving.
- Sizes are disk usage (what `du` reports). Ring depth is adjustable, and URLs are bookmarkable (`#scans=…&at=…`).
- "Copy path" for the current folder. Set `PATH_MAP` so that it copies a path colleagues recognise,
  for example `PATH_MAP=/<drive path>=\\nas\q` turns `/<drive path>/Users/x` into `\\nas\q\Users\x`.

## Configuration

| Variable     | Default  | Meaning                                              |
|--------------|----------|------------------------------------------------------|
| `DATA_DIR`   | `/data`  | Directory with ncdu exports                          |
| `PORT`       | `8080`   | Listen port                                          |
| `MAX_LOADED` | `0`      | Cap on parsed scans in memory (LRU), 0 = all         |
| `PRELOAD`    | `1`      | Parse the scans at startup                           |
| `PATH_MAP`   | *(none)* | `from=to[;from=to…]` display rewrite for copied paths |

## Memory and speed

The server streams the JSON and packs every entry into flat arrays.
A real-world scan of 120k entries parses in 0.4 s. A synthetic 1M-entry scan (89 MB JSON) took 2 s and
~100 MB of RAM. Split very large shares into several scans, for example one per user
directory. All scans are shown by default, so the host needs RAM for all of them together.
