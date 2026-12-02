// Command gtfs is a proof-of-concept GTFS importer for the stw-sim project.
//
// It downloads (or reuses) a GTFS feed, filters it to a bounding box (default:
// Darmstadt), reports timetable metrics and optionally matches the stops
// against an OpenStreetMap rail graph to measure data linkage quality.
//
// See docs/fahrplandaten.md.
package main

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/gtfs"
	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"
)

const defaultURL = "https://download.gtfs.de/germany/rv_free/latest.zip"
const defaultBBox = "49.78,8.55,49.96,8.80" // minLat,minLon,maxLat,maxLon (Darmstadt)

type stopStat struct {
	Name       string `json:"name"`
	Departures int    `json:"departures"`
}

type osmMatch struct {
	OSMFile string         `json:"osm_file"`
	Total   int            `json:"stops_total"`
	Buckets map[string]int `json:"distance_buckets"`
}

type report struct {
	GeneratedAt string            `json:"generated_at"`
	Source      string            `json:"source"`
	FeedInfo    map[string]string `json:"feed_info"`
	ServiceFrom string            `json:"service_from"`
	ServiceTo   string            `json:"service_to"`
	BBox        string            `json:"bbox"`

	Counts struct {
		StopsTotal  int `json:"stops_total"`
		StopsInBBox int `json:"stops_in_bbox"`
		RoutesTotal int `json:"routes_total"`
		RoutesBBox  int `json:"routes_in_bbox"`
		TripsTotal  int `json:"trips_total"`
		TripsBBox   int `json:"trips_in_bbox"`
	} `json:"counts"`

	Agencies []string   `json:"agencies_in_bbox"`
	TopStops []stopStat `json:"top_stops_by_departures"`
	OSM      *osmMatch  `json:"osm_match,omitempty"`
}

func main() {
	var (
		url   = flag.String("url", defaultURL, "download URL for the GTFS feed")
		input = flag.String("input", "", "path to an existing GTFS .zip (skips download)")
		cache = flag.String("cache", "/tmp/opencode/stw-sim-cache", "cache directory for downloads")
		out   = flag.String("out", "data/gtfs-darmstadt-report.json", "output JSON report path")
		bbox  = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		osmp  = flag.String("osm", "/tmp/opencode/stw-sim-cache/Darmstadt.osm.pbf", "OSM .osm.pbf for stop/track matching (optional)")
	)
	flag.Parse()

	box, err := parseBBox(*bbox)
	if err != nil {
		log.Fatalf("bbox: %v", err)
	}

	zipPath, err := ensureInput(*input, *url, *cache)
	if err != nil {
		log.Fatalf("fetch input: %v", err)
	}

	rep, err := analyse(zipPath, *url, box, *osmp)
	if err != nil {
		log.Fatalf("analyse: %v", err)
	}
	rep.BBox = *bbox

	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		log.Fatalf("mkdir: %v", err)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatalf("create report: %v", err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		log.Fatalf("write report: %v", err)
	}

	printSummary(rep)
	fmt.Printf("\nJSON-Report geschrieben: %s\n", *out)
}

func ensureInput(input, url, cache string) (string, error) {
	if input != "" {
		return input, nil
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(cache, "rv_free.zip")
	if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
		log.Printf("verwende vorhandenen Feed: %s (%d MB)", dest, fi.Size()/1_000_000)
		return dest, nil
	}
	log.Printf("lade %s ...", url)
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status: %s", resp.Status)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, resp.Body)
	f.Close()
	if err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	log.Printf("heruntergeladen: %s (%d MB)", dest, n/1_000_000)
	return dest, nil
}

