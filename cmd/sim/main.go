// Command sim is a proof-of-concept time model for the stw-sim project.
//
// It routes GTFS trips over the OSM rail graph and moves them along their
// route according to the timetable (stop_times). It reports how many trains
// are active over time and writes a GeoJSON snapshot of train positions.
//
// See docs/zeitmodell.md.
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
	"strconv"
	"strings"
	"time"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/gtfs"
	"github.com/goeflo/stw-sim/internal/osmrail"
	routing "github.com/goeflo/stw-sim/internal/route"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

type stopTime struct {
	stopID string
	arr    int
	dep    int
	seq    int
}

type traj struct {
	tripID   string
	route    string
	times    []stopTime
	D        []float64 // cumulative metres at each stop
	geom     []geo.Point
	gdist    []float64
	km       float64
	firstDep int
	lastArr  int
}

func (tr *traj) cumAt(t int) float64 {
	n := len(tr.times)
	if t <= tr.times[0].dep {
		return tr.D[0]
	}
	if t >= tr.times[n-1].arr {
		return tr.D[n-1]
	}
	for i := 0; i+1 < n; i++ {
		if t < tr.times[i+1].arr {
			if t <= tr.times[i].dep {
				return tr.D[i]
			}
			dur := tr.times[i+1].arr - tr.times[i].dep
			if dur <= 0 {
				return tr.D[i+1]
			}
			frac := float64(t-tr.times[i].dep) / float64(dur)
			return tr.D[i] + frac*(tr.D[i+1]-tr.D[i])
		}
	}
	return tr.D[n-1]
}

func (tr *traj) pos(d float64) geo.Point {
	g := tr.geom
	if d <= 0 || len(g) == 0 {
		return g[0]
	}
	if d >= tr.gdist[len(tr.gdist)-1] {
		return g[len(g)-1]
	}
	for j := 0; j+1 < len(tr.gdist); j++ {
		if d <= tr.gdist[j+1] {
			seg := tr.gdist[j+1] - tr.gdist[j]
			if seg <= 0 {
				return g[j]
			}
			f := (d - tr.gdist[j]) / seg
			return geo.Point{
				Lat: g[j].Lat + f*(g[j+1].Lat-g[j].Lat),
				Lon: g[j].Lon + f*(g[j+1].Lon-g[j].Lon),
			}
		}
	}
	return g[len(g)-1]
}

// speedAt returns the scheduled speed (km/h) of the segment containing t.
func (tr *traj) speedAt(t int) float64 {
	n := len(tr.times)
	for i := 0; i+1 < n; i++ {
		if t >= tr.times[i].dep && t <= tr.times[i+1].arr {
			dur := tr.times[i+1].arr - tr.times[i].dep
			if dur <= 0 {
				return 0
			}
			return (tr.D[i+1] - tr.D[i]) / float64(dur) * 3.6
		}
	}
	return 0
}

type bin struct {
	Time  string `json:"time"`
	Count int    `json:"count"`
}

