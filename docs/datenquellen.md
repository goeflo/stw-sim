# Datenquellen (Region Deutschland)

Diese Seite sammelt, **woher die Daten** für die Simulation kommen können:
Streckentopologie, Stellwerke, Weichen, Signale und Fahrpläne. Zunächst wird
nur **Deutschland** als Region betrachtet.

> Status: Recherche (Stand 2026-12-02). Lizenzangaben wurden nach bestem
> Wissen zusammengestellt, sind aber **vor einer Veröffentlichung zu prüfen**.

## Überblick: Welche Daten braucht die Simulation?

| Kategorie | Beschreibung | Zweck in der Simulation |
| --- | --- | --- |
| **Topologie** | Gleisverläufe, Strecken, Verzweigungen | Zugbewegung, Nachbarschaften |
| **Anlagen** | Weichen, Signale, Gleissperren | Stellbare Elemente im Gleisbild |
| **Stellwerke** | Grenzen der Kontrollbereiche, Bedienerplatz | Kontrollbereiche/Übergaben |
| **Betriebsstellen** | Bahnhöfe, Haltepunkte, Koordinaten | Anzeige, Zuordnung |
| **Fahrplan** | Züge, Zeiten, Linien, Fahrtverläufe | realistische Zugbewegung |
| **Realtime (optional)** | aktuelle Änderungen/Verspätungen | dynamische Simulation |
| **Fahrzeuge** | Fahrzeug-/Wagenreihung | optional, Detailtiefe |

## Empfohlener Daten-Stack (Deutschland)

| Zweck | Empfehlung | Lizenz |
| --- | --- | --- |
| Topologie, Weichen, Signale | **OpenStreetMap** + OpenRailwayMap-Tagging | ODbL |
| Betriebsstellen/Infrastruktur (Bahnhof) | **OSM** + **DB OpenStation API** | ODbL / offen (prüfen) |
| Fahrplan (Soll) | **GTFS Deutschland** (DELFI) | CC BY 4.0 |
| Realtime/Verkehrslage (optional) | **DB Timetables API** | offen (prüfen) |
| Austausch-/Zielformat | **railML 3** (Infrastructure/Timetable/Interlocking) | offen (railML.org) |

### Für Automatisierung: Datei-Extrakte statt Public-API

Die **öffentliche Overpass-API ist für automatisierte, wiederkehrende Updates
nicht geeignet** – sie ist für menschliche/browserbasierte Nutzung gedacht und
war bei Tests überlastet (HTTP 502/406). Für den automatischen Betrieb gilt:

- **Primär:** regelmäßig **Geofabrik-Extrakte** (`.osm.pbf`) laden –
  `germany-latest.osm.pbf` wird **täglich** neu erzeugt (bei Tests: ~4,9 GB,
  Stand 2026-12-02); zusätzlich existieren **Jahres-Snapshots**.
- **Optional:** eine **eigene Overpass-Instanz** für gezielte Abfragen.
- Der Import läuft dann **offline** gegen die heruntergeladene Datei – robust,
  wiederholbar und unabhängig von API-Limits.

Wichtig: Das **Original-StellwerkSim ist proprietär** – dessen Daten dürfen
**nicht** übernommen werden. Ebenso sind manche DB-Dienste (z. B. das
Infrastrukturregister ISR) **kostenpflichtig**.

## Machbarkeit & Risiko

**Einschätzung: Eine vollautomatische Datenversorgung ist realistisch – mit
klar benannten Grenzen.** Es gibt maschinenlesbare, regelmäßig aktualisierte
Quellen:

| Quelle | Inhalt | Aktualisierung | Automatisierbar |
| --- | --- | --- | --- |
| Geofabrik `germany-latest.osm.pbf` | Topologie, Weichen, Signale, Stellwerke | **täglich** (getestet 2026-12-02) | **ja** |
| DELFI GTFS/NeTEx | Fahrpläne (Soll) | regelmäßig | **ja** |
| DB OpenStation | Bahnhofsinfrastruktur | API | **ja** |

### Datenumfang Deutschland (OSM, Stand 2026-12-02)

OSM-Tag-Zähler für Deutschland (taginfo/Geofabrik):

| Tag | Anzahl | Bedeutung |
| --- | ---: | --- |
| `railway=rail` | 227.004 | Gleisstücke (Ways) |
| `railway=switch` | 127.997 | **Weichen** |
| `railway=signal` | 207.514 | **Signale** |
| `railway=signal_box` | 3.042 | **Stellwerke** |
| `railway=level_crossing` | 59.381 | Bahnübergänge |
| `railway=station` / `railway=halt` | 4.408 / 4.394 | Bahnhöfe / Haltepunkte |

