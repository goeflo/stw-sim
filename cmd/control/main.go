// Command control demonstrates the control layer: it generates an interlocking
// model from the OSM elements in the database (areas with switches/signals and
// heuristic routes) and runs a scripted command sequence showing locking,
// conflict rejection and player takeover.
//

package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"sort"

	"github.com/goeflo/stw-sim/internal/control"
	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/store"
)

func main() {
	var (
		gen   = flag.Bool("gen", false, "generate the control model from the database")
		demo  = flag.Bool("demo", true, "run the command demo")
		dbP   = flag.String("db", "data/stw-sim.db", "SQLite database")
		model = flag.String("model", "data/control-model.json", "control model file")
		out   = flag.String("out", "", "if set with -gen, write the model here (default -model)")
	)
	flag.Parse()

	if *gen {
		m, err := generate(*dbP)
		if err != nil {
			log.Fatalf("generate: %v", err)
		}
		path := *model
		if *out != "" {
			path = *out
		}
		if err := control.SaveModel(path, m); err != nil {
			log.Fatalf("save model: %v", err)
		}
		fmt.Printf("Modell geschrieben: %s\n", path)
		summarize(m)
		return
	}

	if *demo {
		m, err := control.LoadModel(*model)
		if err != nil {
			log.Fatalf("load model (erst 'go run ./cmd/control -gen' ausführen): %v", err)
		}
		runDemo(m)
	}
}

func summarize(m *control.Model) {
	fmt.Printf("Bereiche: %d, Weichen: %d, Signale: %d, Fahrstraßen: %d\n",
		len(m.Areas), len(m.Switches), len(m.Signals), len(m.Routes))
}

// generate clusters switches/signals into areas and derives heuristic routes.
func generate(dbPath string) (*control.Model, error) {
	db, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	els, err := db.Elements()
	if err != nil {
		return nil, err
	}

	type cell struct {
		switches []store.Element
		signals  []store.Element
	}
	cells := map[string]*cell{}
	order := []string{}
	key := func(lat, lon float64) string {
		return fmt.Sprintf("%.2f_%.2f", math.Floor(lat*100)/100, math.Floor(lon*100)/100)
	}
	for _, e := range els {
		k := key(e.Lat, e.Lon)
		c, ok := cells[k]
		if !ok {
			c = &cell{}
			cells[k] = c
			order = append(order, k)
		}
		switch e.Kind {
		case "switch":
			c.switches = append(c.switches, e)
		case "signal":
			c.signals = append(c.signals, e)
		}
	}

	var m control.Model
	m.Note = "Heuristisch aus OSM-Elementen erzeugt: Bereiche per Raster, Fahrstraßen ver- bzw. entriegeln bis zu 3 nächstgelegene Weichen. Kein echtes Signalplan-Abbild."

	sort.Strings(order)
	for _, k := range order {
		c := cells[k]
		if len(c.signals) == 0 || len(c.switches) == 0 {
			continue
		}
		area := control.Area{ID: "area_" + k, Name: "Bereich " + k}
		for _, s := range c.switches {
			id := fmt.Sprintf("sw_%d", s.OSMID)
			m.Switches = append(m.Switches, control.Switch{ID: id, Lat: s.Lat, Lon: s.Lon, Name: s.Name})
			area.SwitchIDs = append(area.SwitchIDs, id)
		}
		for _, s := range c.signals {
			id := fmt.Sprintf("sig_%d", s.OSMID)
			m.Signals = append(m.Signals, control.Signal{ID: id, Kind: s.Subtype, Lat: s.Lat, Lon: s.Lon, Name: s.Name})
			area.SignalIDs = append(area.SignalIDs, id)
		}
		// routes: one per signal, locking the up-to-3 nearest switches
		for si, s := range c.signals {
			sigID := fmt.Sprintf("sig_%d", s.OSMID)
			entry := geo.Point{Lat: s.Lat, Lon: s.Lon}
			type distSw struct {
				id string
				d  float64
			}
			var ds []distSw
			for _, sw := range c.switches {
				ds = append(ds, distSw{fmt.Sprintf("sw_%d", sw.OSMID), geo.Haversine(entry, geo.Point{Lat: sw.Lat, Lon: sw.Lon})})
			}
			sort.Slice(ds, func(a, b int) bool { return ds[a].d < ds[b].d })
			locks := map[string]control.Position{}
			for i, d := range ds {
				if i >= 3 || d.d > 400 {
					break
				}
				if i%2 == 0 {
					locks[d.id] = control.Left
				} else {
					locks[d.id] = control.Right
				}
			}
			exit := ""
			if len(c.signals) > 1 {
				exit = fmt.Sprintf("sig_%d", c.signals[(si+1)%len(c.signals)].OSMID)
			}
			rid := "rt_" + sigID
			m.Routes = append(m.Routes, control.Route{
				ID: rid, Name: "Fahrt über " + sigID, AreaID: area.ID,
				Entry: sigID, Exit: exit, Locks: locks,
			})
			area.RouteIDs = append(area.RouteIDs, rid)
		}
		m.Areas = append(m.Areas, area)
	}
	m.Index()
	return &m, nil
}

