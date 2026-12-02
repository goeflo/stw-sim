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

Wichtig: Das **Original-StellwerkSim ist proprietär** – dessen Daten dürfen
**nicht** übernommen werden. Ebenso sind manche DB-Dienste (z. B. das
Infrastrukturregister ISR) **kostenpflichtig**.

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

## Lizenz & Recht (wichtig!)

- **ODbL (OSM):** Namensnennung + Share-alike für abgeleitete **Datenbanken**.
- **CC BY 4.0 (DELFI):** Namensnennung.
- **Keine Übernahme** proprietärer Daten (STS, Zusi, ggf. DB ISR).
- Attribution sollte im Portal sichtbar sein („Daten © OpenStreetMap-
  Mitwirkende, ODbL“, „Fahrplandaten © DELFI e.V., CC BY 4.0“).
- Vor Veröffentlichung juristisch/definitiv prüfen.

## Offene Fragen

- [ ] Genauigkeitsziel: möglichst **real** (reale Gleise/Signale) oder
      **vereinfacht/fiktiv**?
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
