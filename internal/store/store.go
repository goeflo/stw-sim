// Package store provides SQLite persistence for stw-sim: the rail graph, the
// timetable and the OSM elements are imported once and then served to the
// simulation from the database.
package store

import (
	"archive/zip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/gtfs"
	"github.com/goeflo/stw-sim/internal/osmrail"
	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"

	_ "modernc.org/sqlite"
)

type reader = io.Reader

type zipReader struct{ *zip.ReadCloser }

func zipOpen(path string) (*zipReader, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	return &zipReader{zr}, nil
}

func (z *zipReader) with(name string, fn func(io.Reader) error) error {
	return gtfs.WithMember(z.ReadCloser, name, fn)
}

// DB wraps a SQLite database.
type DB struct {
	*sql.DB
	path string
}

// Open opens (and migrates) a SQLite database at path.
func Open(path string) (*DB, error) {
	sdb, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	sdb.SetMaxOpenConns(1) // SQLite is single-writer
	if _, err := sdb.Exec(`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;`); err != nil {
		return nil, err
	}
	db := &DB{DB: sdb, path: path}
	if err := db.migrate(); err != nil {
		return nil, err
	}
	return db, nil
}

// Path returns the database file path.
func (db *DB) Path() string { return db.path }

func (db *DB) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT);

CREATE TABLE IF NOT EXISTS rail_nodes (id INTEGER PRIMARY KEY, lat REAL NOT NULL, lon REAL NOT NULL);
CREATE TABLE IF NOT EXISTS rail_edges (from_id INTEGER NOT NULL, to_id INTEGER NOT NULL, meters REAL NOT NULL);
CREATE INDEX IF NOT EXISTS idx_rail_edges_from ON rail_edges(from_id);

CREATE TABLE IF NOT EXISTS elements (osm_id INTEGER PRIMARY KEY, kind TEXT NOT NULL, lat REAL, lon REAL, name TEXT, subtype TEXT);
CREATE INDEX IF NOT EXISTS idx_elements_kind ON elements(kind);

CREATE TABLE IF NOT EXISTS stops (stop_id TEXT PRIMARY KEY, name TEXT, lat REAL, lon REAL, parent TEXT);
CREATE TABLE IF NOT EXISTS routes (route_id TEXT PRIMARY KEY, short_name TEXT, long_name TEXT, agency_id TEXT, type TEXT);
CREATE TABLE IF NOT EXISTS trips (trip_id TEXT PRIMARY KEY, route_id TEXT, service_id TEXT);
CREATE INDEX IF NOT EXISTS idx_trips_service ON trips(service_id);
CREATE TABLE IF NOT EXISTS calendar (service_id TEXT PRIMARY KEY, mon INT, tue INT, wed INT, thu INT, fri INT, sat INT, sun INT, start_date TEXT, end_date TEXT);
CREATE TABLE IF NOT EXISTS calendar_dates (service_id TEXT, date TEXT, exception_type TEXT);
CREATE TABLE IF NOT EXISTS stop_times (trip_id TEXT, seq INTEGER, stop_id TEXT, arr INTEGER, dep INTEGER);
CREATE INDEX IF NOT EXISTS idx_stop_times_trip ON stop_times(trip_id);
`
	_, err := db.Exec(schema)
	if err != nil {
		return err
	}
	return db.ensureColumn("elements", "subtype", "TEXT")
}

// ensureColumn adds a column to a table if it does not exist yet (simple
// forward migration for early PoCs).
func (db *DB) ensureColumn(table, col, def string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == col {
			return nil
		}
	}
	_, err = db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + col + ` ` + def)
	return err
}

// Meta returns a metadata value.
func (db *DB) Meta(key string) (string, error) {
	var v string
	err := db.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

// SetMeta writes a metadata value.
func (db *DB) SetMeta(key, value string) error {
	_, err := db.Exec(`INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// Stats summarises the database contents.
