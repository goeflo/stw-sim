// Command simdb runs the time model against a SQLite database produced by
// cmd/dbimport (same output as cmd/sim, but data comes from the database).
package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/report"
	"github.com/goeflo/stw-sim/internal/sim"
	"github.com/goeflo/stw-sim/internal/store"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

func main() {
	var (
		dbPath  = flag.String("db", "data/stw-sim.db", "SQLite database")
		bbox    = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		maxsnap = flag.Int("maxsnap", 500, "max distance (m) to snap a stop to the track")
		date    = flag.String("date", "2026-12-02", "service date (YYYY-MM-DD)")
		from    = flag.String("from", "00:00", "window start (HH:MM)")
		to      = flag.String("to", "24:00", "window end (HH:MM)")
		binSize = flag.Int("bin", 900, "histogram bin size in seconds")
		out     = flag.String("out", "data/simdb-report.json", "output JSON report")
		geoj    = flag.String("geojson", "data/simdb-snapshot.geojson", "output GeoJSON snapshot")
		snapAt  = flag.String("snapshot", "", "snapshot time (HH:MM); default = peak")
	)
	flag.Parse()

	box, err := geo.ParseBBox(*bbox)
	if err != nil {
		log.Fatalf("bbox: %v", err)
	}
	fromS, err := sim.ParseHM(*from)
	if err != nil {
		log.Fatalf("from: %v", err)
	}
	toS, err := sim.ParseHM(*to)
	if err != nil {
		log.Fatalf("to: %v", err)
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	opts := sim.Options{BBox: box, MaxSnap: *maxsnap, Date: *date, From: fromS, To: toS, BinSize: *binSize}
	rep, snap, err := sim.Simulate(db, opts)
	if err != nil {
		log.Fatalf("simulate: %v", err)
	}
	rep.BBox = *bbox

	snapSec := 0
	if *snapAt != "" {
		if snapSec, err = sim.ParseHM(*snapAt); err != nil {
			log.Fatalf("snapshot: %v", err)
		}
	} else {
		snapSec, _ = sim.ParseHM(rep.Active.Peak.Time)
	}
	rep.Snapshot = snap(snapSec)

	if err := report.JSON(*out, rep); err != nil {
		log.Fatalf("write report: %v", err)
	}
	if err := report.GeoJSON(*geoj, rep.Snapshot); err != nil {
		log.Fatalf("write geojson: %v", err)
	}

	report.Summary(rep)
	fmt.Printf("\nQuelle:  SQLite %s\nReport:  %s\nGeoJSON: %s\n", *dbPath, *out, *geoj)
}
