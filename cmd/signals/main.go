// Command signals demonstrates signal-following train movement: it places the
// Hauptsignale (main) and Vorsignale (distant) from the database along a
// routed trip, sets one main signal to stop, and simulates the train braking to
// a halt — the way a real driver brakes when the distant signal announces
// "Halt erwarten".
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"sort"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/report"
	"github.com/goeflo/stw-sim/internal/sim"
	"github.com/goeflo/stw-sim/internal/store"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

type signalInfo struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"`
	DistM  float64 `json:"dist_m"`
	Aspect string  `json:"aspect"`
}

type sampleInfo struct {
	T     float64 `json:"t_s"`
	Km    float64 `json:"km"`
	Kmh   float64 `json:"kmh"`
	Limit float64 `json:"limit_kmh"`
	Note  string  `json:"note,omitempty"`
}

type sigReport struct {
	TripID     string       `json:"trip_id"`
	Route      string       `json:"route"`
	LengthKM   float64      `json:"length_km"`
	Accel      float64      `json:"accel_ms2"`
	Brake      float64      `json:"brake_ms2"`
	MarginM    float64      `json:"stop_margin_m"`
	StopMain   string       `json:"stop_main_signal"`
	StopAtM    float64      `json:"stop_at_m"`
	BrakeStart float64      `json:"brake_start_m"`
	Distant    string       `json:"distant_signal"`
	DistantM   float64      `json:"distant_m"`
	Signals    []signalInfo `json:"signals"`
	Samples    []sampleInfo `json:"samples"`
}

func main() {
	var (
		dbPath = flag.String("db", "data/stw-sim.db", "SQLite database")
		bbox   = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		date   = flag.String("date", "2026-12-02", "service date (YYYY-MM-DD)")
		trip   = flag.String("trip", "", "trip id (default: a long trip with signals)")
		depth  = flag.Int("depth", 1, "which main signal (0-based) to set to stop")
		accel  = flag.Float64("accel", 0.5, "acceleration (m/s^2)")
		brake  = flag.Float64("brake", 0.7, "braking deceleration (m/s^2)")
		margin = flag.Float64("margin", 30, "stop this many metres before the signal")
		maxspd = flag.Float64("maxspeed", 44, "max speed (m/s, ~160 km/h)")
		dt     = flag.Float64("dt", 1, "integration step (s)")
		run    = flag.Float64("run", 3600, "max simulated seconds")
		snap   = flag.Float64("snapdist", 40, "max signal distance to the track (m)")
		out    = flag.String("out", "data/signals-report.json", "output JSON report")
		geoj   = flag.String("geojson", "data/signals-path.geojson", "output GeoJSON")
	)
	flag.Parse()

	box, err := geo.ParseBBox(*bbox)
	if err != nil {
		log.Fatalf("bbox: %v", err)
	}
	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	trajs, _, err := sim.Build(db, sim.Options{BBox: box, MaxSnap: 500, Date: *date})
	if err != nil {
		log.Fatalf("build: %v", err)
	}
	if len(trajs) == 0 {
		log.Fatal("keine Züge")
	}
	els, err := db.Elements()
	if err != nil {
		log.Fatalf("elements: %v", err)
	}

	tr := pickTrajectory(trajs, els, *snap, *trip)
	if tr == nil {
		log.Fatal("kein passender Zug mit Signalen gefunden")
	}
	signals := placeSignals(tr, els, *snap)
	if len(signals) == 0 {
		log.Fatal("keine Signale entlang der Strecke gefunden")
	}

	// choose the main signal to set to stop
	// choose a main signal that is well inside the route to set to stop
	var mains []*signalInfo
	for i := range signals {
		if (signals[i].Kind == "main" || signals[i].Kind == "combined") && signals[i].DistM > 500 {
			mains = append(mains, &signals[i])
		}
	}
	if len(mains) == 0 {
		for i := range signals {
			if signals[i].Kind == "main" || signals[i].Kind == "combined" {
				mains = append(mains, &signals[i])
			}
		}
	}
	if len(mains) == 0 {
		log.Fatal("kein Hauptsignal gefunden")
	}
	idx := *depth
	if idx >= len(mains) {
		idx = len(mains) - 1
	}
	stopMain := mains[idx]
	stopMain.Aspect = "stop"

	// preceding distant announces "Halt erwarten"
	var distant *signalInfo
	for i := range signals {
		if signals[i].Kind == "distant" && signals[i].DistM < stopMain.DistM {
			if distant == nil || signals[i].DistM > distant.DistM {
				distant = &signals[i]
			}
		}
	}
	if distant != nil {
		distant.Aspect = "halt"
	}

	_, samples := drive(tr, signals, stopMain, distant, *accel, *brake, *margin, *maxspd, *dt, *run)

	vSched := schedSpeedAt(tr, stopMain.DistM-*margin)
	brakeStart := stopMain.DistM - *margin - (vSched*vSched)/(2*(*brake))
	if brakeStart < 0 {
		brakeStart = 0
	}

	rep := sigReport{
		TripID: tr.TripID, Route: tr.Route, LengthKM: geo.Round(tr.KM, 3),
		Accel: *accel, Brake: *brake, MarginM: *margin,
		StopMain: stopMain.ID, StopAtM: geo.Round(stopMain.DistM-*margin, 1),
		BrakeStart: geo.Round(brakeStart, 1),
		Signals:    signals, Samples: samples,
	}
	if distant != nil {
		rep.Distant, rep.DistantM = distant.ID, geo.Round(distant.DistM, 1)
	}

	if err := report.JSON(*out, rep); err != nil {
		log.Fatalf("write report: %v", err)
	}
	if err := writePathGeoJSON(*geoj, tr, signals); err != nil {
		log.Fatalf("write geojson: %v", err)
	}

	printSummary(rep)
	fmt.Printf("\nReport:  %s\nGeoJSON: %s\n", *out, *geoj)
}

