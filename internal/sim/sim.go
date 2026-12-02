// Package sim implements the time model: it routes GTFS trips over an OSM rail
// graph and moves trains along their route according to the timetable. Data is
// provided through a DataSource so it can come from files or a database.
package sim

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/gtfs"
	"github.com/goeflo/stw-sim/internal/osmrail"
	routing "github.com/goeflo/stw-sim/internal/route"
)

// DataSource provides the simulation inputs.
type DataSource interface {
	Graph() (*osmrail.Graph, error)
	Stops() ([]gtfs.Stop, error)
	Routes() ([]gtfs.Route, error)
	Trips() ([]gtfs.Trip, error)
	Calendars() ([]gtfs.Calendar, error)
	CalendarDates() ([]gtfs.CalendarDate, error)
	ForEachStopTime(func(gtfs.StopTime)) error
}

// Options configures a simulation run.
type Options struct {
	BBox    geo.BBox
	MaxSnap int
	Date    string
	From    int // seconds
	To      int // seconds
	BinSize int // seconds
}

// Bin is a histogram bucket of concurrent trains.
type Bin struct {
	Time  string `json:"time"`
	Count int    `json:"count"`
}

// TrainPos is a train position at a snapshot time.
type TrainPos struct {
	TripID string  `json:"trip_id"`
	Route  string  `json:"route"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Kmh    float64 `json:"kmh"`
}

// Snapshot is the set of active trains at one time.
type Snapshot struct {
	Time   string     `json:"time"`
	Count  int        `json:"count"`
	Trains []TrainPos `json:"trains"`
}

// Report is the simulation result.
type Report struct {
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
		Bins []Bin   `json:"bins"`
		Peak Bin     `json:"peak"`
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

	Snapshot Snapshot `json:"snapshot"`
}

type stopTime struct {
	stopID string
	arr    int
	dep    int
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

// Simulate runs the time model against the given data source.
func Simulate(ds DataSource, opts Options) (*Report, func(timeSec int) Snapshot, error) {
	g, err := ds.Graph()
	if err != nil {
		return nil, nil, err
	}
	stops, err := ds.Stops()
	if err != nil {
		return nil, nil, err
	}
	routes, err := ds.Routes()
	if err != nil {
		return nil, nil, err
	}
	trips, err := ds.Trips()
	if err != nil {
		return nil, nil, err
	}
	calendars, err := ds.Calendars()
	if err != nil {
		return nil, nil, err
	}
	calDates, err := ds.CalendarDates()
	if err != nil {
		return nil, nil, err
	}

	rep := &Report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Date:        opts.Date,
		From:        FmtHM(opts.From),
		To:          FmtHM(opts.To),
	}

	stopByID := make(map[string]gtfs.Stop, len(stops))
	stopInBBox := map[string]bool{}
	for _, s := range stops {
		stopByID[s.ID] = s
		if s.Lat != 0 && opts.BBox.Contains(geo.Point{Lat: s.Lat, Lon: s.Lon}) {
			stopInBBox[s.ID] = true
		}
	}
	rep.Load.StopsInBBox = len(stopInBBox)

	routeName := map[string]string{}
	for _, rt := range routes {
		n := rt.ShortName
		if n == "" {
			n = rt.LongName
		}
		routeName[rt.ID] = n
	}
	tripService := map[string]string{}
	tripRoute := map[string]string{}
	for _, t := range trips {
		tripService[t.ID] = t.ServiceID
		tripRoute[t.ID] = t.RouteID
	}

	active, err := activeServices(calendars, calDates, opts.Date)
	if err != nil {
		return nil, nil, err
	}

	// pass 1: trips touching the bbox
	touch := map[string]bool{}
	if err := ds.ForEachStopTime(func(st gtfs.StopTime) {
		if stopInBBox[st.StopID] {
			touch[st.TripID] = true
		}
	}); err != nil {
		return nil, nil, err
	}
	rep.Load.TripsTouching = len(touch)

	wanted := map[string]bool{}
	for tid := range touch {
		if active[tripService[tid]] {
			wanted[tid] = true
		}
	}
	rep.Load.TripsActive = len(wanted)

	// pass 2: collect stop_times for wanted trips
	tripTimes := map[string][]gtfs.StopTime{}
	if err := ds.ForEachStopTime(func(st gtfs.StopTime) {
		if wanted[st.TripID] {
			tripTimes[st.TripID] = append(tripTimes[st.TripID], st)
		}
	}); err != nil {
		return nil, nil, err
	}

	rt := routing.New(g, float64(opts.MaxSnap))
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
		var ts []gtfs.StopTime
		for _, st := range all {
			if stopInBBox[st.StopID] {
				ts = append(ts, st)
			}
		}
		if len(ts) < 2 {
			rep.Load.NoSegment++
			continue
		}
		tr := &traj{tripID: tid, route: routeName[tripRoute[tid]]}
		okAll := true
		var geom []geo.Point
		var gdist []float64
		D := make([]float64, len(ts))
		for i, st := range ts {
			arr, _ := ParseHMS(st.Arrival)
			dep, _ := ParseHMS(st.Departure)
			tr.times = append(tr.times, stopTime{stopID: st.StopID, arr: arr, dep: dep})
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
				continue
			}
			prev := stopByID[ts[i-1].StopID]
			pnode, _ := rt.Snap(geo.Point{Lat: prev.Lat, Lon: prev.Lon})
			leg, ok := rt.Leg(pnode, node)
			if !ok {
				okAll = false
				break
			}
			D[i] = D[i-1] + leg.Meters
			for k, nid := range leg.Path {
				if k == 0 {
					continue
				}
				c := g.Coords[nid]
				d := gdist[len(gdist)-1] + geo.Haversine(geom[len(geom)-1], c)
				geom = append(geom, c)
				gdist = append(gdist, d)
			}
		}
		if !okAll || len(tr.times) != len(ts) {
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

	// histogram
	for t := opts.From; t < opts.To; t += opts.BinSize {
		count := 0
		for _, tr := range trajs {
			if tr.firstDep <= t && t <= tr.lastArr {
				count++
			}
		}
		rep.Active.Bins = append(rep.Active.Bins, Bin{Time: FmtHM(t), Count: count})
	}
	peak := Bin{}
	mean := 0.0
	for _, b := range rep.Active.Bins {
		mean += float64(b.Count)
		if b.Count > peak.Count {
			peak = b
		}
	}
	if len(rep.Active.Bins) > 0 {
		mean /= float64(len(rep.Active.Bins))
	}
	rep.Active.Peak = peak
	rep.Active.Mean = geo.Round(mean, 1)

	sort.Float64s(speeds)
	if len(speeds) > 0 {
		rep.Speed.AvgKmh = geo.Round(meanF(speeds), 1)
		rep.Speed.P50Kmh = geo.Round(percentile(speeds, 0.50), 1)
		rep.Speed.P90Kmh = geo.Round(percentile(speeds, 0.90), 1)
	}
	for _, tr := range trajs {
		if tr.lastArr >= opts.From && tr.firstDep <= opts.To {
			trainKm += tr.km
		}
	}
	rep.Distance.TrainKm = geo.Round(trainKm, 1)

	snap := func(timeSec int) Snapshot {
		out := Snapshot{Time: FmtHM(timeSec)}
		for _, tr := range trajs {
			if tr.firstDep <= timeSec && timeSec <= tr.lastArr {
				p := tr.pos(tr.cumAt(timeSec))
				out.Trains = append(out.Trains, TrainPos{
					TripID: tr.tripID, Route: tr.route,
					Lat: geo.Round(p.Lat, 6), Lon: geo.Round(p.Lon, 6),
					Kmh: geo.Round(tr.speedAt(timeSec), 1),
				})
			}
		}
		out.Count = len(out.Trains)
		return out
	}

	return rep, snap, nil
}

// activeServices returns service_ids active on a date.
func activeServices(calendars []gtfs.Calendar, calDates []gtfs.CalendarDate, date string) (map[string]bool, error) {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("date: %w", err)
	}
	ymd := strings.ReplaceAll(date, "-", "")
	wd := (int(d.Weekday()) + 6) % 7
	active := map[string]bool{}
	for _, c := range calendars {
		if ymd >= c.StartDate && ymd <= c.EndDate && c.Weekday[wd] {
			active[c.ServiceID] = true
		}
	}
	for _, cd := range calDates {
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
	return active, nil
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
	return sorted[int(p*float64(len(sorted)-1))]
}

// ParseHMS parses "HH:MM:SS" into seconds (hours may exceed 23).
func ParseHMS(s string) (int, bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, e1 := atoi(parts[0])
	m, e2 := atoi(parts[1])
	sec, e3 := atoi(parts[2])
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, false
	}
	return h*3600 + m*60 + sec, true
}

// ParseHM parses "HH:MM" (or "HH:MM:SS") into seconds.
func ParseHM(s string) (int, error) {
	if strings.Count(s, ":") == 1 {
		s += ":00"
	}
	v, ok := ParseHMS(s)
	if !ok {
		return 0, fmt.Errorf("erwartet HH:MM, bekam %q", s)
	}
	return v, nil
}

// FmtHM formats seconds as "HH:MM".
func FmtHM(sec int) string {
	return fmt.Sprintf("%02d:%02d", sec/3600, (sec%3600)/60)
}

func atoi(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not a number: %q", s)
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}
