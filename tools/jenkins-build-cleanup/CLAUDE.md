# Jenkins build cleanup on the G-drive (latestBuild)

Goal: free ~10 TB of Jenkins build output on the shared "g-drive" (Windows `G:`), safely:
move to the share's trash folder (keeping the path), wait, then empty the trash on the NAS host.
Status: see "Status (latest first)" below.

## Context
- Share mounted read-only at `/home/dev/latestBuild` (= `G:\Utveckling\latestBuild`). Mount may go stale; remount before continuing.
- Colleague's retention principle: `/work/equa-builds-cleanup.txt`.
- Existing move/restore tool: `/work/g-drive-cleanup` (Go). `putAway()` in `cleanup.go` moves into
  `0_TRASH___` (THREE underscores, user wrote two; verify on the share) at the drive top, keeping the
  relative path, logs to `cleanup.log`, and `restore` undoes it. It takes paths only as CLI args, so it
  cannot handle ~38k files as is.

## Files here
- `inv.tsv`: full inventory from `find . -printf '%y\t%s\t%TY-%Tm-%Td\t%p\n'` (paths relative to latestBuild, scan took ~5 min)
- `simulate.py`: the fixed retention rule, run as a dry-run simulation. `python3 -I simulate.py inv.tsv` prints a summary; add any 2nd arg to list the files to trash.
- `trash.txt`: simulated list of files to trash (38,725 files)

## Findings
- 11.4 TB total: IGNORE_Old_stuff/ignore_newBuildComputer 4.4 TB (old server, 2024-07..2025-07),
  trunk 3.7 TB (ESBO/All 2.1 TB), releases/IDA_ICE_52 1.9 TB, newBuildComputer/branches 1.1 TB,
  branches 0.17 TB, artifacts* ~25 GB of small dll/pyc files (ignore them).
- Installers are named `<variant>_<build>.msi`; mtime follows build number (reliable). Builds live in nested
  leaf folders (trunk/ICE/Hasp, trunk/ESBO/All, branches/<person>/<branch>/...). One build has
  ~30 variants in ESBO/All.
- Growth is ~174 GB/month at present.
- `WindowsSandbox/LatestBuild.cmd` installs the newest .msi by date, so keeping the newest builds is enough.

## Bugs in the colleague's pseudocode (fixed in simulate.py)
1. Line 37 appends month to weeksKept.
2. Month/week keys lack the year (Dec 2025 collides with Dec 2026). Use (year, month) and ISO (year, week).
3. The comment says "oldest per year", but iterating newest→oldest keeps the newest. Keep the newest.
4. A kept build should fill all its year/month/week buckets (the `continue` statements keep extra builds).
5. Recurse into all leaf folders, not one level of `branches`.
6. Select by build number per folder, so a build stays complete, plus keep each variant's newest 3.
7. Strip the extension before `_\d+`.

## Simulated rule
Keep the newest 3 builds, all builds ≤7 days old, the newest build per ISO week for 90 days, per month for 365 days, and per year forever.
Result: ≈10.2 TB to trash (IGNORE 4.1, trunk 3.5, IDA_ICE_52 1.6, newBuildComputer 0.9 TB).

## Decisions 2026-12-04
- No pin list for releases: shipped builds are stored elsewhere.
- IGNORE_Old_stuff is in scope (the name means only SOME people should ignore it).
- Jenkins retention: agreed, do it.
- Tool: simple, manual, one folder at a time (builds are spread out and misnamed). Spec from the user:
  same TRASH mechanism as g-drive-cleanup; `--dir` (default PWD); never trash the newest file;
  `--keep 7` = keep the newest 7; one per month unless `--no-monthly`; always one per year;
  only `--suffix` (default msi).

## Status (latest first)
- User ran prune on the share and has moved at least 9 TB to 0_TRASH___ (reported 2026-12-04).
  Remaining: empty the trash on the NAS host after the grace period (check snapshots / #recycle), Jenkins retention.
- /work is mounted one level below the real repo's .git (not visible in the container); the user commits there.
  A local .git made in /work/g-drive-cleanup by mistake on 2026-12-04 is being removed by the user.
  Binaries should be gitignored; build with bld.sh (needs a Go toolchain, none installed in the container).

## Status 2026-12-04
- Built `g-drive-cleanup prune` (`/work/g-drive-cleanup/prune.go` + `prune_test.go`; main.go only dispatches it,
  other behaviour unchanged; bld.sh also builds console `g-drive-cleanup-cli.exe`). Source backup from before:
  none durable (scratchpad copy only). Go is not installed in the container; a toolchain was fetched to the scratchpad.
- Rule per variant (`<variant>_<build>.<suffix>`, files directly in --dir, by mtime then build): keep --keep newest
  (min 1), mtime < 24 h, newest per month for last --monthly months (0 off, -1 forever), newest per year.
  Unrecognised names: listed in `skipped_files.txt` in the folder + `PRUNE-SKIPPED` line in `0_TRASH___/cleanup.log`.
  Preview by default; `--apply` moves (asks unless -y); `--list` shows each file with reason.
- `simulate_prune.py inv.tsv grid`: keep 7/monthly 12 -> 9.85 TB; only 9 .msi files with unrecognised names.
  Preview on the live share matched the simulation (Translator 6.0 GB, ESBO/All 1901 GB).
- --apply needs a writable path from the drive top (with 0_ARCHIVE___ and 0_TRASH___): G: on Windows, or mount
  the whole Gemensam share; the current ro mount of latestBuild can only preview. Not yet applied anywhere.

## Proposed procedure (agreed as a direction, not executed)
1. Set Jenkins retention, or schedule this rule, so the drive does not refill.
2. Team decisions still open:
   - releases: which build numbers shipped → never-delete pin list.
   - IGNORE_Old_stuff: move all of it to trash?
   - newBuildComputer: still in use?
3. Dry run → list + per-folder summary → review with the colleague and the release owner.
4. Move with path kept into `0_TRASH___` (same share, so instant renames; fail rather than copy), when Jenkins is idle; skip files modified <1 day ago.
5. Pilot on `trunk/Translator` (6 GB) first.
6. Grace period of 2–4 weeks; then empty the trash on the NAS host. Check NAS snapshots / `#recycle`, which keep the space until cleared.

## Next steps (offered, not started)
- Write the real planner (dry run → list + summary) with a pin list for shipped release builds.
- Add a "paths from file" option to g-drive-cleanup (reuse `putAway()`), or write a small standalone mover.
- Optionally publish the proposal as a page for the team.
