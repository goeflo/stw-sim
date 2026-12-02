# stw-sim

Neuimplementierung von **StellwerkSim** (STS) – eine Simulation klassischer
Eisenbahn-Gleisbildstellwerke – mit anderer Technologie: **Go-Backend**,
**SQLite** und einem **Browser-Frontend**.

Das Repository enthält Konzept, Architektur und Dokumentation. Der Schwerpunkt
liegt auf nachvollziehbar dokumentierten Inhalten (Quellen, Stand, offene
Fragen).

## Dokumentation

Die vollständige Dokumentation liegt im Verzeichnis [`docs/`](docs/):

| Dokument | Inhalt |
| --- | --- |
| [`docs/README.md`](docs/README.md) | Einstieg und Übersicht der Dokumentation |
| [`docs/stellwerksim.md`](docs/stellwerksim.md) | Was ist StellwerkSim? Spielmodi, Regionen, Handbuch, Quellen |
| [`docs/datenquellen.md`](docs/datenquellen.md) | Woher kommen Topologie, Weichen, Signale und Fahrpläne (Region Deutschland)? |
| [`docs/import-poc.md`](docs/import-poc.md) | Machbarkeitsnachweis: OSM-Import für Darmstadt (Gleise/Weichen/Signale → Graph) |
| [`docs/fahrplandaten.md`](docs/fahrplandaten.md) | Machbarkeitsnachweis: GTFS-Import (Fahrplan) + Zuordnung zum OSM-Graph |
| [`docs/routing.md`](docs/routing.md) | Machbarkeitsnachweis: GTFS-Fahrten auf dem OSM-Gleisgraph routen |
| [`docs/zeitmodell.md`](docs/zeitmodell.md) | Machbarkeitsnachweis: Züge nach Fahrplan bewegen (Simulationszeit) |
| [`docs/persistenz.md`](docs/persistenz.md) | Persistenz in SQLite: Schema, Import, Simulation aus der Datenbank |
| [`docs/engine.md`](docs/engine.md) | Engine: dauerhafter Tick-Loop, Simulationsuhr, Snapshots/Events |
| [`docs/steuerung.md`](docs/steuerung.md) | Steuerungsschicht: Weichen, Signale, Fahrstraßen (Verschluss, Übernahme) |
| [`docs/signale.md`](docs/signale.md) | Signale & Bremsen: Haupt-/Vorsignal, Bremsweg, Signalverhalten |
| [`docs/architektur.md`](docs/architektur.md) | Zielbild & technische Architektur (Engine, Domäne, Persistenz, Web, Serveraufteilung) |
| [`docs/authentifizierung.md`](docs/authentifizierung.md) | Login, Passwort, dritter Faktor und E-Mail-Verifizierung |
| [`docs/entscheidungen.md`](docs/entscheidungen.md) | Logbuch der getroffenen Grundsatzentscheidungen |
| [`docs/repository.md`](docs/repository.md) | Aufbau des Repos, Konventionen zum Dokumentieren, Workflow |

> **Hinweis:** Inhalte, die nur nach Anmeldung sichtbar sind (Profil,
> gebuchte Stellwerke, Forum intern), sind hier bewusst **nicht** enthalten.
> Es werden ausschließlich öffentlich zugängliche Informationen dokumentiert.

## Aufbau

```
.
├── README.md            # Diese Datei – Projektüberblick
├── go.mod / go.sum      # Go-Modul
├── cmd/
│   ├── import/          # PoC: OSM-Import (Gleise/Weichen/Signale → Graph)
│   ├── gtfs/            # PoC: GTFS-Import (Fahrplan) + OSM-Zuordnung
│   ├── route/           # PoC: GTFS-Fahrten auf dem OSM-Graph routen
│   ├── sim/             # PoC: Zeitmodell (Datei-basiert)
│   ├── dbimport/        # Import OSM + GTFS -> SQLite
│   ├── simdb/           # Zeitmodell aus der SQLite-Datenbank
│   ├── engine/          # Dauerhafter Betrieb (Tick-Loop, Snapshots)
│   ├── control/         # Steuerungsschicht-Demo (Weichen/Signale/Fahrstraßen)
│   ├── signals/         # Signale & Bremsen (Haupt-/Vorsignal)
│   └── interlock/       # Steuerung ↔ Züge (Fahrstraßen geben Züge frei)
├── internal/
│   ├── geo/             # Geo-Helfer (Distanz, BBox)
│   ├── gtfs/            # GTFS-Parser (Dateien lesen)
│   ├── osmrail/         # OSM-Gleisgraph + Kürzeste-Wege-Suche
│   ├── route/           # Snapping + Leg-Cache (Routing-Helfer)
│   ├── sim/             # Zeitmodell (DataSource, Trajektorien)
│   ├── drive/           # Fahrdynamik + Signalbeachtung
│   ├── engine/          # Tick-Loop, Snapshots/Subscribe
│   ├── control/         # Steuerungsschicht (Weichen/Signale/Fahrstraßen)
│   ├── store/           # SQLite-Persistenz (Schema, Import, Lesen)
│   └── report/          # JSON/GeoJSON-Ausgabe + Konsolenzusammenfassung
├── data/
│   ├── *-report.json                # Ergebnisse der PoCs
│   ├── control-model.json           # Steuerungsmodell (Bereiche/Fahrstraßen)
│   ├── signals-report.json          # Signal-/Bremslauf
│   ├── interlock-report.json        # Steuerung ↔ Züge
│   ├── *.geojson                    # Strecken/Zugläufe (GeoJSON)
│   └── (stw-sim.db – nicht versioniert) # SQLite-Datenbank
└── docs/                # Ausführliche Dokumentation
    ├── README.md        # Einstieg & Index der Doku
    ├── stellwerksim.md  # Fachliche Infos zu StellwerkSim
    ├── datenquellen.md  # Datenquellen (Topologie, Signale, Fahrpläne)
    ├── import-poc.md    # Machbarkeitsnachweis OSM-Import (Darmstadt)
    ├── fahrplandaten.md # Machbarkeitsnachweis GTFS-Import (Fahrplan)
    ├── routing.md       # Machbarkeitsnachweis Routing auf dem OSM-Graph
    ├── zeitmodell.md    # Machbarkeitsnachweis Zeitmodell (Fahrplan)
    ├── persistenz.md    # Persistenz in SQLite
    ├── engine.md        # Engine (dauerhafter Betrieb)
    ├── steuerung.md     # Steuerungsschicht (Weichen/Signale/Fahrstraßen)
    ├── signale.md       # Signale & Bremsen (Haupt-/Vorsignal)
    ├── architektur.md   # Zielbild & technische Architektur
    ├── authentifizierung.md # Login, Faktoren, E-Mail-Verifizierung
    ├── entscheidungen.md    # Logbuch der Grundsatzentscheidungen
    └── repository.md    # Repo- und Doku-Konventionen
```

