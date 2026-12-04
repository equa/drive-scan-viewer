"""Dry-run of the per-folder 'prune' rule on inv.tsv (from find -printf '%y\t%s\t%TY-%Tm-%Td\t%p\n').

Rule, per folder (files directly in it) and per variant (<variant>_<build>.<suffix>):
keep the newest KEEP, the newest per calendar month for the last MONTHLY months (0 = off,
-1 = forever), the newest per year forever. Sorted by mtime, then build number.
Names that do not match the pattern are skipped (never trashed).

python3 -I simulate_prune.py inv.tsv [KEEP MONTHLY]        per-top-folder summary
python3 -I simulate_prune.py inv.tsv grid                    totals for several settings
"""
import re, sys, datetime as dt
from collections import defaultdict

TODAY = dt.date(2026, 12, 3)          # inventory date
PAT = re.compile(r'^(?P<variant>.+)_(?P<build>\d+)\.msi$', re.I)

folders = defaultdict(list)           # dir -> [(variant, build, date, size)]
skipped = defaultdict(lambda: [0, 0])
total = 0
for line in open(sys.argv[1], encoding='utf-8', errors='replace'):
    t, size, date, path = line.rstrip('\n').split('\t', 3)
    if t != 'f' or not path.lower().endswith('.msi'):
        continue
    d, name = path.rsplit('/', 1)
    total += int(size)
    m = PAT.match(name)
    if not m:
        skipped[d][0] += 1; skipped[d][1] += int(size)
        continue
    folders[d].append((m['variant'], int(m['build']), dt.date.fromisoformat(date), int(size)))

def month_index(d): return d.year * 12 + d.month - 1

def trashed(files, keep, monthly):
    """files of one variant -> list of trashed entries"""
    files = sorted(files, key=lambda f: (f[2], f[1]), reverse=True)    # newest first
    kept, years, months = set(), set(), set()
    now = month_index(TODAY)
    for i, f in enumerate(files):
        d = f[2]
        k = i < keep or (TODAY - d).days < 1
        if d.year not in years:
            years.add(d.year); k = True
        mi = month_index(d)
        if (monthly < 0 or now - mi < monthly) and mi not in months:
            months.add(mi); k = True
        if k: kept.add(i)
    kept.add(0)   # never the newest
    return [f for i, f in enumerate(files) if i not in kept]

def run(keep, monthly):
    per_top = defaultdict(lambda: [0, 0, 0])   # top -> [size, trash size, trash files]
    for d, files in folders.items():
        parts = d.split('/')
        top = '/'.join(parts[1:3]) if len(parts) > 2 else parts[1] if len(parts) > 1 else '.'
        byv = defaultdict(list)
        for f in files: byv[f[0]].append(f)
        for fl in byv.values():
            for f in fl: per_top[top][0] += f[3]
            for f in trashed(fl, keep, monthly):
                per_top[top][1] += f[3]; per_top[top][2] += 1
    return per_top

G = 1e12
if len(sys.argv) > 2 and sys.argv[2] == 'grid':
    print(f'msi total {total/G:.2f} TB; unrecognised names: {sum(n for n,_ in skipped.values())} files, '
          f'{sum(s for _,s in skipped.values())/G:.3f} TB in {len(skipped)} folders')
    for keep in (3, 7, 10):
        for monthly in (0, 6, 12, 24, -1):
            r = run(keep, monthly)
            ts = sum(v[1] for v in r.values()); n = sum(v[2] for v in r.values())
            print(f'keep {keep:2d}  monthly {("forever" if monthly < 0 else monthly):>7}:  trash {ts/G:5.2f} TB  {n:6d} files')
else:
    keep, monthly = (int(sys.argv[2]), int(sys.argv[3])) if len(sys.argv) > 3 else (7, 12)
    r = run(keep, monthly); S = [0, 0]
    print(f'keep {keep}, monthly {monthly}')
    for top, (s, ts, n) in sorted(r.items(), key=lambda x: -x[1][1]):
        if ts or s > 50e9:
            print(f'{s/1e9:8.1f} GB -> trash {ts/1e9:8.1f} GB ({n:6d} files)  {top}')
        S[0] += s; S[1] += ts
    print(f'{S[0]/1e9:8.1f} GB -> trash {S[1]/1e9:8.1f} GB  TOTAL')
    print('\nfolders with unrecognised .msi names (top 15 by size):')
    for d, (n, s) in sorted(skipped.items(), key=lambda x: -x[1][1])[:15]:
        print(f'{s/1e9:8.1f} GB {n:5d} files  {d}')
