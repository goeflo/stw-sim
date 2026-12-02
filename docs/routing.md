# Routing: GTFS-Fahrten auf dem OSM-Graph

Diese Seite beschreibt den Proof-of-Concept `cmd/route`: Jede Fahrt aus dem
GTFS-Fahrplan wird auf das **Gleisnetz aus OpenStreetMap** abgebildet. Dazu
wird jeder Halt auf den nächstgelegenen Gleisknoten „gesnappt“ und
aufeinanderfolgende Halte werden über den **kürzesten Weg (Dijkstra)**
verbunden.

Getestet am **2026-12-02** mit:
- Infrastruktur: [Darmstadt-Extrakt](import-poc.md) (`Darmstadt.osm.pbf`)
- Fahrplan: [GTFS rv_free](fahrplandaten.md) (`rv_free.zip`)

## Verfahren

1. **Gleisgraph bauen** (`internal/osmrail`): alle Wege mit `railway=rail`
   werden zu einem ungerichteten Graphen verbunden (Knoten = OSM-Nodes,
   Kantengewicht = Distanz).
2. **Halte snappen**: jeder Halt wird dem nächsten Gleisknoten zugeordnet
   (max. 500 m; im Test ≤ 40 m).
3. **Routen**: für aufeinanderfolgende Halte wird der kürzeste Weg berechnet.
   Ergebnisse werden pro **Halt-Paar gecacht** (gleiche Linien/Wiederholungen).
4. **Auswertung**: nur Abschnitte **innerhalb des Gebiets** werden gezählt
   (Fahrten werden am Extrakt-Rand abgeschnitten).

## Ausführen

```bash
go run ./cmd/route
# Optionen: -osm, -gtfs, -bbox, -maxsnap, -limit, -out, -geojson
```

Artefakte:
- [`data/routing-darmstadt-report.json`](../data/routing-darmstadt-report.json) – Kennzahlen
- [`data/routing-samples.geojson`](../data/routing-samples.geojson) – 25 Beispiel-Zugläufe
  (z. B. auf [geojson.io](https://geojson.io) visualisierbar)

## Ergebnis (Darmstadt, 2026-12-02)

**Graph:**

| Kennzahl | Wert |
| --- | ---: |
| Knoten | 10.666 |
| Kanten | 10.850 |
| größte Komponente | 94,7 % |

**Halte:**

| Kennzahl | Wert |
| --- | ---: |
| Halte im Gebiet | 31 |
| auf Gleis gesnappt | 33 (inkl. Rand) |
| max. Snap-Distanz | **40 m** |

**Fahrten & Abschnitte:**

| Kennzahl | Wert |
| --- | ---: |
| Fahrten, die das Gebiet berühren | 1.341 |
| davon mit Abschnitt im Gebiet | **1.154** |
| vollständig geroutet | **1.154 (100 %)** |
| teilweise geroutet | 0 |
| nur berührt (nur 1 Halt im Gebiet) | 187 |
| **Abschnitte geroutet** | **3.449 / 3.449 (100 %)** |

**Distanz & Aufwand:**

| Kennzahl | Wert |
| --- | ---: |
| geroutete Strecke gesamt (Summe aller Fahrten) | 14.975,7 km |
| Ø pro Fahrt (im Gebiet) | 12,98 km |
| verschiedene Halt-Paare (Dijkstra-Cache) | 33 |

**Beispiele:**

| Linie | Halte im Gebiet | Länge |
| --- | ---: | ---: |
| S6 | 4 | 15,88 km |
| RB75 | 2 | 6,73 km |

## Interpretation

- **Routing funktioniert vollständig** im Untersuchungsgebiet: **100 % der
  Abschnitte** ließen sich auf dem OSM-Graphen abbilden.
- **Snapping ist präzise** (≤ 40 m vom Halt zum Gleis) → der `stop_lat/lon`
  aus GTFS passt sehr gut zur OSM-Infrastruktur.
- **Sehr günstig**: nur **33 verschiedene Halt-Paare** → Caching macht das
  Routing über den gesamten Fahrplan nahezu kostenlos (Laufzeit ~1 s).
- **187 Fahrten** berühren das Gebiet nur mit einem Halt → kein Abschnitt
  (erwartet bei Randlagen).

## Grenzen des PoC

- Nur **innergebietliche Abschnitte**; Fahrten werden am Extrakt-Rand
  abgeschnitten (kein Durchlauf über die Extraktgrenze).
- **Kürzester Weg ≠ realer Weg**: bei parallelen/mehreren Gleisen wählt
  Dijkstra die kürzeste Verbindung, nicht zwingend das im Fahrplan genutzte
  Gleis. Für „plausible“ Zugläufe reicht das; für „exakte“ Wege bräuchte es
  Linien-/Richtungslogik.
- **Keine Zeitsteuerung**: `stop_times` (An-/Abfahrt) sind noch nicht
  eingerechnet; die Simulation bewegt die Züge also noch nicht nach Fahrplan.
- Extract-Randknoten ohne Koordinaten können kleine Lücken erzeugen.

## Nächste Schritte

1. **Zeitmodell**: `stop_times` nutzen, um Züge mit realer Geschwindigkeit/
   Takt zu bewegen (Sim-Zeit vs. Echtzeit).
2. **Persistenz**: Infrastruktur + Fahrplan + Routen nach **SQLite**
   (`internal/store`).
3. **Wegequalität**: Hauptgleis-/Linienlogik ergänzen (statt rein kürzester
   Weg).
4. **Größerer Ausschnitt** / mehrere Regionen gegen das Scope-Gate testen.
5. **Echtzeit** (GTFS-RT) für dynamische Störungen.

## Quellen

- OSM-Gleisgraph: [OpenStreetMap](https://www.openstreetmap.org/) (ODbL), Extrakt via BBBike
- Fahrplan: [gtfs.de / DELFI](https://gtfs.de/) (CC BY 4.0)
- Algorithmus: Dijkstra-Kürzeste-Wege-Suche (Standardverfahren)
