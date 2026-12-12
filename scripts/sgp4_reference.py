"""Write SGP4 reference states with the python-sgp4 package (Vallado's C++
code) for a sample of a GP CSV file, so the Go propagator can be checked
against it: python scripts/sgp4_reference.py active.csv"""
import csv, random, sys
from datetime import datetime, timezone
from math import pi
from sgp4.api import Satrec, WGS72, jday

src = sys.argv[1]
rows = list(csv.DictReader(open(src)))
random.seed(7)
deep = [r for r in rows if 1440 / float(r["MEAN_MOTION"]) >= 225]
near = [r for r in rows if 1440 / float(r["MEAN_MOTION"]) < 225]
sample = random.sample(near, 240) + random.sample(deep, 60)
cols = list(rows[0].keys())
with open("testdata/sample.csv", "w", newline="") as f:
    w = csv.DictWriter(f, cols)
    w.writeheader()
    w.writerows(sample)

xpdotp = 1440 / (2 * pi)
d2r = pi / 180
with open("testdata/reference.csv", "w") as out:
    out.write("cat,minutes,x,y,z,vx,vy,vz\n")
    for r in sample:
        ep = datetime.fromisoformat(r["EPOCH"]).replace(tzinfo=timezone.utc)
        jd, fr = jday(ep.year, ep.month, ep.day, ep.hour, ep.minute, ep.second + ep.microsecond / 1e6)
        s = Satrec()
        s.sgp4init(WGS72, "i", int(r["NORAD_CAT_ID"]) % 100000, jd + fr - 2433281.5,
                   float(r["BSTAR"]), float(r["MEAN_MOTION_DOT"]) / (xpdotp * 1440),
                   float(r["MEAN_MOTION_DDOT"]) / (xpdotp * 1440 * 1440), float(r["ECCENTRICITY"]),
                   float(r["ARG_OF_PERICENTER"]) * d2r, float(r["INCLINATION"]) * d2r,
                   float(r["MEAN_ANOMALY"]) * d2r, float(r["MEAN_MOTION"]) / xpdotp,
                   float(r["RA_OF_ASC_NODE"]) * d2r)
        for m in (0.0, 361.5, 1440.0, 4321.25, 10080.0):
            e, p, v = s.sgp4_tsince(m)
            if e == 0:
                out.write("%s,%s,%.9f,%.9f,%.9f,%.12f,%.12f,%.12f\n" % (r["NORAD_CAT_ID"], m, *p, *v))
