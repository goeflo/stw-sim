// Command route is a proof-of-concept that routes GTFS trips over an
// OpenStreetMap rail graph: each stop is snapped to the nearest track node and
// consecutive stops are connected via the shortest path.
//
// It reports how well the schedule can be mapped onto the infrastructure and
// writes a GeoJSON sample for visual inspection.
//
// See docs/routing.md.
package main

import (
	"archive/zip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/gtfs"
	"github.com/goeflo/stw-sim/internal/osmrail"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

type legResult struct {
	path   []int64
	meters float64
	ok     bool
}

type tripSample struct {
	TripID string  `json:"trip_id"`
	Route  string  `json:"route"`
	Stops  int     `json:"stops"`
	KM     float64 `json:"km"`
}

type report struct {
	GeneratedAt string `json:"generated_at"`
	OSMFile     string `json:"osm_file"`
	GTFSFile    string `json:"gtfs_file"`
	BBox        string `json:"bbox"`
	MaxSnapM    int    `json:"max_snap_meters"`

	Graph struct {
		Nodes    int     `json:"nodes"`
		Edges    int     `json:"edges"`
		Largest  int     `json:"largest_component"`
		LargestP float64 `json:"largest_component_pct"`
	} `json:"graph"`

	Stops struct {
		InBBox   int `json:"in_bbox"`
		Mapped   int `json:"mapped"`
		SnapMaxM int `json:"snap_max_meters"`
	} `json:"stops"`

	Trips struct {
		Touching   int `json:"touching_bbox"`
		Considered int `json:"with_area_segment"`
		Routed     int `json:"fully_routed"`
		Partial    int `json:"partial"`
		NoSegment  int `json:"no_area_segment"`
	} `json:"trips"`

	Legs struct {
		Total  int     `json:"total"`
		Routed int     `json:"routed"`
		Rate   float64 `json:"rate_pct"`
	} `json:"legs"`

	Distance struct {
		TotalKM float64 `json:"total_km"`
		AvgKM   float64 `json:"avg_trip_km"`
	} `json:"distance"`

	DistinctPairs int          `json:"distinct_stop_pairs"`
	Samples       []tripSample `json:"samples"`
}

type featureCollection struct {
	Type     string    `json:"type"`
	Features []feature `json:"features"`
}

type feature struct {
	Type       string         `json:"type"`
	Geometry   lineString     `json:"geometry"`
	Properties map[string]any `json:"properties"`
}

type lineString struct {
	Type        string       `json:"type"`
	Coordinates [][2]float64 `json:"coordinates"`
}

func main() {
	var (
		osmp   = flag.String("osm", "/tmp/opencode/stw-sim-cache/Darmstadt.osm.pbf", "OSM .osm.pbf with the rail network")
		gtfsz  = flag.String("gtfs", "/tmp/opencode/stw-sim-cache/rv_free.zip", "GTFS .zip feed")
		bbox   = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		maxmap = flag.Int("maxsnap", 500, "max distance (m) to snap a stop to the track")
		limit  = flag.Int("limit", 0, "max trips to route (0 = all in bbox)")
		out    = flag.String("out", "data/routing-darmstadt-report.json", "output JSON report")
		geoj   = flag.String("geojson", "data/routing-samples.geojson", "output GeoJSON sample")
		gjN    = flag.Int("geojson-trips", 25, "number of trips in the GeoJSON sample")
	)
	flag.Parse()

	box, err := parseBBox(*bbox)
	if err != nil {
		log.Fatalf("bbox: %v", err)
	}

	log.Printf("baue OSM-Gleisgraph aus %s ...", filepath.Base(*osmp))
	g, err := osmrail.Build(*osmp)
	if err != nil {
		log.Fatalf("osmrail: %v", err)
	}
	log.Printf("Graph: %d Knoten, %d Kanten", g.NodeCount(), g.EdgeCount())

	rep, feats, err := route(g, *osmp, *gtfsz, box, *maxmap, *limit, *gjN)
	if err != nil {
		log.Fatalf("route: %v", err)
	}
	rep.BBox = *bbox

	if err := writeJSON(*out, rep); err != nil {
		log.Fatalf("write report: %v", err)
	}
	if err := writeJSON(*geoj, featureCollection{Type: "FeatureCollection", Features: feats}); err != nil {
		log.Fatalf("write geojson: %v", err)
	}

	printSummary(rep)
	fmt.Printf("\nReport:  %s\nGeoJSON: %s\n", *out, *geoj)
}

func route(g *osmrail.Graph, osmFile, gtfsFile string, box geo.BBox, maxSnap, limit, gjN int) (*report, []feature, error) {
	rep := &report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		OSMFile:     filepath.Base(osmFile),
		GTFSFile:    filepath.Base(gtfsFile),
		MaxSnapM:    maxSnap,
	}
	largest, _ := g.LargestComponent()
	rep.Graph.Nodes = g.NodeCount()
	rep.Graph.Edges = g.EdgeCount()
	rep.Graph.Largest = largest
	if n := g.NodeCount(); n > 0 {
		rep.Graph.LargestP = geo.Round(float64(largest)/float64(n)*100, 1)
	}

	zr, err := zip.OpenReader(gtfsFile)
	if err != nil {
		return nil, nil, err
	}
	defer zr.Close()

	// stops
	var stops []gtfs.Stop
	if err := gtfs.WithMember(zr, "stops.txt", func(r io.Reader) error {
		var e error
		stops, e = gtfs.ReadStops(r)
		return e
	}); err != nil {
		return nil, nil, err
	}
	stopByID := make(map[string]gtfs.Stop, len(stops))
	stopInBBox := map[string]bool{}
	for _, s := range stops {
		stopByID[s.ID] = s
		if s.Lat != 0 && box.Contains(geo.Point{Lat: s.Lat, Lon: s.Lon}) {
			stopInBBox[s.ID] = true
		}
	}
	rep.Stops.InBBox = len(stopInBBox)

	// trips + routes for labels
	tripRoute := map[string]string{}
	if err := gtfs.WithMember(zr, "trips.txt", func(r io.Reader) error {
		ts, e := gtfs.ReadTrips(r)
		if e != nil {
			return e
		}
		for _, t := range ts {
			tripRoute[t.ID] = t.RouteID
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	routeName := map[string]string{}
	if err := gtfs.WithMember(zr, "routes.txt", func(r io.Reader) error {
		rs, e := gtfs.ReadRoutes(r)
		if e != nil {
			return e
		}
		for _, rt := range rs {
			name := rt.ShortName
			if name == "" {
				name = rt.LongName
			}
			routeName[rt.ID] = name
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}

	// pass 1: which trips touch the bbox?
	touch := map[string]bool{}
	if err := gtfs.WithMember(zr, "stop_times.txt", func(r io.Reader) error {
		return gtfs.ForEachStopTime(r, func(st gtfs.StopTime) {
			if stopInBBox[st.StopID] {
				touch[st.TripID] = true
			}
		})
	}); err != nil {
		return nil, nil, err
	}

	// pass 2: collect stop sequences for those trips
	tripTimes := map[string][]gtfs.StopTime{}
	if err := gtfs.WithMember(zr, "stop_times.txt", func(r io.Reader) error {
		return gtfs.ForEachStopTime(r, func(st gtfs.StopTime) {
			if touch[st.TripID] {
				tripTimes[st.TripID] = append(tripTimes[st.TripID], st)
			}
		})
	}); err != nil {
		return nil, nil, err
	}

	tripIDs := make([]string, 0, len(tripTimes))
	for id := range tripTimes {
		tripIDs = append(tripIDs, id)
	}
	sort.Strings(tripIDs)
	if limit > 0 && limit < len(tripIDs) {
		tripIDs = tripIDs[:limit]
	}
	rep.Trips.Touching = len(tripIDs)

	// snap stops to nodes (cached)
	nodeOf := map[string]int64{}
	snapDist := map[string]float64{}
	snappedMax := 0.0
	snapStop := func(stopID string) (int64, bool) {
		if id, ok := nodeOf[stopID]; ok {
			return id, true
		}
		s, ok := stopByID[stopID]
		if !ok || s.Lat == 0 {
			nodeOf[stopID] = 0
			return 0, false
		}
		id, d := g.NearestNode(geo.Point{Lat: s.Lat, Lon: s.Lon})
		if d > float64(maxSnap) {
			nodeOf[stopID] = 0
			return 0, false
		}
		nodeOf[stopID] = id
		snapDist[stopID] = d
		if d > snappedMax {
			snappedMax = d
		}
		return id, true
	}

	cache := map[[2]int64]legResult{}
	routeLeg := func(a, b int64) legResult {
		key := [2]int64{a, b}
		if lr, ok := cache[key]; ok {
			return lr
		}
		path, m, ok := g.ShortestPath(a, b)
		lr := legResult{path: path, meters: m, ok: ok}
		cache[key] = lr
		return lr
	}

	totalMeters := 0.0
	routedTrips := 0
	var feats []feature
	for _, tid := range tripIDs {
		times := tripTimes[tid]
		sort.Slice(times, func(i, j int) bool { return times[i].Sequence < times[j].Sequence })

		// Map the ordered stops; "area" marks stops inside the bounding box.
		type mapped struct {
			node int64
			ok   bool
			area bool
		}
		ms := make([]mapped, 0, len(times))
		areaStops := 0
		for _, st := range times {
			id, ok := snapStop(st.StopID)
			area := stopInBBox[st.StopID]
			if area {
				areaStops++
			}
			ms = append(ms, mapped{node: id, ok: ok, area: area})
		}

		hasLeg := false
		failed := false
		var fullPath [][2]float64
		tripMeters := 0.0
		for i := 0; i+1 < len(ms); i++ {
			if !ms[i].area || !ms[i+1].area {
				continue // only legs fully inside the area are meaningful here
			}
			hasLeg = true
			rep.Legs.Total++
			if !ms[i].ok || !ms[i+1].ok {
				failed = true
				continue
			}
			lr := routeLeg(ms[i].node, ms[i+1].node)
			if !lr.ok {
				failed = true
				continue
			}
			rep.Legs.Routed++
			tripMeters += lr.meters
			if len(feats) < gjN {
				for k, nid := range lr.path {
					if i > 0 && k == 0 {
						continue // avoid duplicate join node
					}
					c := g.Coords[nid]
					fullPath = append(fullPath, [2]float64{c.Lon, c.Lat})
				}
			}
		}

		if !hasLeg {
			rep.Trips.NoSegment++
			continue
		}
		rep.Trips.Considered++
		if !failed {
			rep.Trips.Routed++
			routedTrips++
			totalMeters += tripMeters
			if len(feats) < gjN {
				feats = append(feats, feature{
					Type:     "Feature",
					Geometry: lineString{Type: "LineString", Coordinates: fullPath},
					Properties: map[string]any{
						"trip_id": tid,
						"route":   routeName[tripRoute[tid]],
						"stops":   areaStops,
						"km":      geo.Round(tripMeters/1000, 3),
					},
				})
			}
			if len(rep.Samples) < 15 {
				rep.Samples = append(rep.Samples, tripSample{
					TripID: tid,
					Route:  routeName[tripRoute[tid]],
					Stops:  areaStops,
					KM:     geo.Round(tripMeters/1000, 2),
				})
			}
		} else {
			rep.Trips.Partial++
		}
	}

	rep.Legs.Rate = pct(rep.Legs.Routed, rep.Legs.Total)
	rep.Distance.TotalKM = geo.Round(totalMeters/1000, 1)
	if routedTrips > 0 {
		rep.Distance.AvgKM = geo.Round(totalMeters/1000/float64(routedTrips), 2)
	}
	rep.DistinctPairs = len(cache)
	rep.Stops.Mapped = len(snapDist)
	rep.Stops.SnapMaxM = int(snappedMax)

	return rep, feats, nil
}

func printSummary(rep *report) {
	fmt.Println("=== Routing GTFS-Fahrten auf dem OSM-Graph ===")
	fmt.Printf("Graph:       %d Knoten, %d Kanten, größte Komponente %d (%.1f%%)\n",
		rep.Graph.Nodes, rep.Graph.Edges, rep.Graph.Largest, rep.Graph.LargestP)
	fmt.Printf("Halte:       %d im Gebiet, %d auf Gleis gesnappt (max %.0f m)\n",
		rep.Stops.InBBox, rep.Stops.Mapped, float64(rep.Stops.SnapMaxM))
	fmt.Printf("Fahrten:     %d berühren Gebiet\n", rep.Trips.Touching)
	fmt.Printf("  mit Abschnitt im Gebiet: %d\n", rep.Trips.Considered)
	fmt.Printf("    vollständig geroutet:  %d\n", rep.Trips.Routed)
	fmt.Printf("    teilweise:             %d\n", rep.Trips.Partial)
	fmt.Printf("  ohne Abschnitt im Gebiet: %d\n", rep.Trips.NoSegment)
	fmt.Printf("Abschnitte:  %d / %d geroutet (%.1f%%)\n", rep.Legs.Routed, rep.Legs.Total, rep.Legs.Rate)
	fmt.Printf("Distanz:     %.1f km gesamt, Ø %.2f km pro Fahrt\n", rep.Distance.TotalKM, rep.Distance.AvgKM)
	fmt.Printf("verschiedene Halt-Paare (Dijkstra-Cache): %d\n", rep.DistinctPairs)
	if len(rep.Samples) > 0 {
		fmt.Println("--- Beispiel-Fahrten ---")
		for i, s := range rep.Samples {
			if i >= 8 {
				break
			}
			fmt.Printf("  Linie %-6s %2d Halte im Gebiet  %6.2f km  (%s)\n", s.Route, s.Stops, s.KM, s.TripID)
		}
	}
}

// --- helpers ---

func pct(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return geo.Round(float64(a)/float64(b)*100, 1)
}

func parseBBox(s string) (geo.BBox, error) {
	var b geo.BBox
	_, err := fmt.Sscanf(strings.ReplaceAll(s, " ", ""), "%f,%f,%f,%f",
		&b.MinLat, &b.MinLon, &b.MaxLat, &b.MaxLon)
	if err != nil {
		return b, fmt.Errorf("erwartet minLat,minLon,maxLat,maxLon: %w", err)
	}
	return b, nil
}

func writeJSON(path string, v any) error {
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
