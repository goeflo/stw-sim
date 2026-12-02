// Command signals demonstrates signal-following train movement driven by the
// signal aspects stored on the train's route (standalone variant: the release
// is scripted). See cmd/interlock for the version wired to the control layer.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"sort"

	"github.com/goeflo/stw-sim/internal/drive"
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

type sigReport struct {
	TripID     string         `json:"trip_id"`
	Route      string         `json:"route"`
	LengthKM   float64        `json:"length_km"`
	Accel      float64        `json:"accel_ms2"`
	Brake      float64        `json:"brake_ms2"`
	MarginM    float64        `json:"stop_margin_m"`
	StopMain   string         `json:"stop_main_signal"`
	StopAtM    float64        `json:"stop_at_m"`
	BrakeStart float64        `json:"brake_start_m"`
	Distant    string         `json:"distant_signal"`
	DistantM   float64        `json:"distant_m"`
	Signals    []signalInfo   `json:"signals"`
	Samples    []drive.Sample `json:"samples"`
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
		maxspd = flag.Float64("maxspeed", 44, "max speed (m/s)")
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
	els, err := db.Elements()
	if err != nil {
		log.Fatalf("elements: %v", err)
	}
	tr := pickTrajectory(trajs, els, *snap, *trip)
	if tr == nil {
		log.Fatal("kein passender Zug mit Signalen gefunden")
	}
	signals := placeSignals(tr, els, *snap)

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

	// aspect map + track signals
	asp := drive.MapAspects{}
	var tsigs []drive.TrackSignal
	for i := range signals {
		if signals[i].Aspect == "" {
			signals[i].Aspect = "go"
		}
		asp[signals[i].ID] = signals[i].Aspect
		tsigs = append(tsigs, drive.TrackSignal{ID: signals[i].ID, Kind: signals[i].Kind, Dist: signals[i].DistM})
	}
	asp[stopMain.ID] = "stop"

	p := drive.Params{Accel: *accel, Brake: *brake, Margin: *margin, MaxSpeed: *maxspd, DT: *dt}

	// scripted release: after standing 30 s, the dispatcher sets the signal to go
	stopStart := -1.0
	samples, _ := drive.Simulate(tr, tsigs, asp, p, *run, func(ev drive.Event) {
		if ev.NextRed != "" && ev.Stopped {
			if stopStart < 0 {
				stopStart = ev.T
			} else if ev.T-stopStart > 30 {
				asp[ev.NextRed] = "go"
				for i := range signals {
					if signals[i].ID == ev.NextRed {
						signals[i].Aspect = "go"
					}
				}
				stopStart = -1
			}
		} else {
			stopStart = -1
		}
	})

	vSched := schedSpeed(tr, stopMain.DistM-*margin)
	brakeStart := stopMain.DistM - *margin - (vSched*vSched)/(2*(*brake))
	if brakeStart < 0 {
		brakeStart = 0
	}
	rep := sigReport{
		TripID: tr.TripID, Route: tr.Route, LengthKM: geo.Round(tr.KM, 3),
		Accel: *accel, Brake: *brake, MarginM: *margin,
		StopMain: stopMain.ID, StopAtM: geo.Round(stopMain.DistM-*margin, 1),
		BrakeStart: geo.Round(brakeStart, 1), Signals: signals, Samples: samples,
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
	best, bestScore := -1, -1
	for i := range trajs {
		if trajs[i].KM < 5 {
			continue
		}
		n := 0
		for _, s := range placeSignals(&trajs[i], els, snap) {
			if s.Kind == "main" || s.Kind == "combined" {
				n++
			}
		}
		score := n*100 + int(trajs[i].KM)
		if score > bestScore {
			bestScore, best = score, i
		}
	}
	if best < 0 {
		return &trajs[0]
	}
	return &trajs[best]
}

func placeSignals(tr *sim.Trajectory, els []store.Element, snap float64) []signalInfo {
	var out []signalInfo
	for _, e := range els {
		if e.Kind != "signal" || e.Subtype == "" {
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
		out = append(out, signalInfo{ID: fmt.Sprintf("sig_%d", e.OSMID), Kind: e.Subtype, DistM: geo.Round(bestAlong, 1)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DistM < out[j].DistM })
	return out
}

func schedSpeed(tr *sim.Trajectory, d float64) float64 {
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

func printSummary(rep sigReport) {
	fmt.Println("=== Signale & Bremsen (Haupt-/Vorsignal) ===")
	fmt.Printf("Zug:      %s (Linie %s), %.1f km\n", rep.TripID, rep.Route, rep.LengthKM)
	fmt.Printf("Hauptsignal %s auf HALT bei %.0f m; Vorsignal %s bei %.0f m (\"Halt erwarten\"), Bremsbeginn ~%.0f m\n",
		rep.StopMain, rep.StopAtM+rep.MarginM, rep.Distant, rep.DistantM, rep.BrakeStart)
	fmt.Println("--- Fahrverlauf (Auszug) ---")
	n := len(rep.Samples)
	for i, s := range rep.Samples {
		if i != 0 && i != n-1 && s.Note == "" && i%4 != 0 {
			continue
		}
		fmt.Printf("  t=%6.0fs  km=%6.3f  %6.1f km/h  (Limit %6.1f)  %s\n", s.T, s.Km, s.Kmh, s.Limit, s.Note)
	}
}

func writePathGeoJSON(path string, tr *sim.Trajectory, signals []signalInfo) error {
	var coords [][2]float64
	for _, p := range tr.Geom {
		coords = append(coords, [2]float64{p.Lon, p.Lat})
	}
	feats := []map[string]any{
		{"type": "Feature", "properties": map[string]any{"trip_id": tr.TripID, "route": tr.Route},
			"geometry": map[string]any{"type": "LineString", "coordinates": coords}},
	}
	for _, s := range signals {
		p := pointAt(tr, s.DistM)
		feats = append(feats, map[string]any{
			"type":       "Feature",
			"properties": map[string]any{"id": s.ID, "kind": s.Kind, "dist_m": s.DistM},
			"geometry":   map[string]any{"type": "Point", "coordinates": [2]float64{p.Lon, p.Lat}},
		})
	}
	return report.JSON(path, map[string]any{"type": "FeatureCollection", "features": feats})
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
			return geo.Point{Lat: tr.Geom[j].Lat + f*(tr.Geom[j+1].Lat-tr.Geom[j].Lat), Lon: tr.Geom[j].Lon + f*(tr.Geom[j+1].Lon-tr.Geom[j].Lon)}
		}
	}
	return tr.Geom[len(tr.Geom)-1]
}
