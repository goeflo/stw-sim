// Command engine runs the simulation continuously from the SQLite database:
// a tick loop advances the simulated clock and moves trains by timetable,
// independently of any player. It demonstrates the always-on backend core.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/goeflo/stw-sim/internal/engine"
	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/report"
	"github.com/goeflo/stw-sim/internal/sim"
	"github.com/goeflo/stw-sim/internal/store"
)

const defaultBBox = "49.78,8.55,49.96,8.80"

type engineReport struct {
	GeneratedAt string         `json:"generated_at"`
	Date        string         `json:"date"`
	SimStart    string         `json:"sim_start"`
	SimEnd      string         `json:"sim_end"`
	Speed       float64        `json:"speed_factor"`
	TickMs      int            `json:"tick_ms"`
	Ticks       uint64         `json:"ticks"`
	Trains      int            `json:"routed_trains"`
	PeakActive  int            `json:"peak_active"`
	Load        sim.BuildStats `json:"load"`
	Final       sim.Snapshot   `json:"final_snapshot"`
}

func main() {
	var (
		dbPath  = flag.String("db", "data/stw-sim.db", "SQLite database")
		bbox    = flag.String("bbox", defaultBBox, "bounding box minLat,minLon,maxLat,maxLon")
		date    = flag.String("date", "2026-12-02", "service date (YYYY-MM-DD)")
		from    = flag.String("from", "05:00", "simulated start time (HH:MM)")
		to      = flag.String("to", "", "stop when this sim time is reached (HH:MM)")
		maxsnap = flag.Int("maxsnap", 500, "max distance (m) to snap a stop to the track")
		speed   = flag.Float64("speed", 60, "time factor (sim seconds per real second)")
		tick    = flag.Duration("tick", 100*time.Millisecond, "real-time tick interval")
		runFor  = flag.Duration("run", 10*time.Second, "how long to run (real time)")
		persist = flag.Bool("persist", false, "persist the simulated clock to the database")
		ctlPath = flag.String("control", "", "optional interlocking model (JSON)")
		out     = flag.String("out", "data/engine-report.json", "output JSON report")
		geoj    = flag.String("geojson", "data/engine-snapshot.geojson", "output GeoJSON snapshot")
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
	toS := 0
	if *to != "" {
		if toS, err = sim.ParseHM(*to); err != nil {
			log.Fatalf("to: %v", err)
		}
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	eng, err := engine.New(engine.Config{
		DataSource:  db,
		BBox:        box,
		Date:        *date,
		MaxSnap:     *maxsnap,
		StartTime:   fromS,
		Speed:       *speed,
		Tick:        *tick,
		ControlPath: *ctlPath,
	})
	if err != nil {
		log.Fatalf("engine: %v", err)
	}
	load := eng.Load()

	fmt.Println("=== Engine (dauerhafter Betrieb) ===")
	fmt.Printf("Quelle:      SQLite %s\n", *dbPath)
	fmt.Printf("Datum:       %s, Start %s, Faktor %.0fx (Tick %s)\n", *date, sim.FmtHM(fromS), *speed, *tick)
	fmt.Printf("Geroutete Züge: %d (aktiv am Datum: %d)\n", eng.Trains(), load.TripsActive)
	if c := eng.Control(); c != nil {
		fmt.Printf("Steuerung:   %d Bereiche, %d Fahrstraßen\n", len(c.Model().Areas), len(c.Model().Routes))
	}
	fmt.Println("läuft ohne Spieler: Züge bewegen sich allein nach Fahrplan ...")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = eng.Run(ctx) }()

	ch, unsub := eng.Subscribe()
	defer unsub()

	deadline := time.NewTimer(*runFor)
	defer deadline.Stop()
	status := time.NewTicker(time.Second)
	defer status.Stop()

	peak := 0
loop:
	for {
		select {
		case <-deadline.C:
			break loop
		case <-status.C:
			t := eng.SimTime()
			active := eng.ActiveCount()
			if active > peak {
				peak = active
			}
			fmt.Printf("  Sim %s  |  aktiv %d  |  Ticks %d\n", sim.FmtHM(int(t)), active, eng.Ticks())
			if toS > 0 && int(t) >= toS {
				break loop
			}
		case <-ch:
			// snapshots drive live clients; nothing to do here
		}
	}
	cancel()

	final := eng.Snapshot()
	if final.Count > peak {
		peak = final.Count
	}

	if *persist {
		if err := db.SetMeta("engine_sim_time", fmt.Sprint(int(eng.SimTime()))); err != nil {
			log.Printf("persist: %v", err)
		} else {
			fmt.Printf("Simulationsuhr persistiert: %s\n", sim.FmtHM(int(eng.SimTime())))
		}
	}

	rep := engineReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Date:        *date,
		SimStart:    sim.FmtHM(fromS),
		SimEnd:      sim.FmtHM(int(eng.SimTime())),
		Speed:       *speed,
		TickMs:      int((*tick) / time.Millisecond),
		Ticks:       eng.Ticks(),
		Trains:      eng.Trains(),
		PeakActive:  peak,
		Load:        load,
		Final:       final,
	}
	if err := report.JSON(*out, rep); err != nil {
		log.Fatalf("write report: %v", err)
	}
	if err := report.GeoJSON(*geoj, final); err != nil {
		log.Fatalf("write geojson: %v", err)
	}

	fmt.Printf("\nStopp bei Sim %s nach %d Ticks, Spitze %d Züge, final %d aktiv\n", rep.SimEnd, rep.Ticks, rep.PeakActive, final.Count)
	fmt.Printf("Report:  %s\nGeoJSON: %s\n", *out, *geoj)
}
