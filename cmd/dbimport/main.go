// Command dbimport imports an OSM extract and a GTFS feed into a SQLite
// database that the simulation can then read from.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/report"
	"github.com/goeflo/stw-sim/internal/store"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

type importReport struct {
	DB      string      `json:"db"`
	PBF     string      `json:"pbf"`
	GTFSZip string      `json:"gtfs_zip"`
	BBox    string      `json:"bbox"`
	Full    bool        `json:"full"`
	Stats   store.Stats `json:"stats"`
}

func main() {
	var (
		dbPath = flag.String("db", "data/stw-sim.db", "target SQLite database")
		osmp   = flag.String("osm", "/tmp/opencode/stw-sim-cache/Darmstadt.osm.pbf", "OSM .osm.pbf")
		gtfsz  = flag.String("gtfs", "/tmp/opencode/stw-sim-cache/rv_free.zip", "GTFS .zip feed")
		bbox   = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		full   = flag.Bool("full", false, "import the whole feed (not just the bbox)")
		out    = flag.String("out", "data/db-import-report.json", "output JSON summary")
	)
	flag.Parse()

	box, err := geo.ParseBBox(*bbox)
	if err != nil {
		log.Fatalf("bbox: %v", err)
	}
	if err := os.MkdirAll("data", 0o755); err != nil {
		log.Fatalf("mkdir: %v", err)
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	log.Printf("importiere %s + %s ...", *osmp, *gtfsz)
	if err := db.Import(store.ImportOptions{PBF: *osmp, GTFSZip: *gtfsz, BBox: box, Full: *full}); err != nil {
		log.Fatalf("import: %v", err)
	}

	stats, err := db.Stats()
	if err != nil {
		log.Fatalf("stats: %v", err)
	}
	rep := importReport{DB: *dbPath, PBF: *osmp, GTFSZip: *gtfsz, BBox: *bbox, Full: *full, Stats: stats}
	if err := report.JSON(*out, rep); err != nil {
		log.Fatalf("write report: %v", err)
	}

	fmt.Println("=== SQLite-Import ===")
	fmt.Printf("Datei:        %s (%.1f MB)\n", *dbPath, float64(stats.FileBytes)/1e6)
	fmt.Printf("Gleisknoten:  %d\n", stats.RailNodes)
	fmt.Printf("Gleiskanten:  %d\n", stats.RailEdges)
	fmt.Printf("OSM-Elemente: %d\n", stats.Elements)
	fmt.Printf("Halte:        %d\n", stats.Stops)
	fmt.Printf("Linien:       %d\n", stats.Routes)
	fmt.Printf("Fahrten:      %d\n", stats.Trips)
	fmt.Printf("Haltezeiten:  %d\n", stats.StopTimes)
	fmt.Printf("\nReport: %s\n", *out)
}
