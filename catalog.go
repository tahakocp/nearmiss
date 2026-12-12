// Package nearmiss screens a satellite catalog for close approaches.
package nearmiss

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/tahakocp/nearmiss/internal/sgp4"
)

// Object is one catalog entry ready to propagate.
type Object struct {
	CatNum  int
	Name    string
	Epoch   time.Time
	Perigee float64 // km above the WGS-72 equatorial radius, from mean elements
	Apogee  float64
	Period  float64 // s
	// elemID is shared by objects published with the very same element set,
	// e.g. modules of a docked stack; such pairs are never screened.
	elemID string
	sat    sgp4.Satellite
}

const earthR = 6378.135

// State returns TEME position (km) and velocity (km/s) at t.
func (o *Object) State(t time.Time) (r, v [3]float64, ok bool) {
	ts := (sgp4.JulianDate(t) - o.sat.EpochJD()) * 1440
	p, q, ok := o.sat.At(ts)
	return [3]float64{p.X, p.Y, p.Z}, [3]float64{q.X, q.Y, q.Z}, ok
}

// ReadCSV reads a CelesTrak / Space-Track GP (OMM) CSV file. Rows SGP4 can't
// initialise are skipped and counted.
func ReadCSV(r io.Reader) (objs []Object, skipped int, err error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return nil, 0, err
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToUpper(strings.TrimSpace(h))] = i
	}
	for _, k := range []string{"NORAD_CAT_ID", "EPOCH", "MEAN_MOTION", "ECCENTRICITY", "INCLINATION", "RA_OF_ASC_NODE", "ARG_OF_PERICENTER", "MEAN_ANOMALY", "BSTAR"} {
		if _, ok := col[k]; !ok {
			return nil, 0, fmt.Errorf("nearmiss: CSV has no %s column", k)
		}
	}
	line := 1
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			return nil, 0, err
		}
		get := func(k string) string {
			i, ok := col[k]
			if !ok || i >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[i])
		}
		num := func(k string) float64 {
			f, e := strconv.ParseFloat(get(k), 64)
			if e != nil && err == nil && get(k) != "" {
				err = fmt.Errorf("nearmiss: line %d: %s: %v", line, k, e)
			}
			return f
		}
		ep, e := parseEpoch(get("EPOCH"))
		if e != nil {
			return nil, 0, fmt.Errorf("nearmiss: line %d: %v", line, e)
		}
		el := sgp4.Elements{
			CatNum: int(num("NORAD_CAT_ID")), Epoch: ep,
			MeanMotion: num("MEAN_MOTION"), Ecc: num("ECCENTRICITY"),
			Incl: num("INCLINATION"), RAAN: num("RA_OF_ASC_NODE"),
			ArgPerigee: num("ARG_OF_PERICENTER"), MeanAnomaly: num("MEAN_ANOMALY"),
			BStar: num("BSTAR"), NDot: num("MEAN_MOTION_DOT"), NDDot: num("MEAN_MOTION_DDOT"),
		}
		if err != nil {
			return nil, 0, err
		}
		o, ok := newObject(el, get("OBJECT_NAME"))
		if !ok {
			skipped++
			continue
		}
		objs = append(objs, o)
	}
	return objs, skipped, nil
}

func parseEpoch(s string) (time.Time, error) {
	s = strings.TrimSuffix(s, "Z")
	return time.Parse("2006-01-02T15:04:05.999999", s)
}

func newObject(el sgp4.Elements, name string) (Object, bool) {
	if el.MeanMotion <= 0 || el.Ecc < 0 || el.Ecc >= 1 {
		return Object{}, false
	}
	s := sgp4.New(el)
	if s.Error != 0 {
		return Object{}, false
	}
	// a from mean motion (Kepler, WGS-72 mu); good to a few km, only used for a coarse filter.
	n := el.MeanMotion * 2 * math.Pi / 86400
	a := math.Cbrt(398600.8 / (n * n))
	return Object{
		CatNum: el.CatNum, Name: name, Epoch: el.Epoch,
		Perigee: a*(1-el.Ecc) - earthR, Apogee: a*(1+el.Ecc) - earthR, Period: 86400 / el.MeanMotion,
		sat:    s,
		elemID: fmt.Sprint(el.Epoch.UnixNano(), el.MeanMotion, el.Ecc, el.Incl, el.RAAN, el.ArgPerigee, el.MeanAnomaly),
	}, true
}
