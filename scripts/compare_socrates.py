"""Compare a nearmiss run with CelesTrak SOCRATES.

    curl -o socrates.csv https://celestrak.org/SOCRATES/sort-minRange.csv
    nearmiss -start <start> elements.csv ... > ours.csv
    python scripts/compare_socrates.py socrates.csv ours.csv <start> elements.csv ...

SOCRATES gives each object's age (days since epoch) at TCA, so we can tell
which of its events were computed from the exact element sets we used. Only
those are a fair test of the screening; the rest mostly measure how far two
different element sets for the same objects disagree.
"""
import csv, statistics, sys
from collections import defaultdict
from datetime import datetime, timedelta

def ts(s):
    return datetime.strptime(s[:23], "%Y-%m-%d %H:%M:%S.%f")

soc_path, ours_path, start = sys.argv[1], sys.argv[2], sys.argv[3]
start = start.replace("T", " ").rstrip("Z")
epoch = {}
for path in sys.argv[4:]:
    for r in csv.DictReader(open(path)):
        e = datetime.fromisoformat(r["EPOCH"].rstrip("Z"))
        if r["NORAD_CAT_ID"] not in epoch or e > epoch[r["NORAD_CAT_ID"]]:
            epoch[r["NORAD_CAT_ID"]] = e

ours = defaultdict(list)
for o in csv.DictReader(open(ours_path)):
    ours[frozenset((o["NORAD_CAT_ID_1"], o["NORAD_CAT_ID_2"]))].append(o)

soc = [r for r in csv.DictReader(open(soc_path)) if r["TCA"] and r["TCA"] >= start]
both, same = [], []
for r in soc:
    ids = [(r["NORAD_CAT_ID_1"], r["DSE_1"]), (r["NORAD_CAT_ID_2"], r["DSE_2"])]
    if not all(i in epoch for i, _ in ids):
        continue
    both.append(r)
    # DSE has three decimals (86 s), so allow a minute either way
    if all(abs((epoch[i] - (ts(r["TCA"]) - timedelta(days=float(d)))).total_seconds()) < 60 for i, d in ids):
        same.append(r)

def score(events, label):
    hit, dt, dr, slow, fast = 0, [], [], 0, []
    for r in events:
        c = [o for o in ours[frozenset((r["NORAD_CAT_ID_1"], r["NORAD_CAT_ID_2"]))]
             if abs((ts(o["TCA"]) - ts(r["TCA"])).total_seconds()) < 300]
        if not c:
            if float(r["TCA_RELATIVE_SPEED"]) < 0.01:
                slow += 1
            else:
                fast.append(r)
            continue
        o = min(c, key=lambda o: abs((ts(o["TCA"]) - ts(r["TCA"])).total_seconds()))
        hit += 1
        dt.append(abs((ts(o["TCA"]) - ts(r["TCA"])).total_seconds()))
        dr.append(abs(float(o["TCA_RANGE"]) - float(r["TCA_RANGE"])))
    print(f"{label}: {hit} of {len(events)} found ({100 * hit / max(1, len(events)):.1f}%)")
    if dt:
        dt.sort(); dr.sort()
        p95 = lambda v: v[int(0.95 * (len(v) - 1))]
        print(f"  |TCA difference| s: median {statistics.median(dt):.3f}, p95 {p95(dt):.3f}, max {dt[-1]:.3f}")
        print(f"  |range difference| km: median {statistics.median(dr):.4f}, p95 {p95(dr):.4f}, max {dr[-1]:.4f}")
    print(f"  not found: {slow} slower than 10 m/s, {len(fast)} faster")
    return fast

print(f"SOCRATES events from {start}: {len(soc)}; both objects in our elements: {len(both)}")
fast = score(same, "same element sets as SOCRATES")
for r in fast:
    print("   ", r["NORAD_CAT_ID_1"], r["NORAD_CAT_ID_2"], r["TCA"], r["TCA_RANGE"], "km", r["TCA_RELATIVE_SPEED"], "km/s")
score(both, "all events with both objects present")
