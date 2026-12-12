package nearmiss

import (
	"encoding/csv"
	"math"
	"os"
	"strconv"
	"testing"
	"time"
)

// reference.csv comes from python-sgp4 (scripts/sgp4_reference.py): 240 near-earth
// and 60 deep-space objects, five times each.
func TestSGP4MatchesVallado(t *testing.T) {
	f, err := os.Open("testdata/sample.csv")
	if err != nil {
		t.Fatal(err)
	}
	objs, skipped, err := ReadCSV(f)
	f.Close()
	if err != nil || skipped != 0 {
		t.Fatalf("read: %v, skipped %d", err, skipped)
	}
	by := map[int]*Object{}
	for i := range objs {
		by[objs[i].CatNum] = &objs[i]
	}
	rf, _ := os.Open("testdata/reference.csv")
	rows, _ := csv.NewReader(rf).ReadAll()
	rf.Close()
	var worstR, worstV float64
	for _, row := range rows[1:] {
		cat, _ := strconv.Atoi(row[0])
		min, _ := strconv.ParseFloat(row[1], 64)
		var want [6]float64
		for k := range want {
			want[k], _ = strconv.ParseFloat(row[2+k], 64)
		}
		o := by[cat]
		at := o.Epoch.Add(time.Duration(min * float64(time.Minute)))
		r, v, ok := o.State(at)
		if !ok {
			t.Fatalf("%d at %v min: propagation error", cat, min)
		}
		dr := math.Sqrt(sq(r[0]-want[0]) + sq(r[1]-want[1]) + sq(r[2]-want[2]))
		dv := math.Sqrt(sq(v[0]-want[3]) + sq(v[1]-want[4]) + sq(v[2]-want[5]))
		worstR = math.Max(worstR, dr)
		worstV = math.Max(worstV, dv)
	}
	t.Logf("%d states, worst position error %.3g km, velocity %.3g km/s", len(rows)-1, worstR, worstV)
	if worstR > 1e-3 || worstV > 1e-6 {
		t.Fatalf("too far from python-sgp4: %.3g km / %.3g km/s", worstR, worstV)
	}
}

func sq(x float64) float64 { return x * x }
