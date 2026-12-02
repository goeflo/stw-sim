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

// StopTime is a scheduled stop of a train.
type StopTime struct {
	StopID string
	Arr    int
	Dep    int
}

// Trajectory is a routed trip: geometry plus scheduled stop times.
type Trajectory struct {
	TripID   string
	Route    string
	Times    []StopTime
	D        []float64 // cumulative metres at each stop
	Geom     []geo.Point
	GDist    []float64 // cumulative metres at each geometry vertex
	KM       float64
	FirstDep int
	LastArr  int
}

// CumAt returns the travelled distance (metres) at time t (seconds).
func (tr *Trajectory) CumAt(t int) float64 {
	n := len(tr.Times)
	if n == 0 {
		return 0
	}
	if t <= tr.Times[0].Dep {
		return tr.D[0]
	}
	if t >= tr.Times[n-1].Arr {
		return tr.D[n-1]
	}
	for i := 0; i+1 < n; i++ {
		if t < tr.Times[i+1].Arr {
			if t <= tr.Times[i].Dep {
				return tr.D[i]
			}
			dur := tr.Times[i+1].Arr - tr.Times[i].Dep
			if dur <= 0 {
				return tr.D[i+1]
			}
			frac := float64(t-tr.Times[i].Dep) / float64(dur)
			return tr.D[i] + frac*(tr.D[i+1]-tr.D[i])
		}
	}
	return tr.D[n-1]
}

// Pos returns the position at travelled distance d (metres).
func (tr *Trajectory) Pos(d float64) geo.Point {
	g := tr.Geom
	if len(g) == 0 {
		return geo.Point{}
	}
	if d <= 0 {
		return g[0]
	}
	if d >= tr.GDist[len(tr.GDist)-1] {
		return g[len(g)-1]
	}
	for j := 0; j+1 < len(tr.GDist); j++ {
		if d <= tr.GDist[j+1] {
			seg := tr.GDist[j+1] - tr.GDist[j]
			if seg <= 0 {
				return g[j]
			}
			f := (d - tr.GDist[j]) / seg
			return geo.Point{
				Lat: g[j].Lat + f*(g[j+1].Lat-g[j].Lat),
				Lon: g[j].Lon + f*(g[j+1].Lon-g[j].Lon),
			}
		}
	}
	return g[len(g)-1]
}

// SpeedAt returns the scheduled speed (km/h) of the segment containing t.
func (tr *Trajectory) SpeedAt(t int) float64 {
	n := len(tr.Times)
	for i := 0; i+1 < n; i++ {
		if t >= tr.Times[i].Dep && t <= tr.Times[i+1].Arr {
			dur := tr.Times[i+1].Arr - tr.Times[i].Dep
			if dur <= 0 {
				return 0
			}
			return (tr.D[i+1] - tr.D[i]) / float64(dur) * 3.6
		}
	}
	return 0
}

// Active reports whether the train is running at time t.
func (tr *Trajectory) Active(t int) bool { return tr.FirstDep <= t && t <= tr.LastArr }

// BuildStats summarises the trajectory build.
type BuildStats struct {
	StopsInBBox   int
	TripsTouching int
	TripsActive   int
	Routed        int
	NoSegment     int
	Skipped       int
}

