// Command nearmiss screens GP element sets (CelesTrak/Space-Track CSV) for
// close approaches and prints them as CSV, closest first.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/tahakocp/nearmiss"
)

func main() {
	days := flag.Float64("days", 7, "screening span in days")
	km := flag.Float64("km", 5, "report approaches closer than this (km)")
	step := flag.Float64("step", 10, "grid step in seconds")
	start := flag.String("start", "", "start time, RFC 3339 UTC (default: now)")
	workers := flag.Int("j", 0, "worker goroutines (default: all CPUs)")
	quiet := flag.Bool("q", false, "no progress or summary on stderr")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: nearmiss [flags] elements.csv [more.csv ...] > events.csv\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	t0 := time.Now().UTC().Truncate(time.Second)
	if *start != "" {
		var err error
		if t0, err = time.Parse(time.RFC3339, *start); err != nil {
			fail(err)
		}
	}
	var lists [][]nearmiss.Object
	for _, p := range flag.Args() {
		f, err := os.Open(p)
		if err != nil {
			fail(err)
		}
		objs, skipped, err := nearmiss.ReadCSV(f)
		f.Close()
		if err != nil {
			fail(fmt.Errorf("%s: %w", p, err))
		}
		if skipped > 0 && !*quiet {
			fmt.Fprintf(os.Stderr, "%s: skipped %d element sets SGP4 rejects\n", p, skipped)
		}
		lists = append(lists, objs)
	}
	objs := nearmiss.Merge(lists...)
	opt := nearmiss.Options{Start: t0, Span: time.Duration(*days * 24 * float64(time.Hour)), Threshold: *km, Step: *step, Workers: *workers}
	if !*quiet {
		last := -1
		opt.Progress = func(f float64) {
			if p := int(f * 20); p != last {
				last = p
				fmt.Fprintf(os.Stderr, "\r%3d%%", p*5)
			}
		}
	}
	ev, st := nearmiss.Screen(objs, opt)
	w := csv.NewWriter(os.Stdout)
	w.Write([]string{"NORAD_CAT_ID_1", "OBJECT_NAME_1", "NORAD_CAT_ID_2", "OBJECT_NAME_2", "TCA", "TCA_RANGE", "TCA_RELATIVE_SPEED"})
	for _, e := range ev {
		a, b := objs[e.A], objs[e.B]
		w.Write([]string{strconv.Itoa(a.CatNum), a.Name, strconv.Itoa(b.CatNum), b.Name,
			e.TCA.UTC().Format("2006-01-02 15:04:05.000"), strconv.FormatFloat(e.Range, 'f', 3, 64), strconv.FormatFloat(e.Speed, 'f', 3, 64)})
	}
	w.Flush()
	if !*quiet {
		fmt.Fprintf(os.Stderr, "\r%d objects, %.1f days from %s: %d approaches under %g km in %.1fs (%d SGP4 calls, %d grid placements, %d candidates, %d refined)\n",
			st.Objects, *days, t0.Format(time.RFC3339), len(ev), *km, st.Elapsed.Seconds(), st.SGP4Calls, st.GridChecks, st.Candidates, st.Refined)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "nearmiss:", err)
	os.Exit(1)
}
