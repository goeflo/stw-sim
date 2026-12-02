// Package report writes simulation results as JSON/GeoJSON and prints a
// console summary. Shared by the file- and database-backed simulators.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goeflo/stw-sim/internal/sim"
)

// JSON writes v as indented JSON to path.
func JSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

type featureCollection struct {
	Type     string    `json:"type"`
	Features []feature `json:"features"`
}

type feature struct {
	Type       string         `json:"type"`
	Geometry   pointGeometry  `json:"geometry"`
	Properties map[string]any `json:"properties"`
}

type pointGeometry struct {
	Type        string     `json:"type"`
	Coordinates [2]float64 `json:"coordinates"`
}

// GeoJSON writes the train positions of a snapshot as GeoJSON points.
func GeoJSON(path string, s sim.Snapshot) error {
	fc := featureCollection{Type: "FeatureCollection"}
	for _, t := range s.Trains {
		fc.Features = append(fc.Features, feature{
			Type:       "Feature",
			Geometry:   pointGeometry{Type: "Point", Coordinates: [2]float64{t.Lon, t.Lat}},
			Properties: map[string]any{"trip_id": t.TripID, "route": t.Route, "kmh": t.Kmh},
		})
	}
	return JSON(path, fc)
}

// Summary prints a human-readable summary of a simulation report.
func Summary(rep *sim.Report) {
	fmt.Println("=== Zeitmodell: Züge nach Fahrplan ===")
	fmt.Printf("Datum:        %s, Fenster %s–%s\n", rep.Date, rep.From, rep.To)
	fmt.Printf("Halte:        %d im Gebiet\n", rep.Load.StopsInBBox)
	fmt.Printf("Fahrten:      %d berühren Gebiet, %d am Datum aktiv, %d geroutet (%d ohne Abschnitt, %d nicht routbar)\n",
		rep.Load.TripsTouching, rep.Load.TripsActive, rep.Load.Routed, rep.Load.NoSegment, rep.Load.Skipped)
	fmt.Printf("Gleichzeitig: Ø %.1f Züge, Spitze %d um %s\n", rep.Active.Mean, rep.Active.Peak.Count, rep.Active.Peak.Time)
	fmt.Printf("Ø Geschw.:    %.1f km/h (P50 %.1f, P90 %.1f)\n", rep.Speed.AvgKmh, rep.Speed.P50Kmh, rep.Speed.P90Kmh)
	fmt.Printf("Zug-km:       %.1f km (im Fenster)\n", rep.Distance.TrainKm)
	fmt.Printf("Snapshot:     %s mit %d Zügen\n", rep.Snapshot.Time, rep.Snapshot.Count)
	fmt.Println("--- Tagesprofil (Auszug) ---")
	for i, b := range rep.Active.Bins {
		if i%4 != 0 {
			continue
		}
		fmt.Printf("  %s  %s%d\n", b.Time, strings.Repeat("|", b.Count/2), b.Count)
	}
}
