# Steuerungsschicht

Diese Seite beschreibt die **Steuerungsschicht**: Weichen, Signale und
Fahrstraßen als **Kommandos** an die Simulation – mit **Verschluss/Sicherheit**
und **Spieler-Übernahme**. Umgesetzt in [`internal/control`](../internal/control/control.go)
und demonstriert in [`cmd/control`](../cmd/control/main.go); die Engine bindet
sie optional ein.

Getestet am **2026-12-02**.

## Modell

Die Steuerung arbeitet auf einem **Modell** (`data/control-model.json`):

| Element | Bedeutung |
| --- | --- |
| **Bereich** (Area) | Kontrollbereich/Stellwerk mit Weichen, Signalen, Fahrstraßen |
| **Weiche** (Switch) | Stellung `left`/`right` |
| **Signal** | Begriff `stop`/`go` |
| **Fahrstraße** (Route) | verschließt eine Menge Weichen (Sollstellung) und setzt Ein-/Ausfahrsignal |

> **Hinweis:** Das Modell wird derzeit **heuristisch** aus den OSM-Elementen
> erzeugt (Bereiche per Raster, Fahrstraße = bis zu 3 nächstgelegene Weichen
> ver-/entriegeln). Es ist **kein** echtes Signalplan-Abbild – echte
> Fahrstraßen-/Verschlussdaten liegen in OSM nicht vor (siehe
> [datenquellen.md](datenquellen.md)).

## Kommandos

Die Steuerung bietet eine zustandsbehaftete Schnittstelle:

| Kommando | Wirkung |
| --- | --- |
| `TakeControl(area, player)` | Spieler übernimmt einen Bereich |
| `ReleaseControl(area, player)` | Spieler gibt den Bereich frei |
| `SetRoute(area, route, player)` | Fahrstraße einstellen (Weichen ver-/umlegen, Signal Hp) |
| `ReleaseRoute(area, route, player)` | Fahrstraße auflösen (Verschluss frei) |
| `SetSwitch(area, sw, player, pos)` | Weiche umstellen |
| `SetSignal(area, sig, player, asp)` | Signalbegriff setzen |

## Sicherheitsregeln (Verschluss)

- **Übernahme nötig:** Kommandos nur vom **Inhaber** des Bereichs
  (sonst: „wird nicht von einem Spieler gesteuert“).
- **Fahrstraßen-Verschluss:** Eine eingestellte Fahrstraße **sperrt** ihre
  Weichen (`lockedBy`).
- **Konfliktprüfung:** Eine zweite Fahrstraße, die eine bereits **verschlüsselte**
  Weiche nutzt, wird **abgelehnt**.
- **Weichen:** Eine verschlossene Weiche kann **nicht** umgestellt werden.
- **Signale:** Die Fahrstraße setzt das Einfahrsignal auf `go`, das Ausfahrsignal
  auf `stop`; Auflösen setzt das Einfahrsignal zurück auf `stop`.

## Ausführen

```bash
# Steuerungsmodell aus der Datenbank erzeugen
go run ./cmd/control -gen

# Kommando-Demo (scripted)
go run ./cmd/control -demo

# Engine mit geladener Steuerung starten
go run ./cmd/engine -control data/control-model.json
```

Artefakte: [`data/control-model.json`](../data/control-model.json).

## Ergebnis

**Modell:** 84 Bereiche, 708 Weichen, 927 Signale, **927 Fahrstraßen**.

**Demo-Ablauf (Ausschnitt):**

```
Initial                                    | Inhaber=        | Fahrstraßen aktiv: []
Fahrstraße ohne Übernahme stellen          -> ABGELEHNT: Bereich "..." wird nicht von einem Spieler gesteuert
Kontrolle übernehmen (florian)             -> OK
Fahrstraße r1 stellen                      -> OK
konfliktbehaftete Fahrstraße ... stellen   -> ABGELEHNT: Konflikt: Weiche "..." ist durch Fahrstraße "..." verschlossen
verschlossene Weiche ... umstellen         -> ABGELEHNT: Weiche "..." ist durch Fahrstraße "..." verschlossen
Fahrstraße r1 auflösen                     -> OK
Weiche ... nach Auflösung umstellen        -> OK
Kontrolle freigeben                        -> OK
```

