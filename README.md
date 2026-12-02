# stw-sim

Neuimplementierung von **StellwerkSim** (STS) – eine Simulation klassischer
Eisenbahn-Gleisbildstellwerke – mit anderer Technologie: **Go-Backend**,
**SQLite** und einem **Browser-Frontend**.

Das Repository enthält Konzept, Architektur und Dokumentation. Der Schwerpunkt
liegt auf nachvollziehbar dokumentierten Inhalten (Quellen, Stand, offene
Fragen).

## Dokumentation

Die vollständige Dokumentation liegt im Verzeichnis [`docs/`](docs/):

| Dokument | Inhalt |
| --- | --- |
| [`docs/README.md`](docs/README.md) | Einstieg und Übersicht der Dokumentation |
| [`docs/stellwerksim.md`](docs/stellwerksim.md) | Was ist StellwerkSim? Spielmodi, Regionen, Handbuch, Quellen |
| [`docs/datenquellen.md`](docs/datenquellen.md) | Woher kommen Topologie, Weichen, Signale und Fahrpläne (Region Deutschland)? |
| [`docs/import-poc.md`](docs/import-poc.md) | Machbarkeitsnachweis: OSM-Import für Darmstadt (Gleise/Weichen/Signale → Graph) |
| [`docs/architektur.md`](docs/architektur.md) | Zielbild & technische Architektur (Engine, Domäne, Persistenz, Web, Serveraufteilung) |
| [`docs/authentifizierung.md`](docs/authentifizierung.md) | Login, Passwort, dritter Faktor und E-Mail-Verifizierung |
| [`docs/entscheidungen.md`](docs/entscheidungen.md) | Logbuch der getroffenen Grundsatzentscheidungen |
| [`docs/repository.md`](docs/repository.md) | Aufbau des Repos, Konventionen zum Dokumentieren, Workflow |

> **Hinweis:** Inhalte, die nur nach Anmeldung sichtbar sind (Profil,
> gebuchte Stellwerke, Forum intern), sind hier bewusst **nicht** enthalten.
> Es werden ausschließlich öffentlich zugängliche Informationen dokumentiert.

## Aufbau

```
.
├── README.md            # Diese Datei – Projektüberblick
├── go.mod / go.sum      # Go-Modul
├── cmd/
│   └── import/          # PoC: OSM-Import (Gleise/Weichen/Signale → Graph)
├── data/
│   └── darmstadt-report.json  # Beispiel-Ergebnis des Imports
└── docs/                # Ausführliche Dokumentation
    ├── README.md        # Einstieg & Index der Doku
    ├── stellwerksim.md  # Fachliche Infos zu StellwerkSim
    ├── datenquellen.md  # Datenquellen (Topologie, Signale, Fahrpläne)
    ├── import-poc.md    # Machbarkeitsnachweis OSM-Import (Darmstadt)
    ├── architektur.md   # Zielbild & technische Architektur
    ├── authentifizierung.md # Login, Faktoren, E-Mail-Verifizierung
    ├── entscheidungen.md    # Logbuch der Grundsatzentscheidungen
    └── repository.md    # Repo- und Doku-Konventionen
```

## Stand

Der erste Machbarkeitsnachweis ist umgesetzt: Der OSM-Importer
[`cmd/import`](cmd/import/main.go) zieht einen **Darmstadt-Extrakt** und baut
einen routbaren Graphen (vgl. [`docs/import-poc.md`](docs/import-poc.md)).
Ergebnis: 1.501 Gleis-Ways / 461,8 km, 848 Weichen, 1.317 Signale, größte
Graphkomponente 94,7 %.

## Mitwirken / Dokumentieren

Beim Ergänzen der Dokumentation bitte die Konventionen in
[`docs/repository.md`](docs/repository.md) beachten. Kurzfassung:

- Neue Themen als eigene `.md`-Datei unter `docs/` anlegen.
- Jede neue Datei sowohl im `docs/README.md`-Index als auch in der
  Dokumentations-Tabelle oben verlinken.
- Quellen immer mit URL und Abrufdatum angeben.
- Zwischen **gesicherten Fakten** und **Vermutungen/To-Do** unterscheiden.

## Lizenz

TODO – siehe [`docs/repository.md`](docs/repository.md).
