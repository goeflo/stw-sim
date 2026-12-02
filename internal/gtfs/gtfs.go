// Package gtfs contains a minimal GTFS (static) reader used by the import
// proof-of-concept. It only parses the files needed for the analysis and is
// intentionally small.
package gtfs

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// Stop is a row of stops.txt.
type Stop struct {
	ID           string
	Name         string
	Parent       string
	LocationType string
	Lat          float64
	Lon          float64
}

// Route is a row of routes.txt.
type Route struct {
	ID        string
	ShortName string
	LongName  string
	AgencyID  string
	Type      string
}

// Trip is a row of trips.txt.
type Trip struct {
	ID        string
	RouteID   string
	ServiceID string
}

// Calendar is a row of calendar.txt.
type Calendar struct {
	ServiceID string
	StartDate string
	EndDate   string
	Weekday   [7]bool // Monday (0) .. Sunday (6)
}

// CalendarDate is a row of calendar_dates.txt.
type CalendarDate struct {
	ServiceID     string
	Date          string
	ExceptionType string // 1 = added, 2 = removed
}

// StopTime is a row of stop_times.txt.
type StopTime struct {
	TripID    string
	StopID    string
	Arrival   string
	Departure string
	Sequence  int
}

func newReader(r io.Reader) *csv.Reader {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.TrimLeadingSpace = true
	cr.ReuseRecord = true
	return cr
}

func index(head []string) map[string]int {
	m := make(map[string]int, len(head))
	for i, h := range head {
		m[h] = i
	}
	return m
}

func get(rec []string, idx map[string]int, name string) string {
	if i, ok := idx[name]; ok && i < len(rec) {
		return rec[i]
	}
	return ""
}

// ReadStops parses stops.txt.
func ReadStops(r io.Reader) ([]Stop, error) {
	cr := newReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idx := index(head)
	var out []Stop
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		lat, _ := strconv.ParseFloat(get(rec, idx, "stop_lat"), 64)
		lon, _ := strconv.ParseFloat(get(rec, idx, "stop_lon"), 64)
		out = append(out, Stop{
			ID:           get(rec, idx, "stop_id"),
			Name:         get(rec, idx, "stop_name"),
			Parent:       get(rec, idx, "parent_station"),
			LocationType: get(rec, idx, "location_type"),
			Lat:          lat,
			Lon:          lon,
		})
	}
	return out, nil
}

// ReadRoutes parses routes.txt.
func ReadRoutes(r io.Reader) ([]Route, error) {
	cr := newReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idx := index(head)
	var out []Route
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Route{
			ID:        get(rec, idx, "route_id"),
			ShortName: get(rec, idx, "route_short_name"),
			LongName:  get(rec, idx, "route_long_name"),
			AgencyID:  get(rec, idx, "agency_id"),
			Type:      get(rec, idx, "route_type"),
		})
	}
	return out, nil
}

// ReadTrips parses trips.txt.
func ReadTrips(r io.Reader) ([]Trip, error) {
	cr := newReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idx := index(head)
	var out []Trip
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Trip{
			ID:        get(rec, idx, "trip_id"),
			RouteID:   get(rec, idx, "route_id"),
			ServiceID: get(rec, idx, "service_id"),
		})
	}
	return out, nil
}

// ReadCalendars parses calendar.txt.
func ReadCalendars(r io.Reader) ([]Calendar, error) {
	cr := newReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idx := index(head)
	var out []Calendar
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Calendar{
			ServiceID: get(rec, idx, "service_id"),
			StartDate: get(rec, idx, "start_date"),
			EndDate:   get(rec, idx, "end_date"),
			Weekday: [7]bool{
				get(rec, idx, "monday") == "1",
				get(rec, idx, "tuesday") == "1",
				get(rec, idx, "wednesday") == "1",
				get(rec, idx, "thursday") == "1",
				get(rec, idx, "friday") == "1",
				get(rec, idx, "saturday") == "1",
				get(rec, idx, "sunday") == "1",
			},
		})
	}
	return out, nil
}

// ReadCalendarDates parses calendar_dates.txt.
func ReadCalendarDates(r io.Reader) ([]CalendarDate, error) {
	cr := newReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idx := index(head)
	var out []CalendarDate
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, CalendarDate{
			ServiceID:     get(rec, idx, "service_id"),
			Date:          get(rec, idx, "date"),
			ExceptionType: get(rec, idx, "exception_type"),
		})
	}
	return out, nil
}

// ForEachStopTime streams stop_times.txt, calling fn for every row.
func ForEachStopTime(r io.Reader, fn func(StopTime)) error {
	cr := newReader(r)
	head, err := cr.Read()
	if err != nil {
		return err
	}
	idx := index(head)
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		seq, _ := strconv.Atoi(get(rec, idx, "stop_sequence"))
		fn(StopTime{
			TripID:    get(rec, idx, "trip_id"),
			StopID:    get(rec, idx, "stop_id"),
			Arrival:   get(rec, idx, "arrival_time"),
			Departure: get(rec, idx, "departure_time"),
			Sequence:  seq,
		})
	}
	return nil
}

// ReadAgencies parses agency.txt into a map agency_id -> name.
func ReadAgencies(r io.Reader) (map[string]string, error) {
	cr := newReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, err
	}
	idx := index(head)
	out := map[string]string{}
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		out[get(rec, idx, "agency_id")] = get(rec, idx, "agency_name")
	}
	return out, nil
}

// Member opens a file inside a GTFS zip archive.
func Member(zr *zip.ReadCloser, name string) (io.ReadCloser, error) {
	for _, f := range zr.File {
		if f.Name == name {
			return f.Open()
		}
	}
	return nil, fmt.Errorf("gtfs member %q not found", name)
}

// WithMember opens a member and passes its reader to fn.
func WithMember(zr *zip.ReadCloser, name string, fn func(io.Reader) error) error {
	r, err := Member(zr, name)
	if err != nil {
		return err
	}
	defer r.Close()
	return fn(r)
}