func pickTrajectory(trajs []sim.Trajectory, els []store.Element, snap float64, tripID string) *sim.Trajectory {
	if tripID != "" {
		for i := range trajs {
			if trajs[i].TripID == tripID {
				return &trajs[i]
			}
		}
		return nil
	}
	best := -1
	bestScore := -1
	for i := range trajs {
		if trajs[i].KM < 5 {
			continue
		}
		n := 0
		for _, s := range placeSignals(&trajs[i], els, snap) {
			if s.Kind == "main" || s.Kind == "combined" {
				n += 1
			}
		}
		score := n*100 + int(trajs[i].KM)
		if score > bestScore {
			bestScore = score
			best = i
		}
	}
	if best < 0 {
		return &trajs[0]
	}
	return &trajs[best]
}

// placeSignals projects database signals onto the trajectory.
func placeSignals(tr *sim.Trajectory, els []store.Element, snap float64) []signalInfo {
	var out []signalInfo
	for _, e := range els {
		if e.Kind != "signal" {
			continue
		}
		kind := e.Subtype
		if kind == "" {
			continue
		}
		p := geo.Point{Lat: e.Lat, Lon: e.Lon}
		bestD := math.Inf(1)
		bestAlong := 0.0
		for j := 0; j+1 < len(tr.Geom); j++ {
			d, frac := geo.PointSegDistM(p, tr.Geom[j], tr.Geom[j+1])
			if d < bestD {
				bestD = d
				bestAlong = tr.GDist[j] + frac*(tr.GDist[j+1]-tr.GDist[j])
			}
		}
		if bestD > snap {
			continue
		}
		out = append(out, signalInfo{ID: fmt.Sprintf("sig_%d", e.OSMID), Kind: kind, DistM: geo.Round(bestAlong, 1)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DistM < out[j].DistM })
	return out
}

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

// signalLimit returns the permitted speed (m/s) at distance d considering
// upcoming stop signals.
func signalLimit(signals []signalInfo, d, margin, brake float64) float64 {
	limit := math.Inf(1)
	for i := range signals {
		s := &signals[i]
		if (s.Kind == "main" || s.Kind == "combined") && s.Aspect == "stop" && s.DistM > d-1 {
			gap := s.DistM - margin - d
			if gap < 0 {
				gap = 0
			}
			vl := math.Sqrt(2 * brake * gap)
			if vl < limit {
				limit = vl
			}
		}
	}
	return limit
}

func drive(tr *sim.Trajectory, signals []signalInfo, stopMain, distant *signalInfo, accel, brake, margin, maxspd, dt, runUntil float64) (bool, []sampleInfo) {
	length := tr.D[len(tr.D)-1]
	d := 0.0
	v := 0.0
	t := float64(tr.Times[0].Dep)
	nextStop := 1
	lastStop := len(tr.Times) - 1
	dwellUntil := -1.0
	stopStart := -1.0
	released := false

	var samples []sampleInfo
	lastSample := t
	addSample := func(note string) {
		samples = append(samples, sampleInfo{
			T: geo.Round(t, 1), Km: geo.Round(d/1000, 3),
			Kmh: geo.Round(v*3.6, 1), Limit: geo.Round(math.Min(signalLimit(signals, d, margin, brake), maxspd)*3.6, 1), Note: note,
		})
	}
	addSample("Start")

	tEnd := t + runUntil
	for t < tEnd && d < length {
		// release the stop signal after the train has been standing for a while
		if stopStart > 0 && !released && t-stopStart > 30 {
			stopMain.Aspect = "go"
			if distant != nil {
				distant.Aspect = "fahrt"
			}
			released = true
			addSample("Hauptsignal " + stopMain.ID + " auf Fahrt")
		}

		vSched := schedSpeedAt(tr, d)
		vLim := math.Min(signalLimit(signals, d, margin, brake), maxspd)
		vTarget := math.Min(vSched, vLim)
		if dwellUntil > t {
			vTarget = 0
		}

		if v < vTarget {
			v = math.Min(vTarget, v+accel*dt)
		} else {
			v = math.Max(vTarget, v-brake*dt)
		}
		if v < 0 {
			v = 0
		}
		d += v * dt
		t += dt

		// arrival at scheduled stop
		if nextStop <= lastStop && d >= tr.D[nextStop]-1 {
			d = tr.D[nextStop]
			dwell := float64(tr.Times[nextStop].Dep - tr.Times[nextStop].Arr)
			if dwell > 0 && dwellUntil < t {
				dwellUntil = t + dwell
			}
			nextStop++
		}

		// detect standing before the stop signal
		if stopMain.Aspect == "stop" && v < 0.5 && math.Abs(d-(stopMain.DistM-margin)) < 20 {
			if stopStart < 0 {
				stopStart = t
				addSample("Halt am Hauptsignal " + stopMain.ID)
			}
		}

		if t-lastSample >= 30 {
			addSample("")
			lastSample = t
		}
	}
	addSample("Ende")
	return d >= length, samples
}

func printSummary(rep sigReport) {
	fmt.Println("=== Signale & Bremsen (Haupt-/Vorsignal) ===")
	fmt.Printf("Zug:      %s (Linie %s), %.1f km\n", rep.TripID, rep.Route, rep.LengthKM)
	fmt.Printf("Hauptsignal %s auf HALT bei %.0f m (Zughalt bei %.0f m)\n", rep.StopMain, rep.StopAtM+rep.MarginM, rep.StopAtM)
	fmt.Printf("Vorsignal  %s bei %.0f m zeigt \"Halt erwarten\" -> Bremsbeginn ~%.0f m\n", rep.Distant, rep.DistantM, rep.BrakeStart)
	fmt.Printf("Fahrdynamik: a=%.2f m/s², b=%.2f m/s²\n", rep.Accel, rep.Brake)
	fmt.Println("--- Fahrverlauf (Auszug) ---")
	n := len(rep.Samples)
	for i, s := range rep.Samples {
		show := i == 0 || i == n-1 || s.Note != ""
		if !show && i%4 == 0 {
			show = true
		}
		if !show {
			continue
		}
		fmt.Printf("  t=%6.0fs  km=%6.3f  %6.1f km/h  (Limit %6.1f)  %s\n",
			s.T, s.Km, s.Kmh, s.Limit, s.Note)
	}
}

func writePathGeoJSON(path string, tr *sim.Trajectory, signals []signalInfo) error {
	var coords [][2]float64
	for _, p := range tr.Geom {
		coords = append(coords, [2]float64{p.Lon, p.Lat})
	}
	fc := map[string]any{
		"type": "FeatureCollection",
		"features": []map[string]any{
			{"type": "Feature", "properties": map[string]any{"trip_id": tr.TripID, "route": tr.Route},
				"geometry": map[string]any{"type": "LineString", "coordinates": coords}},
		},
	}
	// signals as points along the path
	for _, s := range signals {
		// find point on path at s.DistM
		p := pointAt(tr, s.DistM)
		fc["features"] = append(fc["features"].([]map[string]any), map[string]any{
			"type":       "Feature",
			"properties": map[string]any{"id": s.ID, "kind": s.Kind, "dist_m": s.DistM},
			"geometry":   map[string]any{"type": "Point", "coordinates": [2]float64{p.Lon, p.Lat}},
		})
	}
	return report.JSON(path, fc)
}

func pointAt(tr *sim.Trajectory, d float64) geo.Point {
	if len(tr.Geom) == 0 {
		return geo.Point{}
	}
	if d <= 0 {
		return tr.Geom[0]
	}
	if d >= tr.GDist[len(tr.GDist)-1] {
		return tr.Geom[len(tr.Geom)-1]
	}
	for j := 0; j+1 < len(tr.GDist); j++ {
		if d <= tr.GDist[j+1] {
			seg := tr.GDist[j+1] - tr.GDist[j]
			if seg <= 0 {
				return tr.Geom[j]
			}
			f := (d - tr.GDist[j]) / seg
			return geo.Point{
				Lat: tr.Geom[j].Lat + f*(tr.Geom[j+1].Lat-tr.Geom[j].Lat),
				Lon: tr.Geom[j].Lon + f*(tr.Geom[j+1].Lon-tr.Geom[j].Lon),
			}
		}
	}
	return tr.Geom[len(tr.Geom)-1]
}