→ Die Infrastruktur ist in **erheblicher Menge maschinenlesbar** vorhanden.
Verteilung und Qualität sind aber **regional unterschiedlich** (→ Qualitäts-Gate).

> **Empirisch bestätigt:** Prototyp-Importe für **Darmstadt** fanden 848
> Weichen, 1.317 Signale und ein zu 94,7 % zusammenhängendes Gleisnetz
> ([import-poc.md](import-poc.md)) sowie 1.341 Fahrten und 30/31 Halte ≤ 100 m
> am Gleis ([fahrplandaten.md](fahrplandaten.md)) – **beide Datenpfeiler
> tragen**.

**Deterministisch ableitbar (ohne Handarbeit):**

- Fahrstraßen-/Verschlusslogik aus der Gleis-**Topologie** (Konnektivität +
  Weichen) über Regeln.
- Kontrollbereichsgrenzen aus der Zuordnung von Stellwerken/Betriebsstellen.
- Zuordnung von Signalen/Weichen zu Gleisabschnitten aus der Geometrie.

**Nicht automatisch vorhanden (das eigentliche Risiko):**

- **Fahrstraßen-/Verschlusslogik** – OSM liefert nur Elemente, keine Logik.
- **Vollständigkeit der Signale** in OSM **variiert** je Region.
- Exakte **Gleisbelegung** innerhalb von Bahnhöfen (GTFS ist gröber).

**Gegenmaßnahmen (damit keine Handarbeit nötig wird):**

- Alles **algorithmisch erzeugen** – niemals Einzelelemente von Hand pflegen.
- **Qualitäts-Gate**: Der Import wird **nicht aktiviert**, wenn Kennzahlen
  (z. B. Weichen pro Strecken-km, Signale pro Bahnhof) Schwellenwerte
  unterschreiten.
- **Versionierung + automatischer Rollback** auf den letzten guten Stand.
- Fehlende Elemente → **regelbasierter Fallback** (z. B. Blocksignale
  generieren), statt manueller Nachbearbeitung.
- **Scope-Gate**: Zu lückenhafte Gebiete werden automatisch **nicht** ins
  angebotene Netz aufgenommen.

> **Kernkonsequenz:** Voraussetzung ist eine **deterministische,
> selbstprüfende Pipeline**. Datenqualität wird zur **Kennzahl mit Automatik**,
> nicht zur manuellen Aufgabe. Die Pflege der Rohdaten passiert **upstream**
> (OSM-Community, DELFI) – das Projekt liest nur.

## Quellen im Detail

### 1. OpenStreetMap (OSM) & OpenRailwayMap

OSM ist die wichtigste offene Quelle für die **Infrastruktur**. Relevante Tags
(u. a.):

- `railway=rail` / `railway=light_rail` / `railway=subway` – Gleise
- `railway=switch` – **Weichen**
- `railway=signal` sowie `railway:signal:*` (z. B. `railway:signal:main`) –
  **Signale**
- `railway=signal_box` – **Stellwerke** (inkl. `railway:signal_box=track_diagram`)
- `railway=station` / `railway=halt` / `public_transport=stop_position` –
  Betriebsstellen
- `railway=route` / Routen-Relationen – Streckenverläufe
- `maxspeed`, `electrified`, `gauge`, `track_ref` – weitere Betriebsparameter

**Zugriff auf die Daten:**

- **Overpass API** – gezielte Abfragen (z. B. nur Weichen/Signale in einer
  Bounding Box) → gut für Prototypen.
- **Geofabrik-Extracts** (`.osm.pbf`) – Deutschland-Gesamtextrakt für
  Massenimport.
- Werkzeuge: **osmium**, **osm2pgsql**, **Overpass Turbo**.

OpenRailwayMap (ORM) hat **keinen eigenen Datenbestand**, sondern rendert OSM.
Die **ORM-API** liefert die zugrunde liegenden OSM-Daten.

- **Pro:** flächendeckend, detailliert (Weichen/Signale), aktiv gepflegt,
  frei nutzbar.
- **Contra:** Datenqualität/-vollständigkeit variiert; **keine**
  Fahrstraßen-/Verschlusslogik; Signalfunktionen nicht immer eindeutig.
- **Lizenz:** ODbL → **Share-alike und Namensnennung** beachten.

### 2. Fahrplandaten: GTFS / NeTEx (DELFI)

Der deutschlandweite Soll-Fahrplan wird über **DELFI e.V.** bereitgestellt und
als **GTFS** bzw. **NeTEx** veröffentlicht:

