package nearmiss

import (
	"cmp"
	"math"
	"slices"
	"sync"
	"time"
)

// refine turns grid candidates into events. Each run of consecutive steps for
// one pair is a window; the sampled range minima in it are thinned to at most
// one per half orbit (co-located or docked objects otherwise dip every few
// steps), then each kept minimum is polished with direct SGP4 calls.
func refine(objs []Object, opt Options, cs []cand) ([]Event, int) {
	slices.SortFunc(cs, func(a, b cand) int {
		if a.i != b.i {
			return int(a.i - b.i)
		}
		if a.j != b.j {
			return int(a.j - b.j)
		}
		return int(a.k - b.k)
	})
	type job struct{ lo, hi int }
	var runs []job
	for lo := 0; lo < len(cs); {
		hi := lo + 1
		for hi < len(cs) && cs[hi].i == cs[lo].i && cs[hi].j == cs[lo].j && cs[hi].k == cs[hi-1].k+1 {
			hi++
		}
		runs = append(runs, job{lo, hi})
		lo = hi
	}
	results := make([][]Event, len(runs))
	counts := make([]int, len(runs))
	var wg sync.WaitGroup
	next := make(chan int, 64)
	for w := 0; w < opt.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range next {
				results[r], counts[r] = refineRun(objs, opt, cs[runs[r].lo:runs[r].hi])
			}
		}()
	}
	for r := range runs {
		next <- r
	}
	close(next)
	wg.Wait()
	var ev []Event
	refined := 0
	for r := range runs {
		ev = append(ev, results[r]...)
		refined += counts[r]
	}
	slices.SortFunc(ev, func(a, b Event) int {
		if a.Range < b.Range {
			return -1
		} else if a.Range > b.Range {
			return 1
		}
		return a.TCA.Compare(b.TCA)
	})
	return ev, refined
}

func refineRun(objs []Object, opt Options, run []cand) ([]Event, int) {
	var mins []cand
	for q := range run {
		if q > 0 && run[q-1].d < run[q].d {
			continue
		}
		if q+1 < len(run) && run[q+1].d <= run[q].d {
			continue
		}
		mins = append(mins, run[q])
	}
	if len(mins) > 1 {
		i, j := run[0].i, run[0].j
		gap := int32(math.Min(objs[i].Period, objs[j].Period) / 2 / opt.Step)
		slices.SortStableFunc(mins, func(a, b cand) int { return cmp.Compare(a.d, b.d) })
		kept := mins[:0:0]
	outer:
		for _, m := range mins {
			for _, k := range kept {
				if m.k-k.k < gap && k.k-m.k < gap {
					continue outer
				}
			}
			kept = append(kept, m)
		}
		mins = kept
	}
	var out []Event
	for _, m := range mins {
		e, ok := polish(objs, opt, int(m.i), int(m.j), float64(m.k)*opt.Step)
		if ok && e.Range <= opt.Threshold {
			out = append(out, e)
		}
	}
	return appendDistinct(nil, out), len(mins)
}

// appendDistinct drops a minimum that lands within a minute of one already
// found for the same pair (two sampled dips converging on one TCA).
func appendDistinct(ev, add []Event) []Event {
	start := len(ev)
next:
	for _, e := range add {
		for q := start; q < len(ev); q++ {
			if d := e.TCA.Sub(ev[q].TCA); d > -time.Minute && d < time.Minute {
				if e.Range < ev[q].Range {
					ev[q] = e
				}
				continue next
			}
		}
		ev = append(ev, e)
	}
	return ev
}

func polish(objs []Object, opt Options, i, j int, sec float64) (Event, bool) {
	rng := func(s float64) (float64, bool) {
		t := opt.Start.Add(time.Duration(s * float64(time.Second)))
		a, _, ok1 := objs[i].State(t)
		b, _, ok2 := objs[j].State(t)
		return dist(a, b), ok1 && ok2
	}
	const g = 0.6180339887498949
	a, b := sec-opt.Step, sec+opt.Step
	c, d := b-g*(b-a), a+g*(b-a)
	fc, ok1 := rng(c)
	fd, ok2 := rng(d)
	if !ok1 || !ok2 {
		return Event{}, false
	}
	for b-a > 1e-4 { // 0.1 ms: ~1.5 m of relative motion at 15 km/s
		if fc < fd {
			b, d, fd = d, c, fc
			c = b - g*(b-a)
			fc, _ = rng(c)
		} else {
			a, c, fc = c, d, fd
			d = a + g*(b-a)
			fd, _ = rng(d)
		}
	}
	s := (a + b) / 2
	t := opt.Start.Add(time.Duration(s * float64(time.Second)))
	ra, va, _ := objs[i].State(t)
	rb, vb, _ := objs[j].State(t)
	return Event{A: i, B: j, TCA: t, Range: dist(ra, rb), Speed: dist(va, vb)}, true
}
