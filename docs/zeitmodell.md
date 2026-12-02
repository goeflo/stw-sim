# Zeitmodell

Diese Seite beschreibt den Proof-of-Concept `cmd/sim`: Züge werden **nach
Fahrplan** entlang der gerouteten Wege bewegt (Zeit aus `stop_times`). Damit
ist die Grundlage für den Kern der Simulation gelegt – das Backend, das Züge
**dauerhaft und unabhängig von Spielern** bewegt.

Getestet am **2026-12-02** (Dienstag) mit:
- Infrastruktur: [Darmstadt-Extrakt](import-poc.md)
- Fahrplan: [GTFS rv_free](fahrplandaten.md)
- Routing: [cmd/route](routing.md)

## Zeitmodell im Detail

- **Simulationszeit** läuft als Sekunden seit Mitternacht des Betriebstags.
  GTFS-Zeiten **> 24:00** (z. B. `25:10:00`) werden unterstützt.
- **Betriebstag-Filter**: Anhand von `calendar.txt` (Wochentage + Gültigkeit)
  und `calendar_dates.txt` (Ausnahmen: hinzugefügt/entfernt) wird bestimmt,
  welche Fahrten am gewählten Datum verkehren.
- **Bewegungsmodell** pro Fahrt:
  - An jedem Halt **Standzeit** (dwell) von `departure − arrival`.
  - Zwischen zwei Halten **Fahrt** von `departure(i)` bis `arrival(i+1)`;
    die Position wird **zeit-proportional** über die geroutete Wegstrecke
    interpoliert.
  - **Geschwindigkeit** ergibt sich aus `Strecke / Zeit` je Abschnitt.
- **Gebietszuschnitt**: simuliert wird der **Gebietsanteil** einer Fahrt
  (Halte innerhalb der BBox); der Rest liegt außerhalb des Extraktes.
- **Abstraktion**: Die Geometrie stammt aus dem gerouteten OSM-Weg
  ([routing.md](routing.md)); interpoliert wird linear zwischen Wegpunkten.

## Ausführen

```bash
go run ./cmd/sim
# Optionen: -osm, -gtfs, -bbox, -maxsnap, -date, -from, -to, -bin, -snapshot, -out, -geojson
```

Beispiele:

```bash
go run ./cmd/sim -date 2026-12-02 -from 06:00 -to 10:00
go run ./cmd/sim -snapshot 07:15
```

Artefakte:
- [`data/zeitmodell-darmstadt-report.json`](../data/zeitmodell-darmstadt-report.json) – Kennzahlen + Tagesprofil
- [`data/zeitmodell-snapshot.geojson`](../data/zeitmodell-snapshot.geojson) – Zugpositionen zum Spitzenzeitpunkt

## Ergebnis (2026-12-02)

**Fahrten:**

| Kennzahl | Wert |
| --- | ---: |
| Halte im Gebiet | 31 |
| Fahrten, die das Gebiet berühren | 1.341 |
| am Datum aktiv (Servicefilter) | **350** |
| davon geroutet/simuliert | **310** |
| nur 1 Halt im Gebiet | 40 |
| nicht routbar | 0 |

**Auslastung (Züge gleichzeitig):**

| Kennzahl | Wert |
| --- | ---: |
| Mittel | 2,9 Züge |
| Spitze | **7 Züge um 07:15** |

**Geschwindigkeit & Leistung:**

| Kennzahl | Wert |
| --- | ---: |
| Ø Geschwindigkeit | 67,4 km/h |
| Median (P50) | 56,3 km/h |
| P90 | 119,1 km/h |
| Zug-km im Fenster | 4.063,9 km |

**Tagesprofil (Auszug):**

| Zeit | Züge |
| --- | ---: |
| 00:00–04:00 | 0 |
| 05:00 | 1 |
| 06:00 | 3 |
| 07:00 | 4 |
| 08:00 | 3 |
| 09:00 | 2 |
| 13:00–19:00 | 2–3 |
| 20:00–23:00 | 1 |

**Snapshot 07:15 (Auszug):**

| Linie | Position (lat, lon) | v |
| --- | --- | ---: |
| RB75 | 49.9172, 8.7106 | 78,7 km/h |
| RB68 | 49.8139, 8.6258 | 95,3 km/h |
| RE80 | 49.8795, 8.6278 | 47,2 km/h |
| RB66 | 49.8594, 8.6343 | 29,5 km/h |

## Interpretation

- **Das Zeitmodell funktioniert**: Züge bewegen sich nach Fahrplan, die
  Auslastung folgt dem erwarteten Betriebsmuster (Berufsverkehr morgens/abends,
  dünner nachts).
- **Geschwindigkeiten sind plausibel** (Ø 67 km/h, P90 119 km/h) – die
  Kombination aus OSM-Distanz und GTFS-Zeit liefert realistische Werte.
- **Der Servicefilter greift**: von 1.341 Gebiets-Fahrten sind an einem
  Wochentag **350 aktiv**.
- Damit ist die technische Basis für das **dauerhaft laufende Backend** gelegt.

## Grenzen des PoC

- **Sim-Zeit = Fahrplanzeit**: keine freie Simulationsbeschleunigung
  implementiert (Faktor 1:1 gedacht).
- **Lineare Interpolation** zwischen Wegpunkten (keine Kurven-/Neigungslogik).
- **Nur Gebietsanteil**: Fahrten werden am Extrakt-Rand abgeschnitten; kein
  randübergreifender Lauf.
- **Keine Interaktion**: noch keine Spieler-/Stellwerkssteuerung, keine
  Übergabe an Nachbarstellwerke, keine Verspätungen/Störungen.
- **Geschwindigkeit aus Soll-Daten**; kurze Abschnitte mit 1-Minuten-Auflösung
  können ungenau sein.

## Nächste Schritte

1. **Dauerhafte Engine**: Simulationsuhr + Tick-Loop, Züge auch ohne Spieler.
2. **Übergabe/Übernahme**: Züge an Kontrollbereichsgrenzen weiterreichen,
   Spieler übernehmen ein Stellwerk.
3. **Interaktion**: Signale/Weichen/Fahrstraßen (Steuerungsschicht).
4. **Persistenz** nach SQLite (`internal/store`).
5. **Verspätungen/Störungen** (optional GTFS-RT).

## Quellen

- Fahrplan: [gtfs.de / DELFI](https://gtfs.de/) (CC BY 4.0)
- Infrastruktur: [OpenStreetMap](https://www.openstreetmap.org/) (ODbL)
- Zeitmodell angelehnt an die [GTFS-Referenz](https://gtfs.org/documentation/schedule/reference/)