- [GTFS für Deutschland (gtfs.de)](https://gtfs.de/) – generierte Feeds,
  u. a. `de_full` (alle ÖPNV), `de_nv` (Nahverkehr), `de_fv` (Fernverkehr).
- [OpenData ÖPNV](https://opendata-oepnv.de/) – DELFI-Datensatz,
  deutschlandweite Soll-Fahrplandaten (GTFS/NeTEx), teils archiviert.

Enthaltene Dateien (GTFS): `stops`, `routes`, `trips`, `stop_times`,
`calendar`/`calendar_dates`, `shapes` (Geometrie), `agency`.

- **Pro:** echte Fahrpläne, bundesweit, standardisiert; `shapes.txt` liefert
  Fahrtgeometrien, die auf die OSM-Topologie gemappt werden können.
- **Contra:** Fahrplandaten sind grober als die Gleistopologie (kein exakter
  Gleiswechsel innerhalb von Bahnhöfen).
- **Lizenz:** DELFI-Daten unter **CC BY 4.0** (Namensnennung).

### 3. DB InfraGO – offene Schnittstellen

- **OpenStation API** – offene Infrastrukturdaten der Personenbahnhöfe
  (strukturierte Bahnhofsdaten, Standards).
- **Timetables API** – aktuelle Verkehrslage/Fahrplaninformationen
  ([developers.deutschebahn.com](https://developers.deutschebahn.com/)).
- **ISR Data Service** – Daten aus dem Infrastrukturregister (Bahnsteige,
  Betriebsstellen, Streckenabschnitte, Tunnel) – **kostenpflichtig**.
- Portal: [data.deutschebahn.com](https://data.deutschebahn.com/opendata).

> Nutzungsbedingungen je API **einzeln prüfen**.

### 4. Behörden & Statistik

- **Bundesnetzagentur** – Datenportal u. a. Streckennetzentwicklung,
  Marktdaten ([bundesnetzagentur.de](https://www.bundesnetzagentur.de/DE/Fachthemen/Datenportal/start.html)).
- **Eisenbahn-Bundesamt (EBA)** – u. a. Lärmkartierung, IZB-Berichte.

Für **Topologie/Weichen/Signale** sind diese Quellen **weniger geeignet** –
eher für Kontext und Validierung.

### 5. railML (Austausch-/Zielformat)

[railML](https://railml.org/) ist ein offener XML-Standard mit Subschemas für
**Infrastructure**, **Timetable**, **Rolling Stock** und **Interlocking**
(Signale/Fahrstraßen). Er eignet sich als **Ziel-/Austauschformat** des
eigenen Importers – falls perspektivisch Daten aus Planungswerkzeugen
eingespielt werden sollen.

### 6. Weitere

- **Wikidata/Wikipedia** – Stammdaten zu Betriebsstellen.
- **OpenTrack** – Simulations-/Analysewerkzeug für Bahnbetrieb (Referenz).
- **Zusi** – Train-Simulator mit offiziellen Gleisplänen, aber **proprietär** →
  nicht ohne Genehmigung nutzbar.

## Daten-Pipeline (Skizze)

```
OSM (.osm.pbf / Overpass) ─┐
GTFS/NeTEx (DELFI) ────────┤
DB OpenStation/Timetables ─┘
        │
        ▼
  Import-Jobs (Go)
   1. Laden           (Extracts herunterladen)
   2. Parsen/Normalis. (osmium/osm2pgsql bzw. GTFS-Parser in Go)
   3. Verknüpfen      (Stops→OSM-Knoten, shapes→Gleisverlauf,
                       Signale/Weichen→Gleisabschnitte)
   4. Konvertieren    (internes Domänenmodell in internal/world)
   5. Persistieren    (SQLite, versioniert)
        │
        ▼
   Simulationskern (Engine)
```

Die Import-Schritte sollten **separat vom Spielbetrieb** laufen (eigene
`cmd/`-Tools), damit Rohdaten und Laufzeit-Zustand getrennt bleiben.

## Automatische Aktualisierung

Ziel: **einmal pro Jahr oder halbjährlich** neu einlesen – **ohne manuelle
Datenmanipulation**. Empfohlener Ablauf:

1. **Fetch** (geplant, z. B. per Cron/Automation):
   - `germany-latest.osm.pbf` (Geofabrik, täglich)
   - DELFI GTFS/NeTEx (opendata-oepnv / gtfs.de)
   - optional: DB OpenStation
   - Jede Quelle mit **Datum + Checksumme** protokollieren.
2. **Build** (deterministisch, offline): PBF parsen (osmium/osm2pgsql oder
   Go-Parser), GTFS/NeTEx parsen, verknüpfen, Regeln anwenden → internes
   Modell.
3. **Validate** (automatische Qualitätsprüfung):
   - Kennzahlen je Region/Stellwerk (Abdeckung Signale/Weichen, Ausreißer).
   - **Gate:** Bei Unterschreitung wird das Update **nicht** aktiviert.
4. **Persist & Versionieren:** neues Daten-Set mit Version/Datum in SQLite.
5. **Aktivieren:** atomarer (blue/green) Wechsel; der **letzte gute Stand**
   bleibt bis zur erfolgreichen Validierung aktiv (**Rollback**).

Eigenschaften:

- **Idempotent:** gleiche Eingabe → gleiches Ergebnis.
- **Reproduzierbar:** Version/Datum jeder Quelle wird festgehalten.
- **Ohne Handarbeit:** Die „Konfiguration" ist ein **Regelwerk**, kein
  Einzeldatenbestand.

> Bei Tests waren die **öffentlichen Overpass-Endpunkte** überlastet
> (`502`/`406`/`server too busy`) – ein weiteres Argument für den Import aus
> **Datei-Extrakten** statt über die Public-API.

## Lizenz & Recht (wichtig!)

- **ODbL (OSM):** Namensnennung + Share-alike für abgeleitete **Datenbanken**.
- **CC BY 4.0 (DELFI):** Namensnennung.
- **Keine Übernahme** proprietärer Daten (STS, Zusi, ggf. DB ISR).
- Attribution sollte im Portal sichtbar sein („Daten © OpenStreetMap-
  Mitwirkende, ODbL“, „Fahrplandaten © DELFI e.V., CC BY 4.0“).
- Vor Veröffentlichung juristisch/definitiv prüfen.

## Offene Fragen

- [x] Genauigkeitsziel: **realitätsnah, wo die Daten gut sind** (automatisches
      Scope-Gate) – siehe [Entscheidung D7](entscheidungen.md#d7-genauigkeitsziel-realitätsnah-wo-daten-gut-sind).
- [ ] Schwellenwerte für das **Qualitäts-Gate** festlegen (Abdeckung, Dichte).
- [ ] Welche Gebiete erfüllen die Schwelle? (automatischer Scope)
- [ ] Wie wird **Fahrstraßen-/Verschlusslogik** modelliert? OSM liefert nur
      Elemente, **keine** Fahrstraßen – diese müssen selbst abgeleitet/gepflegt
      werden.
- [ ] Zuordnung von Signalen/Weichen zu **Kontrollbereichen/Stellwerken**
      (OSM `signal_box` + räumliche Zuordnung).
- [ ] Umgang mit **OSM-Datenlücken** (fehlende Signale/Weichen).
- [ ] Nur **DB InfraGO** oder auch Privateisenbahnen?
- [ ] Realtime-Daten (Verspätungen) einbeziehen – ja/nein, welche Quelle?
- [ ] Zielformat intern: eigenes Schema vs. railML – und wie exportierbar?

## Quellen

- Geofabrik Deutschland-Extrakt: https://download.geofabrik.de/europe/germany.html – abgerufen 2026-12-02 (Datei `germany-latest.osm.pbf`, Last-Modified 2026-12-02)
- taginfo (Deutschland, Geofabrik): https://taginfo.geofabrik.de/europe:germany/ – abgerufen 2026-12-02
- GTFS für Deutschland: https://gtfs.de/ – abgerufen 2026-12-02
- OpenData ÖPNV / DELFI: https://opendata-oepnv.de/ – abgerufen 2026-12-02
- OSM Wiki, `railway=switch`: https://wiki.openstreetmap.org/wiki/DE:Tag:railway%3Dswitch – abgerufen 2026-12-02
- OSM Wiki, `railway=signal`: https://wiki.openstreetmap.org/wiki/DE:Tag:railway%3Dsignal – abgerufen 2026-12-02
- OSM Wiki, `railway=signal_box`: https://wiki.openstreetmap.org/wiki/DE:Tag:railway%3Dsignal_box – abgerufen 2026-12-02
- OpenRailwayMap (Tagging Deutschland): https://wiki.openstreetmap.org/wiki/OpenRailwayMap/Tagging_in_Germany – abgerufen 2026-12-02
- DB API Marketplace (OpenStation, Timetables, ISR): https://developers.deutschebahn.com/ – abgerufen 2026-12-02
- DB Open Data: https://data.deutschebahn.com/opendata – abgerufen 2026-12-02
- DB InfraGO OpenStation: https://www.dbinfrago.com/web/bahnhoefe/offene-bahnhofsdaten-13771228 – abgerufen 2026-12-02
- Bundesnetzagentur Datenportal (Eisenbahn): https://www.bundesnetzagentur.de/DE/Fachthemen/Datenportal/start.html – abgerufen 2026-12-02
- Eisenbahn-Bundesamt: https://www.eba.bund.de/ – abgerufen 2026-12-02
- railML: https://railml.org/ – abgerufen 2026-12-02
