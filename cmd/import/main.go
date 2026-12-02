// Command import is a proof-of-concept OSM importer for the stw-sim project.
//
// It downloads (or reuses) an OpenStreetMap .osm.pbf extract for a test area
// (default: Darmstadt), extracts railway infrastructure (tracks, switches,
// signals, signal boxes, stations), builds a routable graph from the tracks
// and reports data-quality metrics as JSON.
//
// The goal is to prove that the data pipeline is feasible and to make data
// quality measurable (see docs/datenquellen.md, decision D7).
package main

import (
	"context"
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

	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"
)

const defaultURL = "https://download.bbbike.org/osm/bbbike/Darmstadt/Darmstadt.osm.pbf"

type latlon struct {
	Lat float64
	Lon float64
}

// entity is a lightweight, serialisable OSM element for the report.
type entity struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}

type report struct {
	GeneratedAt string `json:"generated_at"`
	Source      string `json:"source"`
	InputFile   string `json:"input_file"`

	Counts struct {
		RailWays       int `json:"rail_ways"`
		LightRailWays  int `json:"light_rail_ways"`
		SubwayWays     int `json:"subway_ways"`
		TramWays       int `json:"tram_ways"`
		Switches       int `json:"switches"`
		Signals        int `json:"signals"`
		SignalBoxes    int `json:"signal_boxes"`
		Stations       int `json:"stations"`
		Halts          int `json:"halts"`
		LevelCrossings int `json:"level_crossings"`
	} `json:"counts"`

	TrackKm float64 `json:"track_km"`

	Graph struct {
		Nodes      int     `json:"nodes"`
		Edges      int     `json:"edges"`
		Components int     `json:"components"`
		Largest    int     `json:"largest_component_nodes"`
		LargestPct float64 `json:"largest_component_pct"`
	} `json:"graph"`

	Quality struct {
		SwitchesOnGraph int     `json:"switches_on_graph"`
		SignalsOnGraph  int     `json:"signals_on_graph"`
		SwitchDensity   float64 `json:"switches_per_100km"`
		SignalDensity   float64 `json:"signals_per_100km"`
	} `json:"quality"`

	Stations    []entity `json:"stations"`
	SignalBoxes []entity `json:"signal_boxes"`
}

