# Dokumentation

Willkommen in der Dokumentation zu **stw-sim** (Thema: StellwerkSim).

## Index

| Dokument | Beschreibung |
| --- | --- |
| [stellwerksim.md](stellwerksim.md) | Überblick über StellwerkSim: Zweck, Spielmodi, Stellwerksauswahl, Regionen, Handbuch und Quellen |
| [datenquellen.md](datenquellen.md) | Datenquellen für Topologie, Stellwerke, Weichen, Signale und Fahrpläne (Region Deutschland) |
| [import-poc.md](import-poc.md) | Machbarkeitsnachweis: OSM-Import für Darmstadt (`cmd/import`) |
| [fahrplandaten.md](fahrplandaten.md) | Machbarkeitsnachweis: GTFS-Import (Fahrplan) und Zuordnung zum OSM-Graph |
| [routing.md](routing.md) | Machbarkeitsnachweis: GTFS-Fahrten auf dem OSM-Gleisgraph routen |
| [zeitmodell.md](zeitmodell.md) | Machbarkeitsnachweis: Züge nach Fahrplan bewegen (Zeitmodell) |
| [persistenz.md](persistenz.md) | Persistenz in SQLite: Schema, Import und Simulation aus der Datenbank |
| [engine.md](engine.md) | Engine: dauerhafter Tick-Loop, Simulationsuhr, Snapshots/Events |
| [steuerung.md](steuerung.md) | Steuerungsschicht: Weichen, Signale, Fahrstraßen (Verschluss, Übernahme) |
| [signale.md](signale.md) | Signale & Bremsen: Haupt-/Vorsignal, Bremsweg, Signalverhalten |
| [architektur.md](architektur.md) | Zielbild & technische Architektur: Komponenten, Engine, Persistenz, Web-Schicht, Serveraufteilung und offene Entscheidungen |
| [authentifizierung.md](authentifizierung.md) | Login, Passwort-Hashing, dritter Faktor und E-Mail-Verifizierung des Accounts |
| [entscheidungen.md](entscheidungen.md) | Logbuch der getroffenen Grundsatzentscheidungen (Decision Log) |
| [repository.md](repository.md) | Aufbau des Repositories, Konventionen zum Dokumentieren und Git-Workflow |

## Wie diese Doku aufgebaut ist

- **Eine Datei pro Thema**, benannt in Kleinbuchstaben (`thema.md`).
- Jede Datei beginnt mit einer kurzen Einleitung, was sie enthält.
- Quellen werden am Ende der jeweiligen Datei unter einer Überschrift
  `## Quellen` mit URL und Abrufdatum aufgeführt.
- Noch offene Punkte werden mit `TODO:` gekennzeichnet.

## Neue Seite hinzufügen

1. Neue Datei unter `docs/` anlegen (z. B. `docs/mein-thema.md`).
2. Die Datei hier im **Index** oben verlinken.
3. Die Datei zusätzlich in der Dokumentations-Tabelle im
   [Projekt-README](../README.md) eintragen.
4. Änderung committen und pushen (siehe [repository.md](repository.md)).

## Konventionen im Überblick

- Sprache der Dokumentation: **Deutsch**.
- Format: **Markdown** (GitHub-flavored).
- Fakten immer belegen; Unsicheres klar als solches kennzeichnen.
- Keine Inhalte aus geschützten/login-pflichtigen Bereichen übernehmen.
