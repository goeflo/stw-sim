# Fahrplandaten (GTFS)

Diese Seite beschreibt den **Proof-of-Concept für Fahrplandaten** (`cmd/gtfs`).
Er lädt einen GTFS-Feed, filtert ihn auf ein Gebiet (Default: Darmstadt),
berichtet Fahrplan-Kennzahlen und **verknüpft die Halte mit dem OSM-Gleisgraph**
aus dem [Import-PoC](import-poc.md).

Getestet am **2026-12-02**.

## Datenquelle

- **Feed:** `https://download.gtfs.de/germany/rv_free/latest.zip`
  (**Regionalverkehr Schiene**, Deutschland)
- **Herkunft:** DELFI e.V. / gtfs.de, **CC BY 4.0**
- **Umfang:** 15 MB, `feed_version = latest-rv-free`
- **Gültigkeit** (beim Test): 2026-11-28 – 2026-12-28
- Dateien: `agency`, `feed_info`, `stops`, `routes`, `calendar`,
  `calendar_dates`, `trips`, `stop_times`, `attributions`
  (dieser kostenlose Feed enthält **keine** `shapes.txt`)

## Ausführen

```bash
# Standard: lädt rv_free, filtert auf Darmstadt, matcht gegen OSM (falls vorhanden)
go run ./cmd/gtfs

# Eigenes Gebiet (minLat,minLon,maxLat,maxLon):
go run ./cmd/gtfs -bbox 49.78,8.55,49.96,8.80

# Ohne OSM-Matching / anderen Feed:
go run ./cmd/gtfs -osm "" -url https://download.gtfs.de/germany/fv_free/latest.zip
```

Flags: `-url`, `-input`, `-cache`, `-out`, `-bbox`, `-osm`.

Report: [`data/gtfs-darmstadt-report.json`](../data/gtfs-darmstadt-report.json).

## Ergebnis (Darmstadt, 2026-12-02)

**Feed gesamt:**

| Kennzahl | Wert |
| --- | ---: |
| Halte (`stops`) | 17.493 |
| Linien (`routes`) | 1.042 |
| Fahrten (`trips`) | 139.941 |
| Haltezeiten (`stop_times`) | 2.083.580 |
| Betreiber (`agency`) | viele (bundesweit) |

**Im Gebiet (BBox Darmstadt):**

| Kennzahl | Wert |
| --- | ---: |
| Halte | **31** |
| Linien | **12** |
| Fahrten | **1.341** |

**Betreiber im Gebiet:** DB Regio AG Mitte Region Hessen, Flixtrain,
Hessische Landesbahn, VIAS Rail GmbH, ÖBB.

**Top-Halte nach Abfahrten (Auszug):**

| Halt | Abfahrten |
| --- | ---: |
| Darmstadt Hbf | 1.202 |
| Darmstadt-Arheilgen | 435 |
| Darmstadt-Wixhausen | 435 |
| Erzhausen | 435 |
| Darmstadt Nord | 335 |
| Darmstadt Süd | 312 |
| Darmstadt-Eberstadt | 312 |
| Weiterstadt | 213 |
| Darmstadt Ost | 175 |
| Ober Ramstadt | 175 |

**Verknüpfung GTFS ↔ OSM** (Abstand Halt → nächster OSM-Gleisknoten):

| Distanz | Halte |
| --- | ---: |
| ≤ 25 m | 21 |
| ≤ 50 m | 4 |
| ≤ 100 m | 5 |
| ≤ 200 m | 1 |
| > 200 m | 0 |

→ **30 von 31 Halten (97 %)** liegen ≤ 100 m am Gleis, **alle** ≤ 200 m.

## Interpretation

- **Fahrplandaten sind reichlich und maschinenlesbar vorhanden** – bundesweit
  (Regionalverkehr) und für Darmstadt mit **1.341 Fahrten** im Testfenster.
- **Verknüpfung mit der Infrastruktur funktioniert** (97 % der Halte ≤ 100 m
  zum OSM-Gleis) → Fahrten lassen sich auf den **routbaren Graphen** abbilden.
- **Reale Betreiber/Linien** sind enthalten → realistische Zugfolgen ableitbar.
- Die Daten sind **CC BY 4.0** (Namensnennung), Aktualisierung über stabile
  URLs automatisierbar.

## Grenzen des PoC

- **Kein `shapes.txt`** im kostenlosen Feed → exakter Gleisverlauf muss über das
  OSM-Netz rekonstruiert werden (Routing zwischen Halten).
- Nur **Regionalverkehr Schiene** (`rv_free`); Fernverkehr (`fv_free`) und
  ÖPNV (`nv_free`, 335 MB) sind separate Feeds.
- **Keine Realtime-Daten** (Verspätungen) – separat (GTFS-RT).
- Abbildung Fahrt → Graph ist **noch nicht** implementiert (nur Halte-Matching).

## Nächste Schritte

1. **Routing** der Fahrten über den OSM-Graphen (kürzester Weg zwischen Halten).
2. **Fern-/Nahverkehr** ergänzen (`fv_free`, ggf. regionaler `nv_free`-Ausschnitt).
3. **Zeitmodell** definieren (Sim-Zeit vs. Echtzeit, Takt).
4. **Realtime** (GTFS-RT) optional für dynamische Störungen.
5. Persistenz nach **SQLite** (Fahrplan + Infrastruktur, `internal/store`).

## Quellen

- GTFS-Feed: https://download.gtfs.de/germany/rv_free/latest.zip – abgerufen 2026-12-02
- gtfs.de: https://gtfs.de/ – abgerufen 2026-12-02
- GTFS-Spezifikation: https://gtfs.org/documentation/schedule/reference/ – abgerufen 2026-12-02
