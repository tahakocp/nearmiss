// Package sgp4 is a trimmed copy of github.com/joshuaferrara/go-satellite
// (BSD-2-Clause, see LICENSE in this directory). Changes: elements come from
// OMM fields instead of TLE columns, the epoch keeps its fractional seconds
// (upstream rounds it to whole seconds, which shifts LEO positions by up to
// ~7 km along track), and propagation takes minutes since epoch directly.
package sgp4

import (
	"math"
	"time"
)

const (
	twoPi  = math.Pi * 2.0
	deg2r  = math.Pi / 180.0
	xpdotp = 1440.0 / (2.0 * math.Pi)
)

// TWOPI etc. keep the names the copied code uses.
const (
	TWOPI   = twoPi
	DEG2RAD = deg2r
	RAD2DEG = 180.0 / math.Pi
	XPDOTP  = xpdotp
)

type Vector3 struct{ X, Y, Z float64 }

// Elements are mean elements as published in an OMM / GP record.
type Elements struct {
	CatNum      int
	Epoch       time.Time
	MeanMotion  float64 // rev/day
	Ecc         float64
	Incl        float64 // deg
	RAAN        float64 // deg
	ArgPerigee  float64 // deg
	MeanAnomaly float64 // deg
	BStar       float64
	NDot        float64 // rev/day^2 (already divided by 2, as in the TLE)
	NDDot       float64 // rev/day^3 (already divided by 6)
}

// JulianDate of t, UTC, with fractional seconds.
func JulianDate(t time.Time) float64 {
	return float64(t.UnixNano())/86400e9 + 2440587.5
}

// New initialises SGP4/SDP4 for e with WGS-72 constants, like the 18 SDS.
// Error is non-zero when the elements are unusable (decayed, bad ecc).
func New(e Elements) Satellite {
	var s Satellite
	s.whichconst = getGravConst(GravityWGS72)
	s.satnum = int64(e.CatNum)
	s.bstar = e.BStar
	s.ecco = e.Ecc
	s.no = e.MeanMotion / xpdotp
	s.ndot = e.NDot / (xpdotp * 1440.0)
	s.nddot = e.NDDot / (xpdotp * 1440.0 * 1440.0)
	s.inclo = e.Incl * deg2r
	s.nodeo = e.RAAN * deg2r
	s.argpo = e.ArgPerigee * deg2r
	s.mo = e.MeanAnomaly * deg2r
	s.jdsatepoch = JulianDate(e.Epoch)
	opsmode := "i"
	sgp4init(&opsmode, s.jdsatepoch-2433281.5, &s)
	return s
}

// EpochJD is the element epoch as a Julian date.
func (s *Satellite) EpochJD() float64 { return s.jdsatepoch }

// At returns TEME position (km) and velocity (km/s) tsince minutes after epoch.
// ok is false when SGP4 reports an error (decay, eccentricity out of range).
// The value receiver matters: sgp4 writes into the record (deep-space
// integrator state among others), so each call works on its own copy. That
// keeps At safe for concurrent use and makes resonant orbits restart from
// epoch every time, as current Vallado code does.
func (s Satellite) At(tsince float64) (r, v Vector3, ok bool) {
	r, v = sgp4(&s, tsince)
	return r, v, s.Error == 0
}

// gstime is Greenwich sidereal time (IAU-82), radians.
func gstime(jdut1 float64) float64 {
	tut1 := (jdut1 - 2451545.0) / 36525.0
	t := -6.2e-6*tut1*tut1*tut1 + 0.093104*tut1*tut1 + (876600.0*3600+8640184.812866)*tut1 + 67310.54841
	t = math.Mod(t*deg2r/240.0, twoPi)
	if t < 0 {
		t += twoPi
	}
	return t
}
