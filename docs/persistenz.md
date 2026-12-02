# Persistenz (SQLite)

Diese Seite beschreibt die **Datenhaltung**: Infrastruktur, Fahrplan und
OSM-Elemente werden in **SQLite** persistiert und die Simulation liest daraus.
Umgesetzt sind das Paket [`internal/store`](../internal/store/store.go) sowie
die Kommandos `cmd/dbimport` (Import) und `cmd/simdb` (Simulation aus der DB).

Getestet am **2026-12-02**.

## Warum eine Datenbank?

- **Trennung** von Rohdaten-Import und Simulation: Der Simulator muss nicht
  jedes Mal PBF/GTFS parsen.
- **Persistenz & Wiederverwendung**: einmal importieren, oft simulieren.
- **Austauschbarkeit**: Zugriff nur über [`internal/store`](../internal/store/store.go);
  ein späterer Wechsel (z. B. PostgreSQL) betrifft nur dieses Paket
  (Entscheidung [D3](entscheidungen.md#d3-backend-go-sqlite)).

## Datenbank-Treiber

Verwendet wird **`modernc.org/sqlite`** – ein **reiner Go-Treiber ohne cgo**.
Das hält den Build einfach (kein C-Compiler nötig) und ist portabel.
SQLite läuft im **WAL-Modus** mit **einer** Verbindung (Single-Writer).

## Schema

| Tabelle | Inhalt |
| --- | --- |
| `meta` | Metadaten (Importzeit, Quellen) |
| `rail_nodes(id, lat, lon)` | Gleisgraph-Knoten |
| `rail_edges(from_id, to_id, meters)` | gerichtete Kanten (beide Richtungen) |
| `elements(osm_id, kind, lat, lon, name)` | Weichen, Signale, Stellwerke, Bahnhöfe |
| `stops(stop_id, name, lat, lon, parent)` | GTFS-Halte |
| `routes(route_id, short_name, long_name, agency_id, type)` | Linien |
| `trips(trip_id, route_id, service_id)` | Fahrten |
| `calendar(service_id, mon..sun, start_date, end_date)` | Betriebstage |
| `calendar_dates(service_id, date, exception_type)` | Ausnahmen |
| `stop_times(trip_id, seq, stop_id, arr, dep)` | Haltezeiten (Sekunden) |

## Import & Simulation

```bash
# 1) Import: OSM-Extrakt + GTFS-Feed -> SQLite (Default: Gebiet Darmstadt)
go run ./cmd/dbimport
#    -full  importiert den kompletten Feed (nicht nur die BBox)

# 2) Simulation aus der Datenbank
go run ./cmd/simdb
#    Optionen wie bei cmd/sim: -bbox, -date, -from, -to, -bin, -snapshot

# Vergleich: Datei-basierte Simulation (ohne DB)
go run ./cmd/sim
```

Artefakte:
- [`data/db-import-report.json`](../data/db-import-report.json) – Import-Statistik
- [`data/simdb-report.json`](../data/simdb-report.json) – Simulationsergebnis (DB)
- Die **Datenbank** `data/stw-sim.db` wird **nicht** versioniert (siehe `.gitignore`).

## Architektur: eine Schnittstelle, zwei Quellen

Der Simulator ist unabhängig von der Datenquelle. [`internal/sim`](../internal/sim/sim.go)
definiert:

```go
type DataSource interface {
    Graph() (*osmrail.Graph, error)
    Stops() ([]gtfs.Stop, error)
    Routes() ([]gtfs.Route, error)
    Trips() ([]gtfs.Trip, error)
    Calendars() ([]gtfs.Calendar, error)
    CalendarDates() ([]gtfs.CalendarDate, error)
    ForEachStopTime(func(gtfs.StopTime)) error
}
```

- `cmd/sim` nutzt eine **Datei-Quelle** (PBF + GTFS-ZIP).
- `cmd/simdb` nutzt direkt den **Store** (SQLite).
- Beide rufen `sim.Simulate(...)` auf – **identisches Ergebnis**.

## Ergebnis (Import Darmstadt, 2026-12-02)

| Tabelle | Zeilen |
| --- | ---: |
| `rail_nodes` | 10.666 |
| `rail_edges` | 21.700 |
| `elements` | 2.544 |
| `stops` | 17.493 |
| `routes` | 1.042 |
| `trips` | 1.341 |
| `stop_times` | 24.098 |
| **Dateigröße** | ~3,8 MB |

**Konsistenz:** `cmd/sim` (Dateien) und `cmd/simdb` (SQLite) liefern
**dasselbe Ergebnis** – Ø 2,9 Züge, Spitze 7 um 07:15, Ø 67,4 km/h,
4.063,9 Zug-km ([zeitmodell.md](zeitmodell.md)).

## Interpretation

- **Daten sind persistiert** und die Simulation arbeitet **aus der Datenbank**.
- **Saubere Trennung** über die `DataSource`-Schnittstelle; Import ist
  wiederholbar (idempotent: Tabellen werden vor dem Import geleert).
- **Kein cgo** → einfacher Build.

## Grenzen / Hinweise

- Der Standardimport ist auf die **BBox** beschränkt (klein & schnell);
  `-full` importiert den kompletten Feed.
- **SQLite Single-Writer** → für mehr Nebenläufigkeit später ggf. anderes
  Backend (nur `store` betroffen).
- Es gibt noch **keine Migrationen/Versionierung** des Schemas.
- Fahrplan wird derzeit **gebietsgefiltert** gespeichert.

## Nächste Schritte

1. **Schema-Migrationen** (Versionierung).
2. **Engine** mit Tick-Loop, die auf `store` aufsetzt (dauerhafter Betrieb).
3. **Zustand persistieren** (Snapshot des laufenden Betriebs, Übergaben).
4. **Mehrere Regionen** / `-full`-Import evaluieren.

## Quellen

- SQLite: https://www.sqlite.org/ – abgerufen 2026-12-02
- modernc.org/sqlite: https://pkg.go.dev/modernc.org/sqlite – abgerufen 2026-12-02