type trainPos struct {
	TripID string  `json:"trip_id"`
	Route  string  `json:"route"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Kmh    float64 `json:"kmh"`
}

type report struct {
	GeneratedAt string `json:"generated_at"`
	Date        string `json:"date"`
	From        string `json:"from"`
	To          string `json:"to"`
	BBox        string `json:"bbox"`

	Load struct {
		StopsInBBox   int `json:"stops_in_bbox"`
		TripsTouching int `json:"trips_touching_bbox"`
		TripsActive   int `json:"trips_active_on_date"`
		Routed        int `json:"routed"`
		NoSegment     int `json:"no_area_segment"`
		Skipped       int `json:"skipped_no_route"`
	} `json:"load"`

	Active struct {
		Bins []bin   `json:"bins"`
		Peak bin     `json:"peak"`
		Mean float64 `json:"mean"`
	} `json:"active"`

	Speed struct {
		AvgKmh float64 `json:"avg_kmh"`
		P50Kmh float64 `json:"p50_kmh"`
		P90Kmh float64 `json:"p90_kmh"`
	} `json:"speed"`

	Distance struct {
		TrainKm float64 `json:"train_km"`
	} `json:"distance"`

	Snapshot struct {
		Time   string     `json:"time"`
		Count  int        `json:"count"`
		Trains []trainPos `json:"trains"`
	} `json:"snapshot"`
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

	box, err := parseBBox(*bbox)
	if err != nil {
		log.Fatalf("bbox: %v", err)
	}
	fromS, err := parseHM(*from)
	if err != nil {
		log.Fatalf("from: %v", err)
	}
	toS, err := parseHM(*to)
	if err != nil {
		log.Fatalf("to: %v", err)
	}
	if toS <= fromS {
		log.Fatalf("window invalid: from >= to")
	}

	log.Printf("baue OSM-Gleisgraph aus %s ...", filepath.Base(*osmp))
	g, err := osmrail.Build(*osmp)
	if err != nil {
		log.Fatalf("osmrail: %v", err)
	}
	log.Printf("Graph: %d Knoten, %d Kanten", g.NodeCount(), g.EdgeCount())

	rep, snaps, err := simulate(g, *osmp, *gtfsz, box, *maxsnap, *date, fromS, toS, *binSize)
	if err != nil {
		log.Fatalf("simulate: %v", err)
	}
	rep.BBox = *bbox

	// snapshot time
	snapT := rep.Active.Peak
	if *snapAt != "" {
		s, err := parseHM(*snapAt)
		if err != nil {
			log.Fatalf("snapshot: %v", err)
		}
		snapT = bin{Time: fmtHM(s)}
	}
	rep.Snapshot = snaps(snapT)
	rep.Snapshot.Time = snapT.Time

	if err := writeJSON(*out, rep); err != nil {
		log.Fatalf("write report: %v", err)
	}
	fc := featureCollection{Type: "FeatureCollection"}
	for _, t := range rep.Snapshot.Trains {
		fc.Features = append(fc.Features, feature{
			Type:       "Feature",
			Geometry:   pointGeometry{Type: "Point", Coordinates: [2]float64{t.Lon, t.Lat}},
			Properties: map[string]any{"trip_id": t.TripID, "route": t.Route, "kmh": t.Kmh},
		})
	}
	if err := writeJSON(*geoj, fc); err != nil {
		log.Fatalf("write geojson: %v", err)
	}

	printSummary(rep)
	fmt.Printf("\nReport:  %s\nGeoJSON: %s\n", *out, *geoj)
}

func simulate(g *osmrail.Graph, osmFile, gtfsFile string, box geo.BBox, maxSnap int, date string, fromS, toS, binSize int) (*report, func(bin) reportSnapshot, error) {
	rep := &report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Date:        date,
		From:        fmtHM(fromS),
		To:          fmtHM(toS),
	}

	zr, err := zip.OpenReader(gtfsFile)
	if err != nil {
		return nil, nil, err
	}
	defer zr.Close()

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
	rep.Load.StopsInBBox = len(stopInBBox)

	tripService := map[string]string{}
	if err := gtfs.WithMember(zr, "trips.txt", func(r io.Reader) error {
		ts, e := gtfs.ReadTrips(r)
		if e != nil {
			return e
		}
		for _, t := range ts {
			tripService[t.ID] = t.ServiceID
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
			n := rt.ShortName
			if n == "" {
				n = rt.LongName
			}
			routeName[rt.ID] = n
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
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

	active, err := activeServices(zr, date)
	if err != nil {
		return nil, nil, err
	}

	// pass 1: trips touching the bbox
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
	rep.Load.TripsTouching = len(touch)

	// filter to active services
	wanted := map[string]bool{}
	for tid := range touch {
		if active[tripService[tid]] {
			wanted[tid] = true
		}
	}
	rep.Load.TripsActive = len(wanted)

	// pass 2: collect stop_times for wanted trips
	tripTimes := map[string][]gtfs.StopTime{}
	if err := gtfs.WithMember(zr, "stop_times.txt", func(r io.Reader) error {
		return gtfs.ForEachStopTime(r, func(st gtfs.StopTime) {
			if wanted[st.TripID] {
				tripTimes[st.TripID] = append(tripTimes[st.TripID], st)
			}
		})
	}); err != nil {
		return nil, nil, err
	}

	rt := routing.New(g, float64(maxSnap))
	trajs := make([]*traj, 0, len(tripTimes))
	speeds := []float64{}
	trainKm := 0.0

	ids := make([]string, 0, len(tripTimes))
	for id := range tripTimes {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, tid := range ids {
		all := tripTimes[tid]
		sort.Slice(all, func(i, j int) bool { return all[i].Sequence < all[j].Sequence })
		// Keep only the stops inside the area; the trip is simulated on the
		// portion that lies within the extract.
		var times []gtfs.StopTime
		for _, st := range all {
			if stopInBBox[st.StopID] {
				times = append(times, st)
			}
		}
		if len(times) < 2 {
			rep.Load.NoSegment++
			continue
		}
		tr := &traj{tripID: tid, route: routeName[tripRoute[tid]]}
		okAll := true
		var geom []geo.Point
		var gdist []float64
		D := make([]float64, len(times))
		for i, st := range times {
			arr, _ := parseHMS(st.Arrival)
			dep, _ := parseHMS(st.Departure)
			tr.times = append(tr.times, stopTime{stopID: st.StopID, arr: arr, dep: dep, seq: st.Sequence})
			s := stopByID[st.StopID]
			if s.Lat == 0 {
				okAll = false
				break
			}
			node, ok := rt.Snap(geo.Point{Lat: s.Lat, Lon: s.Lon})
			if !ok {
				okAll = false
				break
			}
			if i == 0 {
				geom = append(geom, geo.Point{Lat: s.Lat, Lon: s.Lon})
				gdist = append(gdist, 0)
			} else {
				prev := stopByID[times[i-1].StopID]
				pnode, _ := rt.Snap(geo.Point{Lat: prev.Lat, Lon: prev.Lon})
				leg, ok := rt.Leg(pnode, node)
				if !ok {
					okAll = false
					break
				}
				D[i] = D[i-1] + leg.Meters
				for k, nid := range leg.Path {
					if k == 0 {
						continue // skip join node
					}
					c := g.Coords[nid]
					d := gdist[len(gdist)-1] + geo.Haversine(geom[len(geom)-1], c)
					geom = append(geom, c)
					gdist = append(gdist, d)
				}
			}
		}
		if !okAll || len(tr.times) < 2 {
			rep.Load.Skipped++
			continue
		}
		tr.D = D
		tr.geom = geom
		tr.gdist = gdist
		tr.km = D[len(D)-1] / 1000
		tr.firstDep = tr.times[0].dep
		tr.lastArr = tr.times[len(tr.times)-1].arr
		trajs = append(trajs, tr)
		if dur := tr.lastArr - tr.firstDep; dur > 0 {
			speeds = append(speeds, tr.km/float64(dur)*3600)
		}
	}
	rep.Load.Routed = len(trajs)

	// histogram of active trains
	bins := []bin{}
	for t := fromS; t < toS; t += binSize {
		count := 0
		for _, tr := range trajs {
			if tr.firstDep <= t && t <= tr.lastArr {
				count++
			}
		}
		bins = append(bins, bin{Time: fmtHM(t), Count: count})
	}
	rep.Active.Bins = bins
	peak := bin{}
	mean := 0.0
	for _, b := range bins {
		mean += float64(b.Count)
		if b.Count > peak.Count {
			peak = b
		}
	}
	if len(bins) > 0 {
		mean /= float64(len(bins))
	}
	rep.Active.Peak = peak
	rep.Active.Mean = geo.Round(mean, 1)

	// speed stats
	sort.Float64s(speeds)
	if len(speeds) > 0 {
		rep.Speed.AvgKmh = geo.Round(meanF(speeds), 1)
		rep.Speed.P50Kmh = geo.Round(percentile(speeds, 0.50), 1)
		rep.Speed.P90Kmh = geo.Round(percentile(speeds, 0.90), 1)
	}

	// train-km within window
	for _, tr := range trajs {
		if tr.lastArr >= fromS && tr.firstDep <= toS {
			trainKm += tr.km
		}
	}
	rep.Distance.TrainKm = geo.Round(trainKm, 1)

	snaps := func(b bin) reportSnapshot {
		out := reportSnapshot{Time: b.Time}
		t, _ := parseHM(b.Time)
		for _, tr := range trajs {
			if tr.firstDep <= t && t <= tr.lastArr {
				p := tr.pos(tr.cumAt(t))
				out.Trains = append(out.Trains, trainPos{
					TripID: tr.tripID, Route: tr.route,
					Lat: geo.Round(p.Lat, 6), Lon: geo.Round(p.Lon, 6),
					Kmh: geo.Round(tr.speedAt(t), 1),
				})
			}
		}
		out.Count = len(out.Trains)
		return out
	}

	return rep, snaps, nil
}

// activeServices returns the set of service_ids active on the given date.
func activeServices(zr *zip.ReadCloser, date string) (map[string]bool, error) {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("date: %w", err)
	}
	ymd := strings.ReplaceAll(date, "-", "")
	wd := (int(d.Weekday()) + 6) % 7 // Monday=0 .. Sunday=6

	active := map[string]bool{}
	if err := gtfs.WithMember(zr, "calendar.txt", func(r io.Reader) error {
		cs, e := gtfs.ReadCalendars(r)
		if e != nil {
			return e
		}
		for _, c := range cs {
			if ymd >= c.StartDate && ymd <= c.EndDate && c.Weekday[wd] {
				active[c.ServiceID] = true
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := gtfs.WithMember(zr, "calendar_dates.txt", func(r io.Reader) error {
		cds, e := gtfs.ReadCalendarDates(r)
		if e != nil {
			return e
		}
		for _, cd := range cds {
			if cd.Date != ymd {
				continue
			}
			switch cd.ExceptionType {
			case "1":
				active[cd.ServiceID] = true
			case "2":
				delete(active, cd.ServiceID)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return active, nil
}

// --- output types ---

type reportSnapshot = struct {
	Time   string     `json:"time"`
	Count  int        `json:"count"`
	Trains []trainPos `json:"trains"`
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

// --- helpers ---

func printSummary(rep *report) {
	fmt.Println("=== Zeitmodell: Züge nach Fahrplan ===")
	fmt.Printf("Datum:        %s, Fenster %s–%s\n", rep.Date, rep.From, rep.To)
	fmt.Printf("Halte:        %d im Gebiet\n", rep.Load.StopsInBBox)
	fmt.Printf("Fahrten:      %d berühren Gebiet, %d am Datum aktiv, %d geroutet (%d ohne Abschnitt, %d nicht routbar)\n",
		rep.Load.TripsTouching, rep.Load.TripsActive, rep.Load.Routed, rep.Load.NoSegment, rep.Load.Skipped)
	fmt.Printf("Gleichzeitig: Ø %.1f Züge, Spitze %d um %s\n", rep.Active.Mean, rep.Active.Peak.Count, rep.Active.Peak.Time)
	fmt.Printf("Ø Geschw.:    %.1f km/h (P50 %.1f, P90 %.1f)\n", rep.Speed.AvgKmh, rep.Speed.P50Kmh, rep.Speed.P90Kmh)
	fmt.Printf("Zug-km:       %.1f km (im Fenster)\n", rep.Distance.TrainKm)
	fmt.Printf("Snapshot:     %s mit %d Zügen\n", rep.Snapshot.Time, rep.Snapshot.Count)
	fmt.Println("--- Tagesprofil (Auszug, Züge gleichzeitig) ---")
	for i, b := range rep.Active.Bins {
		if i%4 != 0 {
			continue
		}
		fmt.Printf("  %s  %s%d\n", b.Time, strings.Repeat("|", b.Count/2), b.Count)
	}
}

func meanF(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(p * float64(len(sorted)-1))
	return sorted[i]
}

func parseHMS(s string) (int, bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, e1 := strconv.Atoi(parts[0])
	m, e2 := strconv.Atoi(parts[1])
	sec, e3 := strconv.Atoi(parts[2])
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, false
	}
	return h*3600 + m*60 + sec, true
}

// parseHM parses "HH:MM" (or "HH:MM:SS") into seconds.
func parseHM(s string) (int, error) {
	if strings.Count(s, ":") == 1 {
		s += ":00"
	}
	v, ok := parseHMS(s)
	if !ok {
		return 0, fmt.Errorf("erwartet HH:MM, bekam %q", s)
	}
	return v, nil
}

func fmtHM(sec int) string {
	return fmt.Sprintf("%02d:%02d", sec/3600, (sec%3600)/60)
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
