package nearmiss

import (
	"math"
	"runtime"
	"slices"
	"sync"
	"time"
)

// Options control a screening run. Zero values get the defaults noted.
type Options struct {
	Start     time.Time
	Span      time.Duration // default 7 days
	Threshold float64       // km, default 5 (same as SOCRATES)
	Step      float64       // s between grid checks, default 10
	Knot      float64       // s between SGP4 samples that the grid interpolates, default 120
	Workers   int           // default GOMAXPROCS
	// Progress, if set, is called with the fraction of the span done.
	Progress func(float64)
}

// Event is one local minimum of the range between two objects.
type Event struct {
	A, B  int // indexes into the object slice, A < B
	TCA   time.Time
	Range float64 // km
	Speed float64 // relative speed at TCA, km/s
}

// Stats say where the time went.
type Stats struct {
	Objects    int
	SGP4Calls  int64
	GridChecks int64 // object positions placed on the grid
	Candidates int   // pair-steps that passed the grid test
	Refined    int   // local minima refined with direct SGP4
	Elapsed    time.Duration
}

type cand struct {
	i, j int32
	k    int32   // global step index
	d    float32 // interpolated range at the step
}

const (
	chunkKnots = 30
	// SGP4 orbits curve; over half a step two objects drift from straight lines
	// by at most a_rel*t^2/2 with a_rel <= 2*9.8 m/s^2 at the surface.
	aRelMax   = 0.0196 // km/s^2
	interpErr = 0.05   // km, generous bound for cubic Hermite at 120 s knots in LEO
)

// Screen finds every close approach below opt.Threshold between any two objects.
func Screen(objs []Object, opt Options) ([]Event, Stats) {
	t0 := time.Now()
	if opt.Span == 0 {
		opt.Span = 7 * 24 * time.Hour
	}
	if opt.Threshold == 0 {
		opt.Threshold = 5
	}
	if opt.Step == 0 {
		opt.Step = 10
	}
	if opt.Knot == 0 {
		opt.Knot = 120
	}
	if opt.Workers <= 0 {
		opt.Workers = runtime.GOMAXPROCS(0)
	}
	subs := int(math.Round(opt.Knot / opt.Step))
	opt.Step = opt.Knot / float64(subs)
	nKnots := int(math.Ceil(opt.Span.Seconds()/opt.Knot)) + 1
	nChunks := (nKnots - 1 + chunkKnots - 1) / chunkKnots

	jobs := make(chan int)
	var mu sync.Mutex
	var all []cand
	var st Stats
	st.Objects = len(objs)
	done := 0
	var wg sync.WaitGroup
	for w := 0; w < opt.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := newScratch(len(objs))
			for c := range jobs {
				out, calls, checks := s.chunk(objs, opt, c, nKnots, subs)
				mu.Lock()
				all = append(all, out...)
				st.SGP4Calls += calls
				st.GridChecks += checks
				done++
				if opt.Progress != nil {
					opt.Progress(float64(done) / float64(nChunks))
				}
				mu.Unlock()
			}
		}()
	}
	for c := 0; c < nChunks; c++ {
		jobs <- c
	}
	close(jobs)
	wg.Wait()
	st.Candidates = len(all)

	events, refined := refine(objs, opt, all)
	st.Refined = refined
	st.Elapsed = time.Since(t0)
	return events, st
}

type scratch struct {
	kr, kv [][3]float64 // knot states, object-major: [obj*(chunkKnots+1)+k]
	kok    []bool
	pos    [][3]float64
	vel    [][3]float64
	ok     []bool
	keys   []cellKey
}

type cellKey struct {
	key uint64
	idx int32
}

func newScratch(n int) *scratch {
	m := n * (chunkKnots + 1)
	return &scratch{
		kr: make([][3]float64, m), kv: make([][3]float64, m), kok: make([]bool, m),
		pos: make([][3]float64, n), vel: make([][3]float64, n), ok: make([]bool, n),
		keys: make([]cellKey, 0, n),
	}
}

func (s *scratch) chunk(objs []Object, opt Options, c, nKnots, subs int) (out []cand, calls, checks int64) {
	k0 := c * chunkKnots
	k1 := min(k0+chunkKnots, nKnots-1)
	nk := k1 - k0 + 1
	for i := range objs {
		for k := 0; k < nk; k++ {
			t := opt.Start.Add(time.Duration(float64(k0+k) * opt.Knot * float64(time.Second)))
			r, v, ok := objs[i].State(t)
			p := i*(chunkKnots+1) + k
			s.kr[p], s.kv[p], s.kok[p] = r, v, ok
		}
	}
	calls = int64(len(objs) * nk)
	h := opt.Knot
	for k := k0; k < k1; k++ {
		for sub := 0; sub < subs; sub++ {
			u := float64(sub) / float64(subs)
			s.interp(len(objs), k-k0, u, h)
			out = s.grid(objs, out, opt, int32(k*subs+sub))
			checks += int64(len(objs))
		}
	}
	return out, calls, checks
}