func analyse(zipPath, source string, box geo.BBox, pbfPath string) (*report, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	rep := &report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Source:      source,
		FeedInfo:    map[string]string{},
	}

	// feed_info
	if r, err := member(zr, "feed_info.txt"); err == nil {
		rep.FeedInfo = readKV(r)
		r.Close()
	}

	// stops
	var stops []gtfs.Stop
	if err := withMember(zr, "stops.txt", func(r io.Reader) error {
		var e error
		stops, e = gtfs.ReadStops(r)
		return e
	}); err != nil {
		return nil, err
	}
	rep.Counts.StopsTotal = len(stops)

	stopByID := make(map[string]gtfs.Stop, len(stops))
	stopInBBox := make(map[string]bool)
	var bboxStops []gtfs.Stop
	for _, s := range stops {
		stopByID[s.ID] = s
		if s.Lat != 0 && box.Contains(geo.Point{Lat: s.Lat, Lon: s.Lon}) {
			stopInBBox[s.ID] = true
			bboxStops = append(bboxStops, s)
		}
	}
	rep.Counts.StopsInBBox = len(stopInBBox)

	// routes
	routeByID := map[string]gtfs.Route{}
	if err := withMember(zr, "routes.txt", func(r io.Reader) error {
		rs, e := gtfs.ReadRoutes(r)
		if e != nil {
			return e
		}
		rep.Counts.RoutesTotal = len(rs)
		for _, rt := range rs {
			routeByID[rt.ID] = rt
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// agencies
	agencyByID := map[string]string{}
	if r, err := member(zr, "agency.txt"); err == nil {
		agencyByID, _ = gtfs.ReadAgencies(r)
		r.Close()
	}

	// trips
	tripRoute := map[string]string{}
	if err := withMember(zr, "trips.txt", func(r io.Reader) error {
		ts, e := gtfs.ReadTrips(r)
		if e != nil {
			return e
		}
		rep.Counts.TripsTotal = len(ts)
		for _, t := range ts {
			tripRoute[t.ID] = t.RouteID
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// calendar (service period)
	if err := withMember(zr, "calendar.txt", func(r io.Reader) error {
		cs, e := gtfs.ReadCalendars(r)
		if e != nil {
			return e
		}
		from, to := "", ""
		for _, c := range cs {
			if from == "" || c.StartDate < from {
				from = c.StartDate
			}
			if c.EndDate > to {
				to = c.EndDate
			}
		}
		rep.ServiceFrom, rep.ServiceTo = from, to
		return nil
	}); err != nil {
		return nil, err
	}

	// stop_times: aggregate
	tripInBBox := map[string]bool{}
	routeInBBox := map[string]bool{}
	departures := map[string]int{}
	if err := withMember(zr, "stop_times.txt", func(r io.Reader) error {
		return gtfs.ForEachStopTime(r, func(st gtfs.StopTime) {
			if !stopInBBox[st.StopID] {
				return
			}
			tripInBBox[st.TripID] = true
			departures[st.StopID]++
			if rid, ok := tripRoute[st.TripID]; ok {
				routeInBBox[rid] = true
			}
		})
	}); err != nil {
		return nil, err
	}
	rep.Counts.TripsBBox = len(tripInBBox)
	rep.Counts.RoutesBBox = len(routeInBBox)

	// agencies serving the bbox
	agencySet := map[string]bool{}
	for rid := range routeInBBox {
		if a, ok := routeByID[rid]; ok {
			agencySet[agencyByID[a.AgencyID]] = true
		}
	}
	for name := range agencySet {
		if name != "" {
			rep.Agencies = append(rep.Agencies, name)
		}
	}
	sort.Strings(rep.Agencies)

	// top stops by departures
	type sc struct {
		name string
		n    int
	}
	var top []sc
	for sid, n := range departures {
		top = append(top, sc{stopByID[sid].Name, n})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].n != top[j].n {
			return top[i].n > top[j].n
		}
		return top[i].name < top[j].name
	})
	for i, s := range top {
		if i >= 15 {
			break
		}
		rep.TopStops = append(rep.TopStops, stopStat{Name: s.name, Departures: s.n})
	}

	// Optional: match stops against the OSM rail graph.
	if pbfPath != "" {
		if _, err := os.Stat(pbfPath); err == nil {
			if m, err := matchOSM(pbfPath, bboxStops); err != nil {
				log.Printf("OSM-Matching übersprungen: %v", err)
			} else {
				rep.OSM = m
			}
		} else {
			log.Printf("OSM-Matching übersprungen (Datei fehlt: %s)", pbfPath)
		}
	}

	return rep, nil
}

// matchOSM measures how well GTFS stops line up with OSM rail nodes.
func matchOSM(pbfPath string, stops []gtfs.Stop) (*osmMatch, error) {
	nodes, err := railNodes(pbfPath)
	if err != nil {
		return nil, err
	}
	m := &osmMatch{
		OSMFile: filepath.Base(pbfPath),
		Total:   len(stops),
		Buckets: map[string]int{"<=25m": 0, "<=50m": 0, "<=100m": 0, "<=200m": 0, "<=500m": 0, ">500m": 0},
	}
	if len(nodes) == 0 {
		return m, nil
	}
	for _, s := range stops {
		p := geo.Point{Lat: s.Lat, Lon: s.Lon}
		best := math.Inf(1)
		for _, n := range nodes {
			if d := geo.Haversine(p, n); d < best {
				best = d
			}
		}
		switch {
		case best <= 25:
			m.Buckets["<=25m"]++
		case best <= 50:
			m.Buckets["<=50m"]++
		case best <= 100:
			m.Buckets["<=100m"]++
		case best <= 200:
			m.Buckets["<=200m"]++
		case best <= 500:
			m.Buckets["<=500m"]++
		default:
			m.Buckets[">500m"]++
		}
	}
	return m, nil
}

// railNodes returns the coordinates of all nodes that are part of a rail way.
func railNodes(pbfPath string) ([]geo.Point, error) {
	f, err := os.Open(pbfPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := osmpbf.New(context.Background(), f, runtime.NumCPU())
	defer sc.Close()

	coords := map[int64]geo.Point{}
	railNodes := map[int64]bool{}
	for sc.Scan() {
		switch o := sc.Object().(type) {
		case *osm.Node:
			coords[int64(o.ID)] = geo.Point{Lat: o.Lat, Lon: o.Lon}
		case *osm.Way:
			if o.Tags.Find("railway") == "rail" {
				for _, wn := range o.Nodes {
					railNodes[int64(wn.ID)] = true
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	out := make([]geo.Point, 0, len(railNodes))
	for id := range railNodes {
		if p, ok := coords[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func printSummary(rep *report) {
	fmt.Println("=== GTFS-Import (Machbarkeitsnachweis) ===")
	fmt.Printf("Quelle:        %s\n", rep.Source)
	if v := rep.FeedInfo["feed_version"]; v != "" {
		fmt.Printf("Feed-Version:  %s\n", v)
	}
	fmt.Printf("Gültigkeit:    %s – %s\n", rep.ServiceFrom, rep.ServiceTo)
	fmt.Printf("BBox:          %s\n", rep.BBox)
	fmt.Printf("Halte:         %d gesamt, %d im Gebiet\n", rep.Counts.StopsTotal, rep.Counts.StopsInBBox)
	fmt.Printf("Linien:        %d gesamt, %d im Gebiet\n", rep.Counts.RoutesTotal, rep.Counts.RoutesBBox)
	fmt.Printf("Fahrten:       %d gesamt, %d im Gebiet\n", rep.Counts.TripsTotal, rep.Counts.TripsBBox)
	if len(rep.Agencies) > 0 {
		fmt.Printf("Betreiber:     %s\n", strings.Join(rep.Agencies, ", "))
	}
	fmt.Println("--- Top-Halte (Abfahrten) ---")
	for i, s := range rep.TopStops {
		if i >= 10 {
			break
		}
		fmt.Printf("  %-32s %d\n", s.Name, s.Departures)
	}
	if rep.OSM != nil {
		fmt.Println("--- OSM-Zuordnung (nächster Gleisknoten) ---")
		fmt.Printf("Halte im Gebiet: %d\n", rep.OSM.Total)
		for _, k := range []string{"<=25m", "<=50m", "<=100m", "<=200m", "<=500m", ">500m"} {
			fmt.Printf("  %-6s %d\n", k, rep.OSM.Buckets[k])
		}
	}
}

// --- helpers ---

func parseBBox(s string) (geo.BBox, error) {
	var b geo.BBox
	_, err := fmt.Sscanf(strings.ReplaceAll(s, " ", ""), "%f,%f,%f,%f",
		&b.MinLat, &b.MinLon, &b.MaxLat, &b.MaxLon)
	if err != nil {
		return b, fmt.Errorf("erwartet minLat,minLon,maxLat,maxLon: %w", err)
	}
	return b, nil
}

func member(zr *zip.ReadCloser, name string) (io.ReadCloser, error) {
	for _, f := range zr.File {
		if f.Name == name {
			return f.Open()
		}
	}
	return nil, fmt.Errorf("member %q not found", name)
}

func withMember(zr *zip.ReadCloser, name string, fn func(io.Reader) error) error {
	r, err := member(zr, name)
	if err != nil {
		return err
	}
	defer r.Close()
	return fn(r)
}

func readKV(r io.Reader) map[string]string {
	m := map[string]string{}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	head, err := cr.Read()
	if err != nil {
		return m
	}
	rec, err := cr.Read()
	if err != nil {
		return m
	}
	for i, h := range head {
		if i < len(rec) {
			m[strings.TrimSpace(h)] = strings.TrimSpace(rec[i])
		}
	}
	return m
}