func main() {
	var (
		url    = flag.String("url", defaultURL, "download URL for the .osm.pbf extract")
		input  = flag.String("input", "", "path to an existing .osm.pbf (skips download)")
		cache  = flag.String("cache", "/tmp/opencode/stw-sim-cache", "cache directory for downloads")
		out    = flag.String("out", "data/darmstadt-report.json", "output JSON report path")
		report = flag.Bool("verbose", false, "verbose logging")
	)
	flag.Parse()

	path, err := ensureInput(*input, *url, *cache, *report)
	if err != nil {
		log.Fatalf("fetch input: %v", err)
	}

	rep, err := analyse(path, *url)
	if err != nil {
		log.Fatalf("analyse: %v", err)
	}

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

func ensureInput(input, url, cache string, verbose bool) (string, error) {
	if input != "" {
		return input, nil
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(cache, filepath.Base(url))
	if fi, err := os.Stat(dest); err == nil && fi.Size() > 0 {
		log.Printf("verwende vorhandenen Extrakt: %s (%d MB)", dest, fi.Size()/1_000_000)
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

// analyse scans the PBF once, collecting railway elements and building the graph.
func analyse(path, source string) (*report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := osmpbf.New(context.Background(), f, runtime.NumCPU())
	defer scanner.Close()

	coords := make(map[int64]latlon)      // all node coords
	railwardNodes := make(map[int64]bool) // node ids part of a rail way
	railWays := make([][]int64, 0, 4096)  // node id sequences of "rail" ways
	switchNodes := make(map[int64]bool)   // railway=switch
	signalNodes := make(map[int64]bool)   // railway=signal
	signalBoxes := make([]entity, 0, 64)  // railway=signal_box
	stations := make([]entity, 0, 64)     // railway=station
	halts := make([]entity, 0, 64)        // railway=halt
	levelCrossings := 0

	var counts struct {
		rail, lightRail, subway, tram int
	}

	for scanner.Scan() {
		switch o := scanner.Object().(type) {
		case *osm.Node:
			coords[int64(o.ID)] = latlon{o.Lat, o.Lon}
			if r := o.Tags.Find("railway"); r != "" {
				name := o.Tags.Find("name")
				switch r {
				case "switch":
					switchNodes[int64(o.ID)] = true
				case "signal":
					signalNodes[int64(o.ID)] = true
				case "signal_box":
					signalBoxes = append(signalBoxes, entity{int64(o.ID), "signal_box", name})
				case "station":
					stations = append(stations, entity{int64(o.ID), "station", name})
				case "halt":
					halts = append(halts, entity{int64(o.ID), "halt", name})
				case "level_crossing":
					levelCrossings++
				}
			}
		case *osm.Way:
			r := o.Tags.Find("railway")
			switch r {
			case "rail":
				seq := make([]int64, 0, len(o.Nodes))
				for _, wn := range o.Nodes {
					seq = append(seq, int64(wn.ID))
					railwardNodes[int64(wn.ID)] = true
				}
				railWays = append(railWays, seq)
				counts.rail++
			case "light_rail":
				counts.lightRail++
			case "subway":
				counts.subway++
			case "tram":
				counts.tram++
			case "signal_box":
				signalBoxes = append(signalBoxes, entity{int64(o.ID), "signal_box", o.Tags.Find("name")})
			case "station":
				stations = append(stations, entity{int64(o.ID), "station", o.Tags.Find("name")})
			case "halt":
				halts = append(halts, entity{int64(o.ID), "halt", o.Tags.Find("name")})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	rep := &report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Source:      source,
		InputFile:   filepath.Base(path),
	}
	rep.Counts.RailWays = counts.rail
	rep.Counts.LightRailWays = counts.lightRail
	rep.Counts.SubwayWays = counts.subway
	rep.Counts.TramWays = counts.tram
	rep.Counts.Switches = len(switchNodes)
	rep.Counts.Signals = len(signalNodes)
	rep.Counts.SignalBoxes = len(signalBoxes)
	rep.Counts.Stations = len(stations)
	rep.Counts.Halts = len(halts)
	rep.Counts.LevelCrossings = levelCrossings

	// Build graph + measure track length.
	dsu := newDSU()
	nodeSet := make(map[int64]bool)
	edges := 0
	var trackMeters float64
	for _, seq := range railWays {
		for i := 0; i < len(seq); i++ {
			nodeSet[seq[i]] = true
			if i == 0 {
				continue
			}
			a, b := seq[i-1], seq[i]
			pa, okA := coords[a]
			pb, okB := coords[b]
			if okA && okB {
				trackMeters += haversine(pa, pb)
			}
			dsu.union(a, b)
			edges++
		}
	}
	rep.TrackKm = round(trackMeters/1000, 1)
	rep.Graph.Nodes = len(nodeSet)
	rep.Graph.Edges = edges

	roots := make(map[int64]int)
	largest := 0
	for n := range nodeSet {
		r := dsu.find(n)
		roots[r]++
		if roots[r] > largest {
			largest = roots[r]
		}
	}
	rep.Graph.Components = len(roots)
	rep.Graph.Largest = largest
	if len(nodeSet) > 0 {
		rep.Graph.LargestPct = round(float64(largest)/float64(len(nodeSet))*100, 1)
	}

	// Quality: how many switches/signals sit on a mapped rail node.
	onGraph := 0
	for id := range switchNodes {
		if nodeSet[id] {
			onGraph++
		}
	}
	rep.Quality.SwitchesOnGraph = onGraph
	onGraph = 0
	for id := range signalNodes {
		if nodeSet[id] {
			onGraph++
		}
	}
	rep.Quality.SignalsOnGraph = onGraph
	if rep.TrackKm > 0 {
		rep.Quality.SwitchDensity = round(float64(rep.Counts.Switches)/rep.TrackKm*100, 1)
		rep.Quality.SignalDensity = round(float64(rep.Counts.Signals)/rep.TrackKm*100, 1)
	}

	sort.Slice(stations, func(i, j int) bool { return stations[i].Name < stations[j].Name })
	sort.Slice(signalBoxes, func(i, j int) bool { return signalBoxes[i].Name < signalBoxes[j].Name })
	rep.Stations = stations
	rep.SignalBoxes = signalBoxes

	return rep, nil
}

func printSummary(rep *report) {
	fmt.Println("=== OSM-Import (Machbarkeitsnachweis) ===")
	fmt.Printf("Quelle:       %s\n", rep.Source)
	fmt.Printf("Extrakt:      %s\n", rep.InputFile)
	fmt.Printf("Gleise (rail): %d Ways,  %.1f km Streckennetz\n", rep.Counts.RailWays, rep.TrackKm)
	fmt.Printf("Weichen:      %d\n", rep.Counts.Switches)
	fmt.Printf("Signale:      %d\n", rep.Counts.Signals)
	fmt.Printf("Stellwerke:   %d (signal_box)\n", rep.Counts.SignalBoxes)
	fmt.Printf("Bahnhöfe:     %d station, %d halt\n", rep.Counts.Stations, rep.Counts.Halts)
	fmt.Printf("Bahnübergänge:%d\n", rep.Counts.LevelCrossings)
	fmt.Println("--- Graph ---")
	fmt.Printf("Knoten: %d, Kanten: %d, Zusammenhangskomponenten: %d (größte: %d = %.1f%%)\n",
		rep.Graph.Nodes, rep.Graph.Edges, rep.Graph.Components, rep.Graph.Largest, rep.Graph.LargestPct)
	fmt.Println("--- Datenqualität ---")
	fmt.Printf("Weichen auf Gleisgraph: %d/%d,  Signale auf Gleisgraph: %d/%d\n",
		rep.Quality.SwitchesOnGraph, rep.Counts.Switches, rep.Quality.SignalsOnGraph, rep.Counts.Signals)
	fmt.Printf("Dichte: %.1f Weichen / 100 km, %.1f Signale / 100 km\n",
		rep.Quality.SwitchDensity, rep.Quality.SignalDensity)

	if names := sampleNames(rep.Stations, 12); len(names) > 0 {
		fmt.Printf("Bahnhöfe (Auszug): %s\n", strings.Join(names, ", "))
	}
}

func sampleNames(es []entity, n int) []string {
	names := make([]string, 0, len(es))
	for _, e := range es {
		if e.Name != "" {
			names = append(names, e.Name)
		}
	}
	sort.Strings(names)
	if len(names) > n {
		names = names[:n]
	}
	return names
}

// --- helpers ---

func haversine(a, b latlon) float64 {
	const r = 6371000.0
	rad := math.Pi / 180
	dLat := (b.Lat - a.Lat) * rad
	dLon := (b.Lon - a.Lon) * rad
	la1 := a.Lat * rad
	la2 := b.Lat * rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(la1)*math.Cos(la2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Sqrt(h))
}

func round(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

type dsu struct{ parent map[int64]int64 }

func newDSU() *dsu { return &dsu{parent: make(map[int64]int64)} }

func (d *dsu) find(x int64) int64 {
	if _, ok := d.parent[x]; !ok {
		d.parent[x] = x
		return x
	}
	root := x
	for {
		p := d.parent[root]
		if p == root {
			break
		}
		root = p
	}
	for x != root {
		p := d.parent[x]
		d.parent[x] = root
		x = p
	}
	return root
}

func (d *dsu) union(a, b int64) {
	ra, rb := d.find(a), d.find(b)
	if ra != rb {
		d.parent[ra] = rb
	}
}
