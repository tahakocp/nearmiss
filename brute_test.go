package nearmiss

import (
	"math"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// bruteForce samples every pair every second with direct SGP4 and polishes
// each sampled minimum. At 15 km/s two objects move 7.5 km in half a second,
// so any approach under thr shows up as a sampled minimum under thr+8.
func bruteForce(objs []Object, opt Options) []Event {
	n := int(opt.Span.Seconds()) + 1
	pos := make([][][3]float64, len(objs))
	for i := range objs {
		pos[i] = make([][3]float64, n)
		for k := 0; k < n; k++ {
			r, _, ok := objs[i].State(opt.Start.Add(time.Duration(k) * time.Second))
			if !ok {
				r = [3]float64{math.NaN(), 0, 0}
			}
			pos[i][k] = r
		}
	}
	var ev []Event
	fine := opt
	fine.Step = 1
	for i := range objs {
		for j := i + 1; j < len(objs); j++ {
			if objs[i].elemID == objs[j].elemID {
				continue
			}
			prev, cur := math.Inf(1), dist(pos[i][0], pos[j][0])
			for k := 1; k < n; k++ {
				next := dist(pos[i][k], pos[j][k])
				if cur <= prev && cur < next && cur < opt.Threshold+8 {
					if e, ok := polish(objs, fine, i, j, float64(k-1), 1); ok && e.Range <= opt.Threshold && inSpan(opt, e.TCA) {
						ev = appendDistinct(ev, []Event{e})
					}
				}
				prev, cur = cur, next
			}
		}
	}
	return ev
}

// busy.csv: 500 objects that had the most approaches on 2026-12-13 00-02 UTC in a
// full-catalog run, plus 300 random ones, so a small sample still has events.
func sampleCatalog(t *testing.T, n int, seed int64) []Object {
	f, err := os.Open("testdata/busy.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	objs, _, err := ReadCSV(f)
	if err != nil {
		t.Fatal(err)
	}
	if n < len(objs) {
		r := rand.New(rand.NewSource(seed))
		r.Shuffle(len(objs), func(a, b int) { objs[a], objs[b] = objs[b], objs[a] })
		objs = objs[:n]
	}
	return objs
}

func TestScreenMatchesBruteForce(t *testing.T) {
	n, hours := 300, 2.0
	if s := os.Getenv("NEARMISS_BRUTE_N"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	if s := os.Getenv("NEARMISS_BRUTE_HOURS"); s != "" {
		hours, _ = strconv.ParseFloat(s, 64)
	}
	objs := sampleCatalog(t, n, 1)
	opt := Options{Start: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), Span: time.Duration(hours * float64(time.Hour)), Threshold: 5}
	t0 := time.Now()
	want := bruteForce(objs, opt)
	tb := time.Since(t0)
	got, st := Screen(objs, opt)
	key := func(e Event) [2]int { return [2]int{e.A, e.B} }
	found := 0
	for _, w := range want {
		i := slices.IndexFunc(got, func(g Event) bool {
			// Formation flyers (2 m/s relative) have a minimum so flat that TCA is only
			// defined to a minute or two; the range must still agree to 1 m.
			tol := math.Max(1, math.Min(300, 0.2/math.Max(w.Speed, 1e-6)))
			return key(g) == key(w) && math.Abs(g.TCA.Sub(w.TCA).Seconds()) < tol && math.Abs(g.Range-w.Range) < 1e-3
		})
		if i >= 0 {
			found++
		} else {
			t.Errorf("missed %d-%d at %s, %.3f km", objs[w.A].CatNum, objs[w.B].CatNum, w.TCA.Format(time.TimeOnly), w.Range)
			for _, g := range got {
				if key(g) == key(w) {
					t.Logf("  screen has %s, %.4f km", g.TCA.Format(time.TimeOnly), g.Range)
				}
			}
		}
	}
	for _, g := range got {
		if !slices.ContainsFunc(want, func(w Event) bool { return key(g) == key(w) && math.Abs(g.TCA.Sub(w.TCA).Seconds()) < 120 }) {
			t.Logf("extra %d-%d at %s, %.3f km, %.3f km/s", objs[g.A].CatNum, objs[g.B].CatNum, g.TCA.Format(time.TimeOnly), g.Range, g.Speed)
		}
	}
	t.Logf("%d objects, %.1f h: brute force %d events in %v, screen found %d of them (%d total) in %v",
		len(objs), hours, len(want), tb.Round(time.Millisecond), found, len(got), st.Elapsed.Round(time.Millisecond))
	if len(want) == 0 {
		t.Fatal("sample has no events; test proves nothing")
	}
}
