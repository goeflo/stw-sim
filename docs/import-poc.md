# Import-PoC: OSM-Daten für Darmstadt

Dieser Proof-of-Concept (`cmd/import`) belegt, dass sich die Infrastruktur
**automatisch** aus OpenStreetMap gewinnen lässt. Er lädt einen
Darmstadt-Extrakt, extrahiert Gleise, Weichen, Signale, Stellwerke und
Bahnhöfe, baut daraus einen **routbaren Graphen** und gibt
**Qualitätskennzahlen** aus.

Getestet am **2026-12-02** mit
[BBBike-Extrakt Darmstadt](https://download.bbbike.org/osm/bbbike/Darmstadt/Darmstadt.osm.pbf)
(26,7 MB).

## Ausführen

```bash
# Standard: lädt Darmstadt-Extrakt (Cache unter /tmp/opencode/stw-sim-cache)
go run ./cmd/import

# Eigenen Extrakt verwenden (kein Download):
go run ./cmd/import -input /pfad/zu/gebiet.osm.pbf

# Anderes Gebiet / anderen Ausgabepfad:
go run ./cmd/import -url https://.../Gebiet.osm.pbf -out data/report.json
```

Flags: `-url`, `-input`, `-cache`, `-out`.

Der erzeugte Report liegt in [`data/darmstadt-report.json`](../data/darmstadt-report.json)
(versioniert). Der Rohdatensatz (`*.osm.pbf`) wird **nicht** versioniert
(siehe [`.gitignore`](../.gitignore)).

## Ergebnis (Darmstadt, 2026-12-02)

| Kategorie | Anzahl |
| --- | ---: |
| Gleise (`rail`) | 1.501 Ways / **461,8 km** |
| Weichen (`switch`) | **848** |
| Signale (`signal`) | **1.317** |
| Stellwerke (`signal_box`) | 11 |
| Bahnhöfe / Haltepunkte | 25 / 14 |
| Bahnübergänge (`level_crossing`) | 340 |
| Tram-Gleise (`tram`) | 450 |

**Graph:**

| Kennzahl | Wert |
| --- | ---: |
| Knoten | 10.666 |
| Kanten | 10.850 |
| Zusammenhangskomponenten | 26 |
| größte Komponente | 10.099 Knoten (**94,7 %**) |

**Datenqualität:**

| Kennzahl | Wert |
| --- | ---: |
| Weichen auf Gleisgraph | 659 / 848 (**77,7 %**) |
| Signale auf Gleisgraph | 1.175 / 1.317 (**89,2 %**) |
| Dichte | 183,6 Weichen / 100 km, 285,2 Signale / 100 km |

## Interpretation

- **Feasibility belegt:** Für ein Stadtgebiet wie Darmstadt liegen Gleise,
  Weichen und Signale in **sehr guter Menge** maschinenlesbar vor.
- **Netz ist weitgehend zusammenhängend** (94,7 % in einer Komponente) → ein
  **routbarer Graph** lässt sich ableiten.
- **Qualitätskennzahlen greifen:** ~22 % der Weichen und ~11 % der Signale
  liegen **nicht** auf einem Gleisknoten des Graphen – genau solche
  Abweichungen soll das **Qualitäts-Gate** (Entscheidung
  [D7](entscheidungen.md#d7-genauigkeitsziel-realitätsnah-wo-daten-gut-sind))
  messen.
- **26 Fragmente** (Neben-/Anschlussgleise, Industrie) → das **Scope-Gate**
  kann automatisch nur die relevanten Komponenten aufnehmen.
- **Stellwerke sind selten gemappt** (11 `signal_box`) → Kontrollbereiche
  werden **abgeleitet**, nicht 1:1 übernommen.

## Grenzen des PoC

- Nur **Infrastruktur** – Fahrplandaten (GTFS/NeTEx) sind **noch nicht**
  angebunden.
- **Keine** Fahrstraßen-/Verschlusslogik (muss abgeleitet werden).
- Persistenz derzeit als **JSON-Report**, noch **nicht** in SQLite.
- Streckenlänge zählt überlappende Ways mit (grobe Kennzahl).

## Nächste Schritte

1. **GTFS-Import** und Mapping der Fahrten auf den Graphen.
2. **Fahrstraßen/Signalzuordnung** regelbasiert aus der Topologie ableiten.
3. **Scope-/Qualitäts-Gate** prototypisch implementieren (Schwellenwerte).
4. Persistenz nach **SQLite** (eigenes Domänenmodell, `internal/store`).
5. Weitere Testgebiete, um die regionale Streuung zu messen.

## Quellen

- Extrakt: https://download.bbbike.org/osm/bbbike/Darmstadt/Darmstadt.osm.pbf – abgerufen 2026-12-02
- OSM-Daten unter ODbL – https://www.openstreetmap.org/copyright
