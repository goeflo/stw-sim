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
│   └── sim/             # PoC: Zeitmodell (Züge nach Fahrplan bewegen)
├── internal/
│   ├── geo/             # Geo-Helfer (Distanz, BBox)
│   ├── gtfs/            # GTFS-Parser (Dateien lesen)
│   ├── osmrail/         # OSM-Gleisgraph + Kürzeste-Wege-Suche
│   └── route/           # Snapping + Leg-Cache (Routing-Helfer)
├── data/
│   ├── darmstadt-report.json          # OSM-Import-Ergebnis
│   ├── gtfs-darmstadt-report.json     # GTFS-Import-Ergebnis
│   ├── routing-darmstadt-report.json  # Routing-Ergebnis
│   ├── routing-samples.geojson        # Beispiel-Zugläufe (GeoJSON)
│   ├── zeitmodell-darmstadt-report.json # Zeitmodell-Ergebnis
│   └── zeitmodell-snapshot.geojson    # Zugpositionen (GeoJSON)
└── docs/                # Ausführliche Dokumentation
    ├── README.md        # Einstieg & Index der Doku
    ├── stellwerksim.md  # Fachliche Infos zu StellwerkSim
    ├── datenquellen.md  # Datenquellen (Topologie, Signale, Fahrpläne)
    ├── import-poc.md    # Machbarkeitsnachweis OSM-Import (Darmstadt)
    ├── fahrplandaten.md # Machbarkeitsnachweis GTFS-Import (Fahrplan)
    ├── routing.md       # Machbarkeitsnachweis Routing auf dem OSM-Graph
    ├── zeitmodell.md    # Machbarkeitsnachweis Zeitmodell (Fahrplan)
    ├── architektur.md   # Zielbild & technische Architektur
    ├── authentifizierung.md # Login, Faktoren, E-Mail-Verifizierung
    ├── entscheidungen.md    # Logbuch der Grundsatzentscheidungen
    └── repository.md    # Repo- und Doku-Konventionen
```

## Stand

Vier Machbarkeitsnachweise sind umgesetzt:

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
