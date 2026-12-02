// Command interlock connects the control layer with the trains: the train obeys
// the signal aspects held by the control layer, and a dispatcher (here scripted
// as a player) releases the train by setting the route for the red signal.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"sort"

	"github.com/goeflo/stw-sim/internal/control"
	"github.com/goeflo/stw-sim/internal/drive"
	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/report"
	"github.com/goeflo/stw-sim/internal/sim"
	"github.com/goeflo/stw-sim/internal/store"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

type trackSig struct {
	id   string
	kind string
	dist float64
}

type reportData struct {
	TripID   string         `json:"trip_id"`
	Route    string         `json:"route"`
	LengthKM float64        `json:"length_km"`
	Player   string         `json:"player"`
	Areas    int            `json:"areas"`
	Commands []string       `json:"commands"`
	Samples  []drive.Sample `json:"samples"`
}

func main() {
	var (
		dbPath = flag.String("db", "data/stw-sim.db", "SQLite database")
		model  = flag.String("model", "data/control-model.json", "control model (JSON)")
		bbox   = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		date   = flag.String("date", "2026-12-02", "service date (YYYY-MM-DD)")
		trip   = flag.String("trip", "", "trip id (default: a long trip with signals)")
		player = flag.String("player", "florian", "player taking control")
		accel  = flag.Float64("accel", 0.5, "acceleration (m/s^2)")
		brake  = flag.Float64("brake", 0.7, "braking deceleration (m/s^2)")
		margin = flag.Float64("margin", 30, "stop this many metres before the signal")
		maxspd = flag.Float64("maxspeed", 44, "max speed (m/s)")
		dt     = flag.Float64("dt", 1, "integration step (s)")
		run    = flag.Float64("run", 3600, "max simulated seconds")
		snap   = flag.Float64("snapdist", 40, "max signal distance to the track (m)")
		out    = flag.String("out", "data/interlock-report.json", "output JSON report")
		geoj   = flag.String("geojson", "data/interlock-path.geojson", "output GeoJSON")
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

	m, err := control.LoadModel(*model)
	if err != nil {
		log.Fatalf("load control model (erst 'go run ./cmd/control -gen'): %v", err)
	}
	ctl := control.New(m)

	// the player takes control of every area and clears all signals to "go"
	sigArea := map[string]string{}
	for _, a := range m.Areas {
		_ = ctl.TakeControl(a.ID, *player)
		for _, sid := range a.SignalIDs {
			sigArea[sid] = a.ID
			_ = ctl.SetSignal(a.ID, sid, *player, control.Go)
		}
	}

	trajs, _, err := sim.Build(db, sim.Options{BBox: box, MaxSnap: 500, Date: *date})
	if err != nil {
		log.Fatalf("build: %v", err)
	}
	tr := pickTrajectory(trajs, m, *snap, *trip)
	if tr == nil {
		log.Fatal("kein passender Zug mit Signalen gefunden")
	}

	// project control signals onto the route
	var sigs []trackSig
	for i := range m.Signals {
		s := &m.Signals[i]
		if s.Kind == "" {
			continue
		}
		p := geo.Point{Lat: s.Lat, Lon: s.Lon}
		bestD, bestAlong := math.Inf(1), 0.0
		for j := 0; j+1 < len(tr.Geom); j++ {
			d, frac := geo.PointSegDistM(p, tr.Geom[j], tr.Geom[j+1])
			if d < bestD {
				bestD = d
				bestAlong = tr.GDist[j] + frac*(tr.GDist[j+1]-tr.GDist[j])
			}
		}
		if bestD > *snap {
			continue
		}
		sigs = append(sigs, trackSig{s.ID, s.Kind, geo.Round(bestAlong, 1)})
	}
	sort.Slice(sigs, func(i, j int) bool { return sigs[i].dist < sigs[j].dist })
	var tsigs []drive.TrackSignal
	for _, s := range sigs {
		tsigs = append(tsigs, drive.TrackSignal{ID: s.id, Kind: s.kind, Dist: s.dist})
	}
	sigDist := map[string]float64{}
	for _, s := range sigs {
		sigDist[s.id] = s.dist
	}
	if len(tsigs) == 0 {
		log.Fatal("keine Steuerungssignale auf der Strecke gefunden")
	}

	// place one red main signal on the route (released later by a route command);
	// pick one far from scheduled stops so the braking is visible
	stopSig := ""
	{
		length := tr.D[len(tr.D)-1]
		lo, hi := length*0.30, length*0.85
		bestGap := -1.0
		for _, s := range tsigs {
			if s.Kind != "main" && s.Kind != "combined" {
				continue
			}
			if s.Dist < lo || s.Dist > hi {
				continue
			}
			gap := math.Inf(1)
			for _, sd := range tr.D {
				if g := math.Abs(s.Dist - sd); g < gap {
					gap = g
				}
			}
			if gap > bestGap {
				bestGap, stopSig = gap, s.ID
			}
		}
		if stopSig != "" {
			_ = ctl.SetSignal(sigArea[stopSig], stopSig, *player, control.Stop)
		}
	}

	// route lookup by entry signal
	routeByEntry := map[string]*control.Route{}
	for i := range m.Routes {
		routeByEntry[m.Routes[i].Entry] = &m.Routes[i]
	}

	p := drive.Params{Accel: *accel, Brake: *brake, Margin: *margin, MaxSpeed: *maxspd, DT: *dt}
	var commands []string
	done := map[string]bool{}

	samples, _ := drive.Simulate(tr, tsigs, ctl, p, *run, func(ev drive.Event) {
		if ev.NextRed == "" || !ev.Stopped || done[ev.NextRed] {
			return
		}
		// only release once the train has actually stopped at the signal
		if d, ok := sigDist[ev.NextRed]; ok && math.Abs(ev.Dist-(d-*margin)) > 40 {
			return
		}
		r, ok := routeByEntry[ev.NextRed]
		if !ok {
			return
		}
		err := ctl.SetRoute(r.AreaID, r.ID, *player)
		if err != nil {
			// release conflicting routes, then retry
			for _, a := range ctl.Snapshot().Areas {
				for _, rid := range a.Routes {
					_ = ctl.ReleaseRoute(a.ID, rid, *player)
				}
			}
			err = ctl.SetRoute(r.AreaID, r.ID, *player)
		}
		if err != nil {
			commands = append(commands, fmt.Sprintf("SetRoute %s FEHLER: %v", r.ID, err))
			return
		}
		done[ev.NextRed] = true
		if r.Exit != "" {
			_ = ctl.SetSignal(r.AreaID, r.Exit, *player, control.Go)
		}
		commands = append(commands, fmt.Sprintf("SetRoute %s -> Signal %s auf Fahrt", r.ID, ev.NextRed))
	})

	rep := reportData{
		TripID: tr.TripID, Route: tr.Route, LengthKM: geo.Round(tr.KM, 3),
		Player: *player, Areas: len(m.Areas), Commands: commands, Samples: samples,
	}
	if err := report.JSON(*out, rep); err != nil {
		log.Fatalf("write report: %v", err)
	}
	if err := writeGeoJSON(*geoj, tr, sigs); err != nil {
		log.Fatalf("write geojson: %v", err)
	}

	fmt.Println("=== Steuerung ↔ Züge (Fahrstraßen geben Züge frei) ===")
	fmt.Printf("Zug: %s (Linie %s), %.1f km, Spieler %q\n", tr.TripID, tr.Route, tr.KM, *player)
	fmt.Printf("Bereiche: %d; Kommandos: %d\n", len(m.Areas), len(commands))
	for i, c := range commands {
		if i >= 20 {
			fmt.Printf("  CMD: ... (%d weitere)\n", len(commands)-20)
			break
		}
		fmt.Printf("  CMD: %s\n", c)
	}
	fmt.Println("--- Fahrverlauf (Auszug) ---")
	showSamples(rep.Samples)
	fmt.Printf("\nReport:  %s\nGeoJSON: %s\n", *out, *geoj)
}

func showSamples(samples []drive.Sample) {
	n := len(samples)
	for i, s := range samples {
		if i != 0 && i != n-1 && s.Note == "" && i%5 != 0 {
			continue
		}
		fmt.Printf("  t=%6.0fs  km=%6.3f  %6.1f km/h  (Limit %6.1f)  %s\n", s.T, s.Km, s.Kmh, s.Limit, s.Note)
	}
}

func pickTrajectory(trajs []sim.Trajectory, m *control.Model, snap float64, tripID string) *sim.Trajectory {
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
		for j := range m.Signals {
			s := &m.Signals[j]
			if s.Kind == "" {
				continue
			}
			if _, d := project(&trajs[i], geo.Point{Lat: s.Lat, Lon: s.Lon}); d <= snap {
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

func project(tr *sim.Trajectory, p geo.Point) (float64, float64) {
	bestD, bestAlong := math.Inf(1), 0.0
	for j := 0; j+1 < len(tr.Geom); j++ {
		d, frac := geo.PointSegDistM(p, tr.Geom[j], tr.Geom[j+1])
		if d < bestD {
			bestD = d
			bestAlong = tr.GDist[j] + frac*(tr.GDist[j+1]-tr.GDist[j])
		}
	}
	return bestAlong, bestD
}

func writeGeoJSON(path string, tr *sim.Trajectory, sigs []trackSig) error {
	var coords [][2]float64
	for _, p := range tr.Geom {
		coords = append(coords, [2]float64{p.Lon, p.Lat})
	}
	feats := []map[string]any{
		{"type": "Feature", "properties": map[string]any{"trip_id": tr.TripID, "route": tr.Route},
			"geometry": map[string]any{"type": "LineString", "coordinates": coords}},
	}
	for _, s := range sigs {
		p := pointAt(tr, s.dist)
		feats = append(feats, map[string]any{
			"type":       "Feature",
			"properties": map[string]any{"id": s.id, "kind": s.kind, "dist_m": s.dist},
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
