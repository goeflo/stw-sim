// Command sim is a proof-of-concept time model for the stw-sim project.
// It reads an OSM extract and a GTFS feed directly (see cmd/simdb for the
// database-backed variant), routes trips and moves trains by timetable.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"log"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/gtfs"
	"github.com/goeflo/stw-sim/internal/osmrail"
	"github.com/goeflo/stw-sim/internal/report"
	"github.com/goeflo/stw-sim/internal/sim"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

// zipSource implements sim.DataSource backed by the raw files.
type zipSource struct {
	pbf   string
	zip   string
	graph *osmrail.Graph
}

func (s *zipSource) Graph() (*osmrail.Graph, error) {
	if s.graph == nil {
		g, err := osmrail.Build(s.pbf)
		if err != nil {
			return nil, err
		}
		s.graph = g
	}
	return s.graph, nil
}

func (s *zipSource) with(name string, fn func(io.Reader) error) error {
	zr, err := zip.OpenReader(s.zip)
	if err != nil {
		return err
	}
	defer zr.Close()
	return gtfs.WithMember(zr, name, fn)
}

func (s *zipSource) Stops() ([]gtfs.Stop, error) {
	var out []gtfs.Stop
	err := s.with("stops.txt", func(r io.Reader) error { var e error; out, e = gtfs.ReadStops(r); return e })
	return out, err
}

func (s *zipSource) Routes() ([]gtfs.Route, error) {
	var out []gtfs.Route
	err := s.with("routes.txt", func(r io.Reader) error { var e error; out, e = gtfs.ReadRoutes(r); return e })
	return out, err
}

func (s *zipSource) Trips() ([]gtfs.Trip, error) {
	var out []gtfs.Trip
	err := s.with("trips.txt", func(r io.Reader) error { var e error; out, e = gtfs.ReadTrips(r); return e })
	return out, err
}

func (s *zipSource) Calendars() ([]gtfs.Calendar, error) {
	var out []gtfs.Calendar
	err := s.with("calendar.txt", func(r io.Reader) error { var e error; out, e = gtfs.ReadCalendars(r); return e })
	return out, err
}

func (s *zipSource) CalendarDates() ([]gtfs.CalendarDate, error) {
	var out []gtfs.CalendarDate
	err := s.with("calendar_dates.txt", func(r io.Reader) error { var e error; out, e = gtfs.ReadCalendarDates(r); return e })
	return out, err
}

func (s *zipSource) ForEachStopTime(fn func(gtfs.StopTime)) error {
	return s.with("stop_times.txt", func(r io.Reader) error { return gtfs.ForEachStopTime(r, fn) })
}

func main() {
	var (
		osmp    = flag.String("osm", "/tmp/opencode/stw-sim-cache/Darmstadt.osm.pbf", "OSM .osm.pbf with the rail network")
		gtfsz   = flag.String("gtfs", "/tmp/opencode/stw-sim-cache/rv_free.zip", "GTFS .zip feed")
		bbox    = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		maxsnap = flag.Int("maxsnap", 500, "max distance (m) to snap a stop to the track")
		date    = flag.String("date", "2026-12-02", "service date (YYYY-MM-DD)")
		from    = flag.String("from", "00:00", "window start (HH:MM)")
		to      = flag.String("to", "24:00", "window end (HH:MM)")
		binSize = flag.Int("bin", 900, "histogram bin size in seconds")
		out     = flag.String("out", "data/zeitmodell-darmstadt-report.json", "output JSON report")
		geoj    = flag.String("geojson", "data/zeitmodell-snapshot.geojson", "output GeoJSON snapshot")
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

	src := &zipSource{pbf: *osmp, zip: *gtfsz}
	opts := sim.Options{BBox: box, MaxSnap: *maxsnap, Date: *date, From: fromS, To: toS, BinSize: *binSize}
	rep, snap, err := sim.Simulate(src, opts)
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
	fmt.Printf("\nReport:  %s\nGeoJSON: %s\n", *out, *geoj)
}
