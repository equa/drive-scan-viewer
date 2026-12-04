"""Dry-run simulation of the retention rule on the inventory (inv.tsv from find -printf)."""
import re, sys, datetime as dt
from collections import defaultdict

TODAY = dt.date(2026, 12, 3)
PAT = re.compile(r'^(?P<variant>.+)_(?P<build>\d{4,6})\.(?P<ext>msi|exe|zip)$', re.I)

def scope_of(path):
    p = path.split('/')[1:]
    if p[0] == 'artifacts' or (len(p) > 1 and p[1] in ('artifacts',)) or 'artifacts' in p[:3]:
        return None
    for top in ('trunk', 'branches', 'releases', 'newBuildComputer', 'IGNORE_Old_stuff'):
        if p[0] == top:
            return top
    return None

folders = defaultdict(list)   # dir -> [(variant, build, date, size, path)]
for line in open(sys.argv[1], encoding='utf-8', errors='replace'):
    t, size, date, path = line.rstrip('\n').split('\t', 3)
    if t != 'f' or scope_of(path) is None:
        continue
    d, name = path.rsplit('/', 1)
    m = PAT.match(name)
    if not m:
        continue
    folders[d].append((m['variant'], int(m['build']), dt.date.fromisoformat(date), int(size), path))

def keep_builds(builds):
    """builds: {build: date}. Newest build in each bucket wins."""
    keep = set()
    order = sorted(builds, reverse=True)           # newest first
    keep.update(order[:3])
    seen = set()
    for b in order:
        d = builds[b]; age = (TODAY - d).days
        buckets = [('y', d.year)]
        if age < 365: buckets.append(('m', d.year, d.month))
        if age < 91:  buckets.append(('w',) + tuple(d.isocalendar()[:2]))
        if age <= 7:  keep.add(b)
        new = [k for k in buckets if k not in seen]
        if new:
            keep.add(b)
        seen.update(buckets)                       # a kept build fills all its buckets
    return keep

tot = defaultdict(lambda: [0, 0, 0, 0])   # scope -> [size, trash size, files, trash files]
for d, files in folders.items():
    builds = {}
    for v, b, date, s, p in files:
        builds[b] = max(builds.get(b, date), date)
    keep = keep_builds(builds)
    per_variant = defaultdict(list)
    for f in files:
        per_variant[f[0]].append(f[1])
    for v, bl in per_variant.items():          # every variant keeps its own newest 3 too
        keep.update(sorted(bl)[-3:])
    sc = d.split('/')[1] + ('/' + d.split('/')[2] if d.split('/')[1] in ('branches', 'releases', 'newBuildComputer') else '')
    for v, b, date, s, p in files:
        t = tot[sc]; t[0] += s; t[2] += 1
        if b not in keep:
            t[1] += s; t[3] += 1
            if len(sys.argv) > 2: print(p)

if len(sys.argv) <= 2:
    g = 1e9; S = [0, 0]
    for sc, (s, ts, n, tn) in sorted(tot.items(), key=lambda x: -x[1][1]):
        print(f'{s/g:8.1f} GB  -> trash {ts/g:8.1f} GB ({tn:6d}/{n:6d} files)  {sc}')
        S[0] += s; S[1] += ts
    print(f'{S[0]/g:8.1f} GB  -> trash {S[1]/g:8.1f} GB  TOTAL')
