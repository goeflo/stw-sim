# Engine (dauerhafter Betrieb)

Diese Seite beschreibt die **Engine**: den Kern, der die Simulation
**kontinuierlich** laufen lässt. Ein Tick-Loop treibt eine Simulationsuhr und
bewegt Züge **nach Fahrplan** – **unabhängig davon, ob ein Spieler anwesend
ist**. Umgesetzt in [`internal/engine`](../internal/engine/engine.go) und
[`cmd/engine`](../cmd/engine/main.go); die Daten kommen aus
[SQLite](persistenz.md).

Getestet am **2026-12-02**.

## Aufbau

```
store (SQLite)  ──►  sim.Build  ──►  []Trajectory  ──►  Engine (Tick-Loop)
                                                          │
                                             Snapshot / Subscribe (Events)
```

- Beim Start lädt die Engine die gerouteten Züge (`sim.Build`) aus der
  Datenquelle (SQLite).
- Der **Tick-Loop** (Standard: 100 ms real) erhöht die **Simulationsuhr** um
  `Tick × Speed` (Zeitfaktor).
- Zu jedem Tick berechnet die Engine die **Positionen** aller aktiven Züge und
  veröffentlicht einen **Snapshot** an Abonnenten.

### Betrieb unabhängig von Spielern

Die Engine besitzt den Zustand und läuft weiter, auch wenn **niemand**
verbunden ist. Spieler-Clients (später Game-Client) würden sich lediglich
**abonnieren** und Kommandos senden – die Simulation selbst hängt nicht davon
ab.

### Zeitfaktor & Takt

| Parameter | Bedeutung | Default |
| --- | --- | --- |
| `-tick` | realer Takt des Loops | 100 ms |
| `-speed` | Sim-Sekunden pro realer Sekunde | 60 (1 Min ≈ 1 s) |

## Ausführen

```bash
go run ./cmd/engine
# Beispiele:
go run ./cmd/engine -from 07:10 -speed 120 -run 6s
go run ./cmd/engine -from 05:00 -to 08:00 -speed 300
go run ./cmd/engine -persist          # schreibt die Sim-Uhr in die DB (meta)
```

Optionen: `-db`, `-bbox`, `-date`, `-from`, `-to`, `-maxsnap`, `-speed`,
`-tick`, `-run`, `-persist`, `-out`, `-geojson`.

Artefakte:
- [`data/engine-report.json`](../data/engine-report.json) – Lauf + finaler Snapshot
- [`data/engine-snapshot.geojson`](../data/engine-snapshot.geojson) – Zugpositionen beim Stopp

## Ergebnis (2026-12-02)

**Lauf 1 – früher Morgen (`-from 05:00`, 60×):**

| Sim-Zeit | aktiv |
| --- | ---: |
| 05:01–05:02 | 1 |
| 05:03–05:04 | 0 |
| 05:05–05:09 | 2 |

**Lauf 2 – Spitze (`-from 07:10`, 120×, `-persist`):**

| Sim-Zeit | aktiv |
| --- | ---: |
| 07:12 | 5 |
| 07:14 | 6 |
| **07:15–07:17** | **7** |
| 07:19 | 6 |

- **Geroutete Züge:** 310 (aktiv am Datum: 350).
- **Spitze:** 7 Züge gleichzeitig (deckt sich mit [zeitmodell.md](zeitmodell.md)).
- **Persistenz:** Die Sim-Uhr wurde in `meta.engine_sim_time = 26520`
  (= 07:22) gespeichert → Neustart/Resume möglich.

## Interpretation

- **Der always-on-Kern steht**: Die Engine läuft in einem Tick-Loop und bewegt
  Züge ohne Zutun von Spielern.
- **Saubere Zustandskapselung**: Snapshot/Subscribe entkoppeln Clients von der
  Simulation (Grundlage für Game-Client & Übergaben).
- **Anschlussfähig an die Datenbank**: Start aus SQLite, Uhr persistierbar.

## Grenzen

- **Noch keine Steuerung**: Signale/Weichen/Fahrstraßen und Spieler-Kommandos
  fehlen (Steuerungsschicht).
- **Keine Übergabe/Übernahme**: Züge werden noch nicht an Kontrollbereiche
  weitergereicht bzw. von Spielern übernommen.
- **Ein Prozess** (bewusst, siehe [D2](entscheidungen.md#d2-ein-serverprozess-modularer-monolith)).
- Der Zustand selbst (Positionen) wird **noch nicht** in der DB gehalten –
  nur die Sim-Uhr; nach Neustart wird aus dem Fahrplan neu berechnet.

## Nächste Schritte

1. **Steuerungsschicht**: Signale/Weichen/Fahrstraßen als Kommandos.
2. **Kontrollbereiche & Übergabe**: Züge zwischen Stellwerken weiterreichen.
3. **Spieler-Übernahme**: Kommando-Kanal + Rollen (Fahrdienstleiter).
4. **Zustands-Snapshots** in SQLite (Meilensteine, Wiederaufsetzen).
5. **HTTP/Web-Schicht** (Portal + Game-Client) auf die Engine setzen.

## Quellen

- Zeitmodell: [zeitmodell.md](zeitmodell.md)
- Architektur: [architektur.md](architektur.md)