// Build loads the data source and routes all active trips of the given date.
func Build(ds DataSource, opts Options) ([]Trajectory, BuildStats, error) {
	var st BuildStats
	g, err := ds.Graph()
	if err != nil {
		return nil, st, err
	}
	stops, err := ds.Stops()
	if err != nil {
		return nil, st, err
	}
	routes, err := ds.Routes()
	if err != nil {
		return nil, st, err
	}
	trips, err := ds.Trips()
	if err != nil {
		return nil, st, err
	}
	calendars, err := ds.Calendars()
	if err != nil {
		return nil, st, err
	}
	calDates, err := ds.CalendarDates()
	if err != nil {
		return nil, st, err
	}

	stopByID := make(map[string]gtfs.Stop, len(stops))
	stopInBBox := map[string]bool{}
	for _, s := range stops {
		stopByID[s.ID] = s
		if s.Lat != 0 && opts.BBox.Contains(geo.Point{Lat: s.Lat, Lon: s.Lon}) {
			stopInBBox[s.ID] = true
		}
	}
	st.StopsInBBox = len(stopInBBox)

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
		return nil, st, err
	}

	touch := map[string]bool{}
	if err := ds.ForEachStopTime(func(s gtfs.StopTime) {
		if stopInBBox[s.StopID] {
			touch[s.TripID] = true
		}
	}); err != nil {
		return nil, st, err
	}
	st.TripsTouching = len(touch)

	wanted := map[string]bool{}
	for tid := range touch {
		if active[tripService[tid]] {
			wanted[tid] = true
		}
	}
	st.TripsActive = len(wanted)

	tripTimes := map[string][]gtfs.StopTime{}
	if err := ds.ForEachStopTime(func(s gtfs.StopTime) {
		if wanted[s.TripID] {
			tripTimes[s.TripID] = append(tripTimes[s.TripID], s)
		}
	}); err != nil {
		return nil, st, err
	}

	rt := routing.New(g, float64(opts.MaxSnap))
	trajs := make([]Trajectory, 0, len(tripTimes))
	ids := make([]string, 0, len(tripTimes))
	for id := range tripTimes {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, tid := range ids {
		all := tripTimes[tid]
		sort.Slice(all, func(i, j int) bool { return all[i].Sequence < all[j].Sequence })
		var ts []gtfs.StopTime
		for _, s := range all {
			if stopInBBox[s.StopID] {
				ts = append(ts, s)
			}
		}
		if len(ts) < 2 {
			st.NoSegment++
			continue
		}
		tr := Trajectory{TripID: tid, Route: routeName[tripRoute[tid]]}
		okAll := true
		var geom []geo.Point
		var gdist []float64
		D := make([]float64, len(ts))
		for i, s := range ts {
			arr, _ := ParseHMS(s.Arrival)
			dep, _ := ParseHMS(s.Departure)
			tr.Times = append(tr.Times, StopTime{StopID: s.StopID, Arr: arr, Dep: dep})
			stp := stopByID[s.StopID]
			if stp.Lat == 0 {
				okAll = false
				break
			}
			node, ok := rt.Snap(geo.Point{Lat: stp.Lat, Lon: stp.Lon})
			if !ok {
				okAll = false
				break
			}
			if i == 0 {
				geom = append(geom, geo.Point{Lat: stp.Lat, Lon: stp.Lon})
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
		if !okAll || len(tr.Times) != len(ts) {
			st.Skipped++
			continue
		}
		tr.D = D
		tr.Geom = geom
		tr.GDist = gdist
		tr.KM = D[len(D)-1] / 1000
		tr.FirstDep = tr.Times[0].Dep
		tr.LastArr = tr.Times[len(tr.Times)-1].Arr
		trajs = append(trajs, tr)
	}
	st.Routed = len(trajs)
	return trajs, st, nil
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

// SnapshotAt returns the trains active at time t.
func SnapshotAt(trajs []Trajectory, t int) Snapshot {
	out := Snapshot{Time: FmtHM(t)}
	for i := range trajs {
		tr := &trajs[i]
		if tr.Active(t) {
			p := tr.Pos(tr.CumAt(t))
			out.Trains = append(out.Trains, TrainPos{
				TripID: tr.TripID, Route: tr.Route,
				Lat: geo.Round(p.Lat, 6), Lon: geo.Round(p.Lon, 6),
				Kmh: geo.Round(tr.SpeedAt(t), 1),
			})
		}
	}
	out.Count = len(out.Trains)
	return out
}

// Simulate runs the time model and produces a summary report.
func Simulate(ds DataSource, opts Options) (*Report, func(timeSec int) Snapshot, error) {
	trajs, st, err := Build(ds, opts)
	if err != nil {
		return nil, nil, err
	}
	rep := &Report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Date:        opts.Date,
		From:        FmtHM(opts.From),
		To:          FmtHM(opts.To),
	}
	rep.Load.StopsInBBox = st.StopsInBBox
	rep.Load.TripsTouching = st.TripsTouching
	rep.Load.TripsActive = st.TripsActive
	rep.Load.Routed = st.Routed
	rep.Load.NoSegment = st.NoSegment
	rep.Load.Skipped = st.Skipped

	speeds := []float64{}
	trainKm := 0.0
	for i := range trajs {
		tr := &trajs[i]
		if dur := tr.LastArr - tr.FirstDep; dur > 0 {
			speeds = append(speeds, tr.KM/float64(dur)*3600)
		}
		if tr.LastArr >= opts.From && tr.FirstDep <= opts.To {
			trainKm += tr.KM
		}
	}

	for t := opts.From; t < opts.To; t += opts.BinSize {
		count := 0
		for i := range trajs {
			if trajs[i].Active(t) {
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
	rep.Distance.TrainKm = geo.Round(trainKm, 1)

	snap := func(t int) Snapshot { return SnapshotAt(trajs, t) }
	rep.Snapshot = snap(opts.From)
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