type Stats struct {
	RailNodes      int   `json:"rail_nodes"`
	RailEdges      int   `json:"rail_edges"`
	Elements       int   `json:"elements"`
	Stops          int   `json:"stops"`
	Routes         int   `json:"routes"`
	Trips          int   `json:"trips"`
	StopTimes      int   `json:"stop_times"`
	FileBytes      int64 `json:"file_bytes"`
	ImportedAtUnix int64 `json:"imported_at_unix"`
}

// Stats reads row counts.
func (db *DB) Stats() (Stats, error) {
	var s Stats
	count := func(table string) (int, error) {
		var n int
		err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n)
		return n, err
	}
	var err error
	if s.RailNodes, err = count("rail_nodes"); err != nil {
		return s, err
	}
	if s.RailEdges, err = count("rail_edges"); err != nil {
		return s, err
	}
	if s.Elements, err = count("elements"); err != nil {
		return s, err
	}
	if s.Stops, err = count("stops"); err != nil {
		return s, err
	}
	if s.Routes, err = count("routes"); err != nil {
		return s, err
	}
	if s.Trips, err = count("trips"); err != nil {
		return s, err
	}
	if s.StopTimes, err = count("stop_times"); err != nil {
		return s, err
	}
	if fi, err := os.Stat(db.path); err == nil {
		s.FileBytes = fi.Size()
	}
	if v, _ := db.Meta("imported_at_unix"); v != "" {
		s.ImportedAtUnix, _ = strconv.ParseInt(v, 10, 64)
	}
	return s, nil
}

// ImportOptions controls what is written to the database.
type ImportOptions struct {
	PBF     string
	GTFSZip string
	BBox    geo.BBox
	Full    bool // if false, only trips touching BBox are imported
}

// Import populates the database from an OSM extract and a GTFS feed.
func (db *DB) Import(opts ImportOptions) error {
	if err := db.importGraph(opts.PBF); err != nil {
		return fmt.Errorf("graph: %w", err)
	}
	if err := db.importElements(opts.PBF); err != nil {
		return fmt.Errorf("elements: %w", err)
	}
	if err := db.importGTFS(opts.GTFSZip, opts.BBox, opts.Full); err != nil {
		return fmt.Errorf("gtfs: %w", err)
	}
	_ = db.SetMeta("imported_at_unix", strconv.FormatInt(time.Now().Unix(), 10))
	_ = db.SetMeta("pbf", opts.PBF)
	_ = db.SetMeta("gtfs_zip", opts.GTFSZip)
	return nil
}