## Stand

Neun Machbarkeitsnachweise sind umgesetzt:

1. **OSM-Import** ([`cmd/import`](cmd/import/main.go)): Darmstadt-Extrakt →
   routbarer Graph. Ergebnis: 1.501 Gleis-Ways / 461,8 km, 848 Weichen,
   1.317 Signale, größte Graphkomponente 94,7 %
   ([`docs/import-poc.md`](docs/import-poc.md)).
2. **GTFS-Import** ([`cmd/gtfs`](cmd/gtfs/main.go)): Fahrplan-Feed → Halte/
   Linien/Fahrten, verknüpft mit dem OSM-Graph. Ergebnis: 1.341 Fahrten im
   Gebiet, 30/31 Halte ≤ 100 m am Gleis
   ([`docs/fahrplandaten.md`](docs/fahrplandaten.md)).
3. **Routing** ([`cmd/route`](cmd/route/main.go)): GTFS-Fahrten auf dem
   OSM-Gleisgraph (Snapping + Dijkstra). Ergebnis: **100 % der
   innergebietlichen Abschnitte routbar**, Ø 12,98 km/Fahrt
   ([`docs/routing.md`](docs/routing.md)).
4. **Zeitmodell** ([`cmd/sim`](cmd/sim/main.go)): Züge nach Fahrplan bewegen.
   Ergebnis: 350 aktive Fahrten/Tag, Spitze **7 Züge um 07:15**, Ø 67 km/h
   ([`docs/zeitmodell.md`](docs/zeitmodell.md)).
5. **Persistenz** ([`cmd/dbimport`](cmd/dbimport/main.go),
   [`cmd/simdb`](cmd/simdb/main.go), [`internal/store`](internal/store/store.go)):
   Daten in **SQLite**, Simulation **aus der Datenbank**. Ergebnis identisch zu
   `cmd/sim` ([`docs/persistenz.md`](docs/persistenz.md)).
6. **Engine** ([`cmd/engine`](cmd/engine/main.go), [`internal/engine`](internal/engine/engine.go)):
   **dauerhafter Tick-Loop** aus der DB; Züge laufen ohne Spieler, Snapshots per
   Subscribe, Sim-Uhr persistierbar ([`docs/engine.md`](docs/engine.md)).
7. **Steuerungsschicht** ([`cmd/control`](cmd/control/main.go),
   [`internal/control`](internal/control/control.go)): Weichen, Signale,
   Fahrstraßen als Kommandos mit **Verschluss/Sicherheit** und
   **Spieler-Übernahme**, inkl. Tests ([`docs/steuerung.md`](docs/steuerung.md)).
8. **Signale & Bremsen** ([`cmd/signals`](cmd/signals/main.go)): **Haupt-/
   Vorsignal**, Bremsweg; Züge halten an roten Signalen und bremsen bei
   „Halt erwarten“ ([`docs/signale.md`](docs/signale.md)).
9. **Steuerung ↔ Züge** ([`cmd/interlock`](cmd/interlock/main.go),
   [`internal/drive`](internal/drive/drive.go)): Züge beziehen Signalbegriffe
   aus der Steuerungsschicht; **Fahrstraßen geben Züge frei**
   ([`docs/steuerung.md`](docs/steuerung.md)).

## Mitwirken / Dokumentieren

Beim Ergänzen der Dokumentation bitte die Konventionen in
[`docs/repository.md`](docs/repository.md) beachten. Kurzfassung:

- Neue Themen als eigene `.md`-Datei unter `docs/` anlegen.
- Jede neue Datei sowohl im `docs/README.md`-Index als auch in der
  Dokumentations-Tabelle oben verlinken.
- Quellen immer mit URL und Abrufdatum angeben.
- Zwischen **gesicherten Fakten** und **Vermutungen/To-Do** unterscheiden.

## Lizenz

TODO – siehe [`docs/repository.md`](docs/repository.md).
