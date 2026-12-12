//go:build js && wasm

// The browser build: exposes nearmissScreen(csv, startISO, hours, km, progress)
// to JavaScript and returns the events as a JSON string.
package main

import (
	"encoding/json"
	"math"
	"strings"
	"syscall/js"
	"time"

	"github.com/tahakocp/nearmiss"
)

type row struct {
	A, B         int
	NameA, NameB string
	TCA          string
	Km, Kms      float64
	AltKm        float64
}

func screen(this js.Value, args []js.Value) any {
	objs, skipped, err := nearmiss.ReadCSV(strings.NewReader(args[0].String()))
	if err != nil {
		return js.ValueOf(`{"error":` + quote(err.Error()) + `}`)
	}
	start, err := time.Parse(time.RFC3339, args[1].String())
	if err != nil {
		return js.ValueOf(`{"error":` + quote(err.Error()) + `}`)
	}
	opt := nearmiss.Options{
		Start: start, Span: time.Duration(args[2].Float() * float64(time.Hour)),
		Threshold: args[3].Float(), Workers: 1,
	}
	if len(args) > 4 && args[4].Type() == js.TypeFunction {
		cb := args[4]
		opt.Progress = func(f float64) { cb.Invoke(f) }
	}
	ev, st := nearmiss.Screen(objs, opt)
	rows := make([]row, 0, len(ev))
	for _, e := range ev {
		a, b := objs[e.A], objs[e.B]
		r, _, _ := a.State(e.TCA)
		rows = append(rows, row{a.CatNum, b.CatNum, a.Name, b.Name, e.TCA.UTC().Format("2006-01-02 15:04:05.000"),
			e.Range, e.Speed, norm(r) - 6378.135})
	}
	out, _ := json.Marshal(map[string]any{
		"objects": st.Objects, "skipped": skipped, "events": rows,
		"ms": st.Elapsed.Milliseconds(), "sgp4": st.SGP4Calls, "candidates": st.Candidates,
	})
	return js.ValueOf(string(out))
}

func norm(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

func main() {
	js.Global().Set("nearmissScreen", js.FuncOf(screen))
	select {}
}