func runDemo(m *control.Model) {
	if len(m.Areas) == 0 {
		log.Fatal("keine Bereiche im Modell")
	}
	c := control.New(m)
	area := m.Areas[0]
	player := "florian"

	fmt.Printf("=== Steuerungsschicht: Demo (Bereich %s, %d Weichen, %d Fahrstraßen) ===\n",
		area.Name, len(area.SwitchIDs), len(area.RouteIDs))

	show := func(label string) {
		s := c.Snapshot().Areas[0]
		fmt.Printf("  %-42s | Inhaber=%-7s | Fahrstraßen aktiv: %v\n", label, s.Owner, s.Routes)
	}
	try := func(label string, err error) {
		if err != nil {
			fmt.Printf("  %-42s -> ABGELEHNT: %v\n", label, err)
		} else {
			fmt.Printf("  %-42s -> OK\n", label)
		}
	}

	show("Initial")
	try("Fahrstraße ohne Übernahme stellen", c.SetRoute(area.ID, area.RouteIDs[0], player))
	try("Kontrolle übernehmen ("+player+")", c.TakeControl(area.ID, player))
	show("nach Übernahme")

	r1 := area.RouteIDs[0]
	try("Fahrstraße r1 stellen", c.SetRoute(area.ID, r1, player))

	// find a conflicting route (shares a locked switch)
	conflict := ""
	for _, rid := range area.RouteIDs {
		if rid == r1 {
			continue
		}
		rr, _ := m.Route(rid)
		if rr == nil {
			continue
		}
		r1r, _ := m.Route(r1)
		for sw := range rr.Locks {
			if _, shared := r1r.Locks[sw]; shared {
				conflict = rid
				break
			}
		}
		if conflict != "" {
			break
		}
	}
	if conflict != "" {
		try("konfliktbehaftete Fahrstraße "+conflict+" stellen", c.SetRoute(area.ID, conflict, player))
	} else {
		fmt.Println("  (keine konfliktbehaftete Fahrstraße im Bereich gefunden)")
	}

	// try to move a locked switch
	if r1r, ok := m.Route(r1); ok {
		for sw := range r1r.Locks {
			try("verschlossene Weiche "+sw+" umstellen", c.SetSwitch(area.ID, sw, player, control.Right))
			break
		}
	}
	show("Fahrstraße gesetzt")

	try("Fahrstraße r1 auflösen", c.ReleaseRoute(area.ID, r1, player))
	if r1r, ok := m.Route(r1); ok {
		for sw := range r1r.Locks {
			try("Weiche "+sw+" nach Auflösung umstellen", c.SetSwitch(area.ID, sw, player, control.Right))
			break
		}
	}
	try("Kontrolle freigeben", c.ReleaseControl(area.ID, player))
	show("Ende")
}