**Engine-Integration:** `cmd/engine -control …` lädt 84 Bereiche / 927
Fahrstraßen zusätzlich zur laufenden Simulation.

## Tests

Die Sicherheitslogik ist unit-getestet
([`internal/control/control_test.go`](../internal/control/control_test.go)):
Übernahme-Pflicht, Fahrstraßen-Konflikt, Weichen-Verschluss, Signalverfolgung.

## Interpretation

- **Kommandos + Sicherheit stehen**: Der Kern eines Stellwerks (Fahrstraßen
  ver- und entriegeln, Weichen sperren) ist abgebildet und getestet.
- **Spieler-Übernahme** ist modelliert: Kontrolle gehört genau einem Spieler.
- **Anschlussfähig**: Engine lädt das Modell; die gleiche Schnittstelle kann
  später von der Web-/Game-Client-Schicht über Kommandos genutzt werden.

## Grenzen

- **Fahrstraßen sind heuristisch** (kein echtes Signalplan-Abbild).
- **Züge folgen Signalen** (siehe oben), aber nur **Halt/Fahrt** (kein
  Hp2/Langsamfahrt) und ohne Sichtweite.
- **Keine Übergabe** zwischen Bereichen (Zugweitergabe an Nachbarstellwerk).
- Kommandos sind **in-process**; es gibt noch **keine HTTP-/Game-Client-Anbindung**.

## Züge & Steuerung verbinden (cmd/interlock)

[`cmd/interlock`](../cmd/interlock/main.go) verbindet die Steuerung mit den
Zügen über [`internal/drive`](../internal/drive/drive.go):

- Die Züge beziehen ihre **Signalbegriffe aus der Steuerungsschicht**
  (`control.Aspect`).
- Ein Zug **bremst** vor einem roten Hauptsignal und **hält**; ein
  **Fahrstraßen-Kommando** (`SetRoute`) setzt das Signal auf Fahrt und **gibt
  den Zug frei**.

**Ablauf (Demo, Spieler „florian“):**

1. Spieler übernimmt die Bereiche; alle Signale auf Fahrt, **ein Hauptsignal
   auf Halt** gesetzt.
2. Zug fährt an, **bremst** vor dem roten Signal und hält.
3. Dispatcher (hier scripted) stellt die **Fahrstraße**:
   `SetRoute … -> Signal … auf Fahrt`.
4. Zug fährt weiter bis zum Ziel.

```bash
go run ./cmd/interlock
#   CMD: SetRoute rt_sig_... -> Signal sig_... auf Fahrt
#   ... Zug bremst, hält, fährt nach Freigabe weiter ...
```

Damit ist der Kern geschlossen: **Stellwerk bedient → Signal gestellt → Zug
fährt**. Ergebnis: [`data/interlock-report.json`](../data/interlock-report.json),
[`data/interlock-path.geojson`](../data/interlock-path.geojson).

## Nächste Schritte

1. **Züge befolgen Signale**: Fahrt nur bei `go`; Halt vor `stop`.
2. **Kontrollbereiche & Übergabe**: Züge zwischen Bereichen weiterreichen.
3. **Kommandos über API** (Web-/Game-Client), Rollen/Rechte.
4. **Automatikbetrieb**: nicht besetzte Bereiche automatisch disponieren.
5. **Echte Fahrstraßen** (sofern beschaffbar) statt Heuristik.

## Quellen

- OSM-Tagging Signale/Weichen: [datenquellen.md](datenquellen.md)
- Architektur (Steuerung): [architektur.md](architektur.md)