func (db *DB) importGraph(pbf string) error {
	g, err := osmrail.Build(pbf)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM rail_nodes; DELETE FROM rail_edges;`); err != nil {
		return err
	}
	ni, err := tx.Prepare(`INSERT INTO rail_nodes(id,lat,lon) VALUES(?,?,?)`)
	if err != nil {
		return err
	}
	defer ni.Close()
	for id, c := range g.Coords {
		if _, err := ni.Exec(id, c.Lat, c.Lon); err != nil {
			return err
		}
	}
	ei, err := tx.Prepare(`INSERT INTO rail_edges(from_id,to_id,meters) VALUES(?,?,?)`)
	if err != nil {
		return err
	}
	defer ei.Close()
	seen := map[[2]int64]bool{}
	for from, es := range g.Adj {
		for _, e := range es {
			k := [2]int64{from, e.To}
			if seen[k] {
				continue
			}
			seen[k] = true
			if _, err := ei.Exec(from, e.To, e.Meters); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

type osmElement struct {
	id      int64
	kind    string
	lat     float64
	lon     float64
	name    string
	subtype string
}

// classifySignal returns the OSM signal sub-type (main/distant/combined).
func classifySignal(tags osm.Tags) string {
	switch {
	case tags.Find("railway:signal:main") != "":
		return "main"
	case tags.Find("railway:signal:distant") != "":
		return "distant"
	case tags.Find("railway:signal:combined") != "":
		return "combined"
	}
	return ""
}

func (db *DB) importElements(pbf string) error {
	els, err := scanElements(pbf)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM elements;`); err != nil {
		return err
	}
	st, err := tx.Prepare(`INSERT INTO elements(osm_id,kind,lat,lon,name,subtype) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer st.Close()
	for _, e := range els {
		if _, err := st.Exec(e.id, e.kind, e.lat, e.lon, e.name, e.subtype); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanElements(pbf string) ([]osmElement, error) {
	f, err := os.Open(pbf)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := osmpbf.New(context.Background(), f, runtime.NumCPU())
	defer sc.Close()
	var out []osmElement
	for sc.Scan() {
		o, ok := sc.Object().(*osm.Node)
		if !ok {
			continue
		}
		r := o.Tags.Find("railway")
		switch r {
		case "switch", "signal", "signal_box", "station", "halt", "level_crossing":
			sub := ""
			if r == "signal" {
				sub = classifySignal(o.Tags)
			}
			out = append(out, osmElement{int64(o.ID), r, o.Lat, o.Lon, o.Tags.Find("name"), sub})
		}
	}
	return out, sc.Err()
}

func (db *DB) importGTFS(zipPath string, box geo.BBox, full bool) error {
	zr, err := zipOpen(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	// stops
	var stops []gtfs.Stop
	if err := zr.with("stops.txt", func(r reader) error {
		var e error
		stops, e = gtfs.ReadStops(r)
		return e
	}); err != nil {
		return err
	}
	stopInBBox := map[string]bool{}
	for _, s := range stops {
		if s.Lat != 0 && box.Contains(geo.Point{Lat: s.Lat, Lon: s.Lon}) {
			stopInBBox[s.ID] = true
		}
	}

	// determine trips to keep
	keepTrip := map[string]bool{}
	if err := zr.with("stop_times.txt", func(r reader) error {
		return gtfs.ForEachStopTime(r, func(st gtfs.StopTime) {
			if full || stopInBBox[st.StopID] {
				keepTrip[st.TripID] = true
			}
		})
	}); err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range []string{"stops", "routes", "trips", "calendar", "calendar_dates", "stop_times"} {
		if _, err := tx.Exec(`DELETE FROM ` + t + `;`); err != nil {
			return err
		}
	}

	// stops
	{
		st, err := tx.Prepare(`INSERT OR REPLACE INTO stops(stop_id,name,lat,lon,parent) VALUES(?,?,?,?,?)`)
		if err != nil {
			return err
		}
		for _, s := range stops {
			if _, err := st.Exec(s.ID, s.Name, s.Lat, s.Lon, s.Parent); err != nil {
				st.Close()
				return err
			}
		}
		st.Close()
	}

	// routes + trips
	tripRoute := map[string]string{}
	{
		var rs []gtfs.Route
		if err := zr.with("routes.txt", func(r reader) error {
			var e error
			rs, e = gtfs.ReadRoutes(r)
			return e
		}); err != nil {
			return err
		}
		rst, err := tx.Prepare(`INSERT OR REPLACE INTO routes(route_id,short_name,long_name,agency_id,type) VALUES(?,?,?,?,?)`)
		if err != nil {
			return err
		}
		for _, rt := range rs {
			if _, err := rst.Exec(rt.ID, rt.ShortName, rt.LongName, rt.AgencyID, rt.Type); err != nil {
				rst.Close()
				return err
			}
		}
		rst.Close()

		var ts []gtfs.Trip
		if err := zr.with("trips.txt", func(r reader) error {
			var e error
			ts, e = gtfs.ReadTrips(r)
			return e
		}); err != nil {
			return err
		}
		tst, err := tx.Prepare(`INSERT OR REPLACE INTO trips(trip_id,route_id,service_id) VALUES(?,?,?)`)
		if err != nil {
			return err
		}
		for _, t := range ts {
			tripRoute[t.ID] = t.RouteID
			if !keepTrip[t.ID] {
				continue
			}
			if _, err := tst.Exec(t.ID, t.RouteID, t.ServiceID); err != nil {
				tst.Close()
				return err
			}
		}
		tst.Close()
	}

	// calendar
	{
		var cs []gtfs.Calendar
		if err := zr.with("calendar.txt", func(r reader) error {
			var e error
			cs, e = gtfs.ReadCalendars(r)
			return e
		}); err != nil {
			return err
		}
		st, err := tx.Prepare(`INSERT OR REPLACE INTO calendar(service_id,mon,tue,wed,thu,fri,sat,sun,start_date,end_date) VALUES(?,?,?,?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		for _, c := range cs {
			b := func(v bool) int {
				if v {
					return 1
				}
				return 0
			}
			if _, err := st.Exec(c.ServiceID, b(c.Weekday[0]), b(c.Weekday[1]), b(c.Weekday[2]), b(c.Weekday[3]), b(c.Weekday[4]), b(c.Weekday[5]), b(c.Weekday[6]), c.StartDate, c.EndDate); err != nil {
				st.Close()
				return err
			}
		}
		st.Close()

		var cds []gtfs.CalendarDate
		if err := zr.with("calendar_dates.txt", func(r reader) error {
			var e error
			cds, e = gtfs.ReadCalendarDates(r)
			return e
		}); err != nil {
			return err
		}
		st2, err := tx.Prepare(`INSERT INTO calendar_dates(service_id,date,exception_type) VALUES(?,?,?)`)
		if err != nil {
			return err
		}
		for _, cd := range cds {
			if _, err := st2.Exec(cd.ServiceID, cd.Date, cd.ExceptionType); err != nil {
				st2.Close()
				return err
			}
		}
		st2.Close()
	}

	// stop_times
	if err := zr.with("stop_times.txt", func(r reader) error {
		st, err := tx.Prepare(`INSERT INTO stop_times(trip_id,seq,stop_id,arr,dep) VALUES(?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer st.Close()
		return gtfs.ForEachStopTime(r, func(ts gtfs.StopTime) {
			if !keepTrip[ts.TripID] {
				return
			}
			arr, _ := parseHMS(ts.Arrival)
			dep, _ := parseHMS(ts.Departure)
			_, _ = st.Exec(ts.TripID, ts.Sequence, ts.StopID, arr, dep)
		})
	}); err != nil {
		return err
	}

	return tx.Commit()
}

// Graph reconstructs the rail graph from the database.
func (db *DB) Graph() (*osmrail.Graph, error) {
	g := &osmrail.Graph{
		Coords:     map[int64]geo.Point{},
		Adj:        map[int64][]osmrail.Edge{},
		RailNodeID: map[int64]bool{},
	}
	nr, err := db.Query(`SELECT id,lat,lon FROM rail_nodes`)
	if err != nil {
		return nil, err
	}
	for nr.Next() {
		var id int64
		var lat, lon float64
		if err := nr.Scan(&id, &lat, &lon); err != nil {
			nr.Close()
			return nil, err
		}
		g.Coords[id] = geo.Point{Lat: lat, Lon: lon}
		g.RailNodeID[id] = true
	}
	nr.Close()

	er, err := db.Query(`SELECT from_id,to_id,meters FROM rail_edges`)
	if err != nil {
		return nil, err
	}
	defer er.Close()
	for er.Next() {
		var a, b int64
		var m float64
		if err := er.Scan(&a, &b, &m); err != nil {
			return nil, err
		}
		g.Adj[a] = append(g.Adj[a], osmrail.Edge{To: b, Meters: m})
		g.Adj[b] = append(g.Adj[b], osmrail.Edge{To: a, Meters: m})
	}
	g.Ways = 0
	return g, er.Err()
}

// Element is an OSM railway element (switch, signal, station, ...).
type Element struct {
	OSMID   int64
	Kind    string
	Lat     float64
	Lon     float64
	Name    string
	Subtype string
}

// Elements returns all OSM elements.
func (db *DB) Elements() ([]Element, error) {
	rows, err := db.Query(`SELECT osm_id,kind,lat,lon,name,subtype FROM elements`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Element
	for rows.Next() {
		var e Element
		var name, sub sql.NullString
		if err := rows.Scan(&e.OSMID, &e.Kind, &e.Lat, &e.Lon, &name, &sub); err != nil {
			return nil, err
		}
		e.Name, e.Subtype = name.String, sub.String
		out = append(out, e)
	}
	return out, rows.Err()
}

// Stops returns all stops.
func (db *DB) Stops() ([]gtfs.Stop, error) {
	rows, err := db.Query(`SELECT stop_id,name,lat,lon,parent FROM stops`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []gtfs.Stop
	for rows.Next() {
		var s gtfs.Stop
		var name, parent sql.NullString
		if err := rows.Scan(&s.ID, &name, &s.Lat, &s.Lon, &parent); err != nil {
			return nil, err
		}
		s.Name, s.Parent = name.String, parent.String
		out = append(out, s)
	}
	return out, rows.Err()
}

// Routes returns all routes.
func (db *DB) Routes() ([]gtfs.Route, error) {
	rows, err := db.Query(`SELECT route_id,short_name,long_name,agency_id,type FROM routes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []gtfs.Route
	for rows.Next() {
		var r gtfs.Route
		if err := rows.Scan(&r.ID, &r.ShortName, &r.LongName, &r.AgencyID, &r.Type); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Trips returns all trips.
func (db *DB) Trips() ([]gtfs.Trip, error) {
	rows, err := db.Query(`SELECT trip_id,route_id,service_id FROM trips`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []gtfs.Trip
	for rows.Next() {
		var t gtfs.Trip
		if err := rows.Scan(&t.ID, &t.RouteID, &t.ServiceID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Calendars returns all calendar rows.
func (db *DB) Calendars() ([]gtfs.Calendar, error) {
	rows, err := db.Query(`SELECT service_id,mon,tue,wed,thu,fri,sat,sun,start_date,end_date FROM calendar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []gtfs.Calendar
	for rows.Next() {
		var c gtfs.Calendar
		var mon, tue, wed, thu, fri, sat, sun int
		if err := rows.Scan(&c.ServiceID, &mon, &tue, &wed, &thu, &fri, &sat, &sun, &c.StartDate, &c.EndDate); err != nil {
			return nil, err
		}
		c.Weekday = [7]bool{mon == 1, tue == 1, wed == 1, thu == 1, fri == 1, sat == 1, sun == 1}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CalendarDates returns all calendar date exceptions.
func (db *DB) CalendarDates() ([]gtfs.CalendarDate, error) {
	rows, err := db.Query(`SELECT service_id,date,exception_type FROM calendar_dates`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []gtfs.CalendarDate
	for rows.Next() {
		var c gtfs.CalendarDate
		if err := rows.Scan(&c.ServiceID, &c.Date, &c.ExceptionType); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ForEachStopTime streams all stop_times rows.
func (db *DB) ForEachStopTime(fn func(gtfs.StopTime)) error {
	rows, err := db.Query(`SELECT trip_id,seq,stop_id,arr,dep FROM stop_times`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ts gtfs.StopTime
		var arr, dep int
		if err := rows.Scan(&ts.TripID, &ts.Sequence, &ts.StopID, &arr, &dep); err != nil {
			return err
		}
		ts.Arrival = fmtHMS(arr)
		ts.Departure = fmtHMS(dep)
		fn(ts)
	}
	return rows.Err()
}

// --- helpers ---

func fmtHMS(sec int) string {
	return fmt.Sprintf("%02d:%02d:%02d", sec/3600, (sec%3600)/60, sec%60)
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
