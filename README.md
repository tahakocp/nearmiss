# nearmiss

![Starlink screened against itself for the next 6 hours, in the browser](docs/demo.png)

Screen every tracked satellite against every other one for close approaches, in under two minutes on an 8-core machine or right in your browser, with the screening checked against brute force and against CelesTrak's SOCRATES.

**Try it:** https://tahakocp.github.io/nearmiss/ (pulls current elements from CelesTrak, runs in a Web Worker, no server).

```
go install github.com/tahakocp/nearmiss/cmd/nearmiss@latest
curl -o active.csv 'https://celestrak.org/NORAD/elements/gp.php?GROUP=active&FORMAT=csv'
nearmiss active.csv > approaches.csv
```

or grab a binary from [Releases](https://github.com/tahakocp/nearmiss/releases). Output is CSV in the same column naming as SOCRATES, closest first.

## Numbers

All on an 8 vCPU Xeon VM, elements from CelesTrak on 2026-12-12, start 2026-12-13 00:00 UTC.

| run | objects | span | time | approaches under 5 km |
|---|---|---|---|---|
| CLI, 8 goroutines | 17,662 (all active + three debris clouds + last 30 days) | 7 days | 107.6 s | 741,523 |
| CLI, 8 goroutines | 16,963 (active) | 6 h | 4.6 s | 10,295 |
| browser, 1 thread (headless Chrome) | 11,156 (Starlink) | 6 h | 21.2 s | 6,803 |

The 7-day run makes 92 million SGP4 calls and places objects on the grid 1.07 billion times; 3.9 million pair-steps survive the grid test and 0.85 million minima get refined.

## Is it right?

Three separate checks, all in this repo:

1. **Propagator.** The SGP4/SDP4 code is a trimmed copy of [go-satellite](https://github.com/joshuaferrara/go-satellite) with one real fix (upstream rounds the epoch to whole seconds, which moves a LEO object by up to 7 km along track) and one concurrency fix (the record holds deep-space integrator state, so sharing it across goroutines gave wrong positions and runaway loops). Against [python-sgp4](https://github.com/brandon-rhodes/python-sgp4) 2.27, which wraps Vallado's C++, over 240 near-earth and 60 deep-space objects at five times out to 7 days: worst position difference 0.27 m, worst velocity difference 0.31 mm/s (`TestSGP4MatchesVallado`).
2. **Screening completeness.** `TestScreenMatchesBruteForce` samples every pair every second with direct SGP4 and polishes every sampled minimum. On 800 busy objects over 6 hours brute force finds 633 approaches under 5 km in 35 s; the screen finds the same 633 (same pair, range within 1 m) in 0.2 s and nothing else. CI runs a 300-object, 2-hour version on every push; `NEARMISS_BRUTE_N=800 NEARMISS_BRUTE_HOURS=6 go test -run Brute` runs the big one.
3. **SOCRATES.** [SOCRATES](https://celestrak.org/SOCRATES/) lists each object's element age, so you can pick out the events it computed from exactly the element sets we used. On those 781 events nearmiss found 769 (98.5%). TCA agrees to 0.015 s median (0.58 s worst), range to 11 m worst. Of the 12 it did not report, 4 are formation flyers drifting at 1 m/s (PIESAT-1, TIANHUI 5) where SOCRATES reports more minima per orbit than we do, and 8 are on three pairs where python-sgp4 run on the same elements also puts the objects 11 to 25 km apart at SOCRATES's TCA, so SOCRATES must have had other data for them. `scripts/compare_socrates.py` reproduces this.

Across all 52,152 SOCRATES events where we had both objects, only 22% show up. That is not the screen missing things: our elements are about a day newer than the ones SOCRATES used, and SOCRATES uses operator ephemerides for many constellations. When two element sets for the same objects disagree, the predicted 5 km approaches mostly don't overlap. The TCA difference on the ones that do match is still 0.2 s median.

That last point is the main limitation of any screening from public GP elements. A day after epoch, SGP4 with GP elements is typically off by around a kilometre in LEO, more for objects that manoeuvre or sit low in the atmosphere. 741,523 "approaches under 5 km" in a week mostly means 5 km is below the noise floor of the inputs. Starlink-on-Starlink pairs are 87% of them, and SpaceX screens with its own ephemerides. Use this to explore, to find what is worth a closer look, or as the fast first stage of a pipeline that then works with covariance and better orbits. Not to decide on a manoeuvre.

## How it works

1. **Knots.** For every object, SGP4 state (position and velocity) every 120 s. Work is split into one-hour chunks, one goroutine per chunk.
2. **Interpolation.** Between knots, positions and velocities come from cubic Hermite interpolation. In LEO that is within a few metres at 120 s spacing and costs about 20 multiplications instead of an SGP4 call.
3. **Grid.** Every 10 s, objects go into a uniform grid whose cell is the threshold plus how far two objects can close in half a step (2 x max speed x 5 s, about 105 km). Keys are packed `x<<42 | y<<21 | z`, sorted, so the three z-neighbours of a column are one contiguous key range; walking the sorted keys, each of the nine column pointers only moves forward. No hash map.
4. **Straight-line test.** A pair in neighbouring cells becomes a candidate only if the closest approach of their straight-line motion within plus or minus half a step, plus a bound for orbital curvature and interpolation error (0.3 km), is under the threshold. This cuts candidates about 7x compared with a plain distance check.
5. **Refine.** Candidates for a pair that come in consecutive steps form a run. A sampled minimum counts if it is the lowest within an eighth of an orbit either side, so docked or formation-flying pairs give one or two events per orbit instead of one per wiggle. Each is polished by golden-section search on direct SGP4 range to 0.1 ms, widening the bracket for slow pairs whose minimum sits outside it.
6. Objects published with the identical element set (modules of a docked stack) are never paired.

The screening core is about 580 lines of Go with no dependencies. The browser build is the same code compiled with `GOOS=js GOARCH=wasm` (4.7 MB, single thread).

## Next to what exists

| project | what it does | difference |
|---|---|---|
| [CelesTrak SOCRATES](https://celestrak.org/SOCRATES/) | the reference public conjunction list, twice daily | a service, not code you can run on your own elements, start time or threshold |
| [ncdrone/orbveil](https://github.com/ncdrone/orbveil) | Python screening engine | no published recall against brute force or SOCRATES |
| [decotoj/Conjunction-Assessment](https://github.com/decotoj/Conjunction-Assessment) | all-vs-all demo in Python | demo scale |
| [nasa/CARA_Analysis_Tools](https://github.com/nasa/CARA_Analysis_Tools) | probability of collision from CDMs (MATLAB) | starts where screening ends; complementary |
| [satellite.js](https://github.com/shashwatak/satellite-js), [keeptrack.space](https://github.com/thkruz/keeptrack.space) | SGP4 in JS, 3D visualisation | propagation and display, not all-pairs screening |

I could not find another open screener that runs the full catalogue in the browser or that publishes its recall against SOCRATES with matched element sets.

Space is getting crowded fast; this sits under the "abundant space access" theme in Y Combinator's requests for startups, as a small piece of public infrastructure for it.

## CLI

```
nearmiss [flags] elements.csv [more.csv ...] > events.csv
  -days 7        span
  -km 5          report approaches closer than this
  -start ...     RFC 3339 UTC, default now
  -step 10       grid step in seconds
  -j 0           goroutines, default all CPUs
```

Input is GP/OMM CSV as served by CelesTrak (`FORMAT=csv`) or Space-Track; several files are merged, keeping the newest element set per catalogue number. Six-digit catalogue numbers work (no TLE columns involved).

## As a library

```go
objs, _, err := nearmiss.ReadCSV(f)
events, stats := nearmiss.Screen(objs, nearmiss.Options{Start: t0, Span: 24 * time.Hour, Threshold: 5})
for _, e := range events {
	fmt.Println(objs[e.A].Name, objs[e.B].Name, e.TCA, e.Range, e.Speed)
}
```

## Limits

- No covariance, no probability of collision. Range and relative speed only.
- GP elements and SGP4 only; no SP ephemerides or operator data yet.
- The 0.3 km curvature margin assumes Earth orbit; very eccentric orbits at perigee (faster than about 10.5 km/s) widen the grid automatically but the margin is not re-derived for them.
- The browser build is single-threaded. All active satellites for 24 hours should take around 4 to 5 minutes there (estimated from native single-thread speed, not measured).
- TCA of formation flyers moving at about 1 m/s relative to each other is only defined to a minute or so; their range is still right.

## License

MIT. `internal/sgp4` keeps go-satellite's BSD-2-Clause notice.
