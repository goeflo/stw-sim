# Repository & Dokumentations-Konventionen

Diese Seite beschreibt den Aufbau des Repositories und die Regeln, nach denen
hier dokumentiert wird.

## Repository

| Eigenschaft | Wert |
| --- | --- |
| Standard-Branch | `main` |
| Remote | `git@github.com:goeflo/stw-sim.git` (SSH) |
| Inhalt | Dokumentation zum Thema StellwerkSim |

## Verzeichnisstruktur

```
.
├── README.md            # Projektüberblick, verlinkt die Doku
└── docs/
    ├── README.md        # Einstieg & Index der Dokumentation
    ├── stellwerksim.md  # Fachliche Infos zu StellwerkSim
    ├── datenquellen.md  # Datenquellen (Topologie, Signale, Fahrpläne)
    ├── import-poc.md    # Machbarkeitsnachweis OSM-Import (Darmstadt)
    ├── fahrplandaten.md # Machbarkeitsnachweis GTFS-Import (Fahrplan)
    ├── routing.md       # Machbarkeitsnachweis Routing auf dem OSM-Graph
    ├── zeitmodell.md    # Machbarkeitsnachweis Zeitmodell (Fahrplan)
    ├── persistenz.md    # Persistenz in SQLite
    ├── engine.md        # Engine (dauerhafter Betrieb)
    ├── steuerung.md     # Steuerungsschicht (Weichen/Signale/Fahrstraßen)
    ├── signale.md       # Signale & Bremsen (Haupt-/Vorsignal)
    ├── architektur.md   # Zielbild & technische Architektur
    ├── authentifizierung.md # Login, Faktoren, E-Mail-Verifizierung
    ├── entscheidungen.md    # Logbuch der Grundsatzentscheidungen
    └── repository.md    # Diese Datei
```

## Konventionen zum Dokumentieren

1. **Sprache:** Deutsch.
2. **Format:** Markdown (GitHub-flavored).
3. **Eine Datei pro Thema**, Dateiname in Kleinbuchstaben, Wörter mit
   Bindestrich getrennt (z. B. `mein-thema.md`).
4. **Einleitung:** Jede Datei beginnt mit 1–2 Sätzen, worum es geht.
5. **Quellen:** Immer am Ende unter `## Quellen` mit URL und **Abrufdatum**.
6. **Offene Punkte:** Mit `TODO:` kennzeichnen.
7. **Trennung von Fakt und Vermutung:** Gesichertes belegen, Unsicheres klar
   als solches markieren.
8. **Keine geschützten Inhalte:** Inhalte aus login-pflichtigen Bereichen
   nicht übernehmen. Nur öffentlich zugängliche Informationen verwenden.
9. **Verlinkung:** Neue Seiten sowohl im [`docs/README.md`](README.md)-Index als
   auch in der Tabelle im [Projekt-README](../README.md) eintragen.

## Git-Workflow

```bash
# Status prüfen
git status

# Änderungen übernehmen
git add docs/ README.md
git commit -m "Doku: <kurze Beschreibung>"

# Auf GitHub pushen
git push
```

### Commit-Nachrichten

Kurze, beschreibende Nachrichten. Empfohlenes Muster:

```
Doku: <was wurde geändert>
```

Beispiele:

- `Doku: StellwerkSim-Überblick ergänzt`
- `Doku: Quellen mit Abrufdatum versehen`

## Authentifizierung

Der Push erfolgt über **SSH**. Der Remote muss auf die SSH-URL zeigen:

```bash
git remote set-url origin git@github.com:goeflo/stw-sim.git
```

Voraussetzung: Der öffentliche Schlüssel ist bei GitHub unter
*Settings → SSH and GPG keys* hinterlegt.

## Lizenz

TODO: Lizenz festlegen (z. B. CC BY-SA für Doku-Inhalte) und hier eintragen.
Bis dahin gelten alle Rechte als vorbehalten.
