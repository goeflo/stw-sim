// Package drive implements signal-following train movement: a train is moved
// along its routed trajectory with acceleration/braking, and it must stop at
// main signals that show "stop". The signal aspects are provided by an
// AspectSource (e.g. the control layer), so setting a route releases the train.
package drive

import (
	"math"

	"github.com/goeflo/stw-sim/internal/sim"
)

// TrackSignal is a signal placed on a train's route.
type TrackSignal struct {
	ID   string
	Kind string // "main", "distant", "combined"
	Dist float64
}

// AspectSource returns the aspect of a signal ("go"/"stop").
type AspectSource interface {
	Aspect(signalID string) string
}

// MapAspects is a simple map-backed AspectSource.
type MapAspects map[string]string

// Aspect implements AspectSource.
func (m MapAspects) Aspect(id string) string { return m[id] }

// Params are the driving dynamics.
type Params struct {
	Accel    float64 // m/s²
	Brake    float64 // m/s²
	Margin   float64 // stop this many metres before the signal
	MaxSpeed float64 // m/s
	DT       float64 // integration step (s)
}

// Sample is a point on the speed profile.
type Sample struct {
	T     float64 `json:"t_s"`
	Km    float64 `json:"km"`
	Kmh   float64 `json:"kmh"`
	Limit float64 `json:"limit_kmh"`
	Note  string  `json:"note,omitempty"`
}

// Event is emitted every step so callers can react (e.g. set a route).
type Event struct {
	T       float64
	Dist    float64
	Speed   float64
	NextRed string // ID of the next main/combined signal showing stop ("" = none)
	Stopped bool
}

// Simulate moves the train and returns the speed profile. runSeconds limits the
// simulated duration. onStep (optional) is called every step.
func Simulate(tr *sim.Trajectory, signals []TrackSignal, asp AspectSource, p Params, runSeconds float64, onStep func(Event)) ([]Sample, bool) {
	if p.DT <= 0 {
		p.DT = 1
	}
	length := tr.D[len(tr.D)-1]
	d, v := 0.0, 0.0
	t := float64(tr.Times[0].Dep)
	nextStop := 1
	lastStop := len(tr.Times) - 1
	dwellUntil := -1.0
	stoppedFor := -1.0
	released := ""

	var samples []Sample
	lastSample := t
	add := func(note string) {
		samples = append(samples, Sample{T: round(t, 1), Km: round(d/1000, 3), Kmh: round(v*3.6, 1), Limit: round(limitAt(signals, asp, d, p)*3.6, 1), Note: note})
	}
	add("Start")

	tEnd := t + runSeconds
	for t < tEnd && d < length {
		vSched := schedSpeedAt(tr, d)
		vLim := math.Min(signalLimit(signals, asp, d, p), p.MaxSpeed)
		vTarget := math.Min(vSched, vLim)
		if dwellUntil > t {
			vTarget = 0
		}
		if v < vTarget {
			v = math.Min(vTarget, v+p.Accel*p.DT)
		} else {
			v = math.Max(vTarget, v-p.Brake*p.DT)
		}
		if v < 0 {
			v = 0
		}
		d += v * p.DT
		t += p.DT

		if nextStop <= lastStop && d >= tr.D[nextStop]-1 {
			d = tr.D[nextStop]
			dw := float64(tr.Times[nextStop].Dep - tr.Times[nextStop].Arr)
			if dw > 0 && dwellUntil < t {
				dwellUntil = t + dw
			}
			nextStop++
		}

		red := nextRedSignal(signals, asp, d, p)
		if onStep != nil {
			onStep(Event{T: t, Dist: d, Speed: v, NextRed: red, Stopped: v < 0.5})
		}
		red2 := nextRedSignal(signals, asp, d, p)

		if red != "" && red2 == "" && released != red {
			add("Signal " + red + " auf Fahrt")
			released = red
			stoppedFor = -1
		}
		if red2 != "" && v < 0.5 {
			if dd, ok := redDist(signals, asp, d); ok && math.Abs(d-(dd-p.Margin)) < 25 {
				if stoppedFor < 0 {
					stoppedFor = t
					add("Halt am Signal " + red2)
				}
			}
		} else {
			stoppedFor = -1
		}

		if t-lastSample >= 30 {
			add("")
			lastSample = t
		}
	}
	add("Ende")
	return samples, d >= length
}

// schedSpeedAt returns the scheduled speed (m/s) for the segment containing d.
func schedSpeedAt(tr *sim.Trajectory, d float64) float64 {
	for i := 0; i+1 < len(tr.D); i++ {
		if d >= tr.D[i] && d <= tr.D[i+1] {
			dur := tr.Times[i+1].Arr - tr.Times[i].Dep
			if dur <= 0 {
				return 44
			}
			return (tr.D[i+1] - tr.D[i]) / float64(dur)
		}
	}
	return 44
}

// signalLimit returns the permitted speed (m/s) from upcoming stop signals.
func signalLimit(signals []TrackSignal, asp AspectSource, d float64, p Params) float64 {
	limit := math.Inf(1)
	for i := range signals {
		s := &signals[i]
		if (s.Kind == "main" || s.Kind == "combined") && asp.Aspect(s.ID) == "stop" && s.Dist > d-1 {
			gap := s.Dist - p.Margin - d
			if gap < 0 {
				gap = 0
			}
			if vl := math.Sqrt(2 * p.Brake * gap); vl < limit {
				limit = vl
			}
		}
	}
	return limit
}

func limitAt(signals []TrackSignal, asp AspectSource, d float64, p Params) float64 {
	return math.Min(signalLimit(signals, asp, d, p), p.MaxSpeed)
}

// nextRedSignal returns the nearest main/combined signal showing stop ahead.
func nextRedSignal(signals []TrackSignal, asp AspectSource, d float64, p Params) string {
	best := ""
	bestDist := math.Inf(1)
	for i := range signals {
		s := &signals[i]
		if s.Kind != "main" && s.Kind != "combined" {
			continue
		}
		if s.Dist <= d-1 {
			continue
		}
		if asp.Aspect(s.ID) != "stop" {
			continue
		}
		if s.Dist < bestDist {
			bestDist = s.Dist
			best = s.ID
		}
	}
	return best
}

// redDist returns the distance of the nearest red main signal ahead.
func redDist(signals []TrackSignal, asp AspectSource, d float64) (float64, bool) {
	best := math.Inf(1)
	found := false
	for i := range signals {
		s := &signals[i]
		if s.Kind != "main" && s.Kind != "combined" {
			continue
		}
		if s.Dist <= d-1 || asp.Aspect(s.ID) != "stop" {
			continue
		}
		if s.Dist < best {
			best, found = s.Dist, true
		}
	}
	return best, found
}

func round(v float64, dec int) float64 {
	f := math.Pow(10, float64(dec))
	return math.Round(v*f) / f
}
