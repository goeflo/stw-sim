# Signale & Bremsen (Haupt-/Vorsignal)

Diese Seite beantwortet die Frage nach den Signalarten und beschreibt, wie Züge
**Signalen folgen**: Hauptsignale können **Halt** gebieten; ein **Vorsignal**
kündigt das an („Halt erwarten“), und der Zug bremst rechtzeitig. Umgesetzt in
[`cmd/signals`](../cmd/signals/main.go); die Signaltypen kommen aus der
[Datenbank](persistenz.md).

Getestet am **2026-12-02**.

## Signalarten (deutsche Signalordnung)

| Signal | Kürzel | Bedeutung |
| --- | --- | --- |
| **Hauptsignal** | **Hp** | Sperrt/erlaubt den Gleisabschnitt: `Hp0` (Halt), `Hp1` (Fahrt), `Hp2` (Fahrt mit Langsamfahrt) |
| **Vorsignal** | **Vr** | Kündigt den Begriff des **nächsten Hauptsignals** an: `Vr0` (Halt erwarten), `Vr1` (Fahrt erwarten), `Vr2` (Langsamfahrt erwarten) |
| **Kombinationssignal** | **Ks** | Kombiniert Haupt- und Vorsignalfunktion in einem Signalschirm |

Also **ja**: Es gibt Hauptsignale (Hp) **und** Ankündigungs-/Vorsignale (Vr).
Das Vorsignal steht im **Bremswegabstand** vor dem Hauptsignal. Zeigt es
`Vr0`, muss der Fahrdienstleiter-/Fahrzeugführer so bremsen, dass der Zug **am
Hauptsignal zum Stehen** kommt.

## OSM-Mapping

In OpenStreetMap werden die Signalarten über Unter-Schlüssel abgebildet:

- `railway:signal:main` → **Hauptsignal**
- `railway:signal:distant` → **Vorsignal**
- `railway:signal:combined` → **Kombinationssignal**

Der Importer klassifiziert sie (`classifySignal`). Ergebnis für den
Darmstadt-Extrakt:

| Typ | Anzahl |
| --- | ---: |
| Hauptsignal (`main`) | 326 |
| Vorsignal (`distant`) | 204 |
| Kombination (`combined`) | 183 |
| ohne Untertyp | 604 |

## Bremsmodell

- **Bremsweg** aus Geschwindigkeit und Verzögerung:
  `d = v² / (2 · b)` (z. B. `b = 0.7 m/s²`).
- **Vorsignal `Vr0`** kündigt das rote Hauptsignal an → der Zug beginnt **im
  Bremswegabstand** zu verzögern.
- **Hauptsignal `Hp0`** → Zielgeschwindigkeit `0` am Signal (mit Sicherheits-
  abstand, Standard 30 m).
- Zulässige Geschwindigkeit an Position `x` vor einem roten Hauptsignal:
  `v_zul = √(2 · b · (d_Signal − Abstand − x))`.
- Die tatsächliche Geschwindigkeit ist das **Minimum** aus Fahrplan-Soll und
  Signal-Limit; die Bremsung erfolgt mit `b` (Verzögerung), die Beschleunigung
  mit `a`.

## Ausführen

```bash
go run ./cmd/signals
# Optionen: -trip, -depth, -accel, -brake, -margin, -maxspeed, -dt, -run
```

Ablauf: Ein Zug wird gewählt, die Signale aus der DB werden auf die Strecke
**projiziert**, ein **Hauptsignal auf Halt** gesetzt (das davor liegende
Vorsignal zeigt „Halt erwarten“). Nach kurzer Standzeit wird das Hauptsignal
auf **Fahrt** gestellt (simulierte Fahrstraßen-/Spieleraktion).

## Ergebnis (Beispiel: RB75, 18,4 km)

| Größe | Wert |
| --- | ---: |
| Hauptsignal auf Halt | bei **1.222 m** |
| Zughalt | bei **1.192 m** (30 m Abstand) |
| Vorsignal „Halt erwarten“ | davor |
| Bremsbeginn (rechnerisch) | bei ~**1.009 m** |
| Fahrdynamik | a = 0,5 m/s², b = 0,7 m/s² |

**Fahrverlauf (Auszug):**

| t | km | v | Limit | Ereignis |
| ---: | ---: | ---: | ---: | --- |
| Start | 0,000 | 0 km/h | 147 km/h | Anfahrt |
| … | 1,200 | 0,9 km/h | 0 km/h | **Halt am Hauptsignal** |
| +30 s | 1,200 | 0 km/h | 158 km/h | **Hauptsignal auf Fahrt** |
| … | 1,704 | 57,7 km/h | 158 km/h | Weiterfahrt |
| … | 18,392 | 78,7 km/h | 158 km/h | Ende |

→ Der Zug **bremst auf das rote Hauptsignal zu** und hält davor; nach
Signalwechsel auf Fahrt fährt er weiter. Das Vorsignal macht die Bremsung im
Bremsweg **vorhersehbar**.

## Interpretation

- **Hp/Vr sind modelliert**: Hauptsignale sperren, Vorsignale kündigen an.
- **Bremsen ist physikalisch plausibel** (Bremswegformel, Verzögerung).
- Die Signaltypen kommen **real** aus OSM und werden unterschieden.

## Grenzen

- **Keine echte Signal-Fahrstraßen-Zuordnung** (OSM liefert keine Signalpläne).
- **Keine Sichtweite/Reaktion** modelliert (der Zug „kennt“ das nächste Signal).
- **Hp2/Langsamfahrt** und signalisierte Geschwindigkeiten sind noch nicht
  umgesetzt (nur Halt/Fahrt).
- Weichen-/Fahrstraßenwirkung aus der [Steuerungsschicht](steuerung.md) ist
  noch **nicht** mit dem Zuglauf verbunden (getrennte Modelle).

## Nächste Schritte

1. **Steuerung ↔ Züge verbinden**: Signale/Weichen aus `control` wirken auf die
   Züge (Fahrstraße stellen → Zug fährt).
2. **Hp2/Langsamfahrt** und signalisierte Geschwindigkeiten.
3. **Flankenschutz/Verschluss** auf Zugbewegungen anwenden.
4. **Übergabe** an Nachbarbereiche.

## Quellen

- OSM-Tagging Signale: https://wiki.openstreetmap.org/wiki/DE:Tag:railway%3Dsignal – abgerufen 2026-12-02
- OpenRailwayMap-Tagging Deutschland: https://wiki.openstreetmap.org/wiki/OpenRailwayMap/Tagging_in_Germany – abgerufen 2026-12-02
- Bremsweg: physikalische Grundlagen (`v² = 2·a·s`)