func (s *scratch) interp(n, kk int, u, h float64) {
	u2, u3 := u*u, u*u*u
	h00, h10, h01, h11 := 2*u3-3*u2+1, u3-2*u2+u, -2*u3+3*u2, u3-u2
	d00, d10, d01, d11 := 6*u2-6*u, 3*u2-4*u+1, -6*u2+6*u, 3*u2-2*u
	for i := 0; i < n; i++ {
		a := i*(chunkKnots+1) + kk
		b := a + 1
		if !s.kok[a] || !s.kok[b] {
			s.ok[i] = false
			continue
		}
		s.ok[i] = true
		for x := 0; x < 3; x++ {
			p0, p1, v0, v1 := s.kr[a][x], s.kr[b][x], s.kv[a][x], s.kv[b][x]
			s.pos[i][x] = h00*p0 + h10*h*v0 + h01*p1 + h11*h*v1
			s.vel[i][x] = (d00*p0+d01*p1)/h + d10*v0 + d11*v1
		}
	}
}

func (s *scratch) grid(objs []Object, out []cand, opt Options, step int32) []cand {
	vmax := 0.0
	for i := range s.pos {
		if s.ok[i] {
			vmax = math.Max(vmax, norm(s.vel[i]))
		}
	}
	half := opt.Step / 2
	extra := aRelMax*half*half/2 + interpErr
	cell := opt.Threshold + 2*vmax*half + extra
	s.keys = s.keys[:0]
	for i := range s.pos {
		if s.ok[i] {
			s.keys = append(s.keys, cellKey{keyOf(s.pos[i], cell, 0, 0, 0), int32(i)})
		}
	}
	slices.SortFunc(s.keys, func(a, b cellKey) int {
		if a.key < b.key {
			return -1
		} else if a.key > b.key {
			return 1
		}
		return int(a.idx - b.idx)
	})
	// Keys are x<<42|y<<21|z, so the three z-neighbours of a column are one
	// contiguous key range; and since we walk s.keys in order, each of the nine
	// column offsets only ever moves forward.
	var ptr [9]int
	for _, me := range s.keys {
		i := int(me.idx)
		o := 0
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				lo, hi := keyOf(s.pos[i], cell, dx, dy, -1), keyOf(s.pos[i], cell, dx, dy, 1)
				p := ptr[o]
				for p < len(s.keys) && s.keys[p].key < lo {
					p++
				}
				ptr[o] = p
				o++
				for q := p; q < len(s.keys) && s.keys[q].key <= hi; q++ {
					j := int(s.keys[q].idx)
					if j <= i {
						continue
					}
					var dr, dv [3]float64
					for x := 0; x < 3; x++ {
						dr[x] = s.pos[j][x] - s.pos[i][x]
						dv[x] = s.vel[j][x] - s.vel[i][x]
					}
					// closest approach on straight lines within this step's half-width
					t, vv := 0.0, dot(dv, dv)
					if vv > 0 {
						t = math.Max(-half, math.Min(half, -dot(dr, dv)/vv))
					}
					d := math.Sqrt(sq(dr[0]+dv[0]*t) + sq(dr[1]+dv[1]*t) + sq(dr[2]+dv[2]*t))
					if d < opt.Threshold+extra && objs[i].elemID != objs[j].elemID {
						out = append(out, cand{int32(i), int32(j), step, float32(norm(dr))})
					}
				}
			}
		}
	}
	return out
}

// keyOf packs the cell of p (shifted by d*) into 21 bits per axis; fine up to
// 2^20 cells, i.e. beyond GEO for any cell larger than 0.1 km.
func keyOf(p [3]float64, cell float64, dx, dy, dz int) uint64 {
	f := func(x float64, d int) uint64 {
		return uint64(int64(math.Floor(x/cell))+int64(d)+1<<20) & (1<<21 - 1)
	}
	return f(p[0], dx)<<42 | f(p[1], dy)<<21 | f(p[2], dz)
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func norm(v [3]float64) float64   { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }
func dist(a, b [3]float64) float64 {
	return math.Sqrt(sq(a[0]-b[0]) + sq(a[1]-b[1]) + sq(a[2]-b[2]))
}
func sq(x float64) float64 { return x * x }
