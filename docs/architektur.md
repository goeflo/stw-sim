# Architektur & Konzept

Diese Seite beschreibt das Zielbild und die technische Architektur einer
**Neuimplementierung von StellwerkSim (STS) mit anderer Technologie**:
Go-Backend, SQLite als Datenbank, Frontend im Browser.

> Status: Entwurf (Stand 2026-12-02). Einzelne Punkte sind noch offen und
> unter [Offene Entscheidungen](#offene-entscheidungen) gesammelt. Bereits
> getroffene Grundsatzentscheidungen: siehe
> [entscheidungen.md](entscheidungen.md).

## Zielbild

- Simulation eines klassischen Gleisbildstellwerks im **Browser**.
- Das Backend **läuft dauerhaft** und simuliert Zugbewegungen auch dann,
  wenn kein Spieler ein Stellwerk bespielt (Automatikbetrieb).
- Züge werden an den Grenzen der Kontrollbereiche **von einem Stellwerk an
  das nächste übergeben**.
- Meldet sich ein Spieler an einem Stellwerk an, **übernimmt er die
  Kontrolle** über Stellwerk und Züge und stellt Signale, Weichen und Wege.

## Kernanforderungen

1. **Dauerhafte Simulation** über einen festen Tick-Loop – unabhängig davon,
   ob ein Spieler anwesend ist.
2. **Automatikbetrieb**: Nicht besetzte Stellwerke werden vom System gesteuert,
   damit Züge auch ohne Spieler weiterfahren.
3. **Zugübergabe** zwischen benachbarten Kontrollbereichen/Stellwerken.
4. **Spielerübernahme**: Ein Spieler kann die Kontrolle eines Stellwerks
   übernehmen; seine Kommandos werden gegen die Stellwerksregeln validiert.
5. **Browser-Frontend** (Website mit Go-Templates und htmx).
6. **Persistenz** in SQLite, so gekapselt, dass ein späterer Wechsel der
   Datenbank möglich ist.

## Komponenten

| Komponente | Verantwortung |
| --- | --- |
| **Engine (Simulationskern)** | Tick-Loop, Zugbewegung, Zeitmodell, Übergabe zwischen Stellwerken, Automatikbetrieb |
| **World (Domänenmodell)** | Regionen, Stellwerke, Kontrollbereiche, Gleise, Signale, Weichen, Fahrstraßen, Züge, Fahrpläne |
| **Control (Steuerung)** | Spieler-Kommandos, Validierung (Sicherheitsregeln), Konfliktbehandlung |
| **Store (Persistenz)** | SQLite-Zugriff hinter Repository-Interfaces, Migrationen, Snapshots/Journal |
| **Portal (Internetseite)** | HTTP-Server, Go-`html/template`, htmx: Spielinfos, laufende Stellwerke, aktive Spieler, Konto |
| **Game-Client (Gleisbild)** | Browser-Anwendung zur Stellwerksbedienung – Technologie offen, **nicht** Go-Templates/htmx |
| **Auth** | Registrierung, Login, Passwort-Hashing, 3. Faktor, E-Mail-Verifizierung, Sessions |
| **Realtime** | Live-Aktualisierung (SSE oder WebSocket) für Portal und Game-Client |

### 1. Engine – Simulationskern

- **Tick-Loop** mit konfigurierbarer Frequenz (z. B. 1 s), treibt alle
  zeitabhängigen Vorgänge (Zugbewegung, Fahrstraßenauflösung, Übergaben).
- Erste Umsetzung: [`internal/engine`](../internal/engine/engine.go)
  (Tick-Loop, Simulationsuhr, Snapshots/Subscribe) – Details in
  [engine.md](engine.md).
- **Automatikbetrieb**: Für jedes nicht besetzte Stellwerk entscheidet die
  Engine, wie Züge durchgeleitet werden (Dispatcher/Autopilot).
- **Zeitmodell**: Simulationszeit getrennt von Echtzeit; Beschleunigung
  möglich (TODO: Faktor festlegen).
- **Übergabe**: Verlässt ein Zug einen Kontrollbereich, wird er an das
  Nachbarstellwerk übergeben (Event + Zustandsübergabe).

### 2. World – Domänenmodell

Reines Go-Datenmodell ohne Abhängigkeit zur Persistenz oder Web-Schicht.
Enthält die Topologie (statisch) und den dynamischen Zustand (Züge,
Signalstellungen, belegte Fahrstraßen).

### 3. Control – Steuerung & Validierung

- Nimmt **Kommandos** entgegen (z. B. „Fahrstraße von A nach B stellen“).
- Prüft sie gegen die Stellwerksregeln und lehnt ungültige/unsichere
  Kommandos ab.
- Trennt klar zwischen **Spieler-Kommandos** und **Engine-Automatik**.
- Erste Umsetzung: [`internal/control`](../internal/control/control.go)
  (Weichen, Signale, Fahrstraßen mit Verschluss und Spieler-Übernahme) –
  Details in [steuerung.md](steuerung.md).

### 4. Store – Persistenz

- **SQLite** als Start-Datenbank, gekapselt über Interfaces (Repository-
  Pattern), damit später z. B. PostgreSQL möglich ist.
- Persistiert z. B. Konten, Topologie, Zug-/Fahrplandaten und periodische
  **Snapshots**; heiße Simulationsdaten liegen im Speicher.
- SQLite ist **Single-Writer** → Schreibzugriffe serialisieren.

### 5. Zwei getrennte Frontends

Es gibt bewusst **zwei unterschiedliche Frontends**:

**a) Portal / Internetseite** (`web/`)
- Umfang: Informationen zum Spiel, aktuell laufende Stellwerke, wo welche
  Spieler gerade aktiv sind, Konto/Login.
- Technologie: **Go-`html/template` + htmx** (entschieden). Server-gerendert,
  wenig clientseitige Logik.

**b) Game-Client / Gleisbild-Oberfläche** (eigener Ordner, z. B. `game-client/`)
- Umfang: die eigentliche Stellwerksbedienung (Signale, Weichen, Wege).
- Technologie: **noch offen und bewusst anders** als das Portal – **kein**
  Go-`html/template`/htmx. Siehe
  [Game-Client / Rendering](#game-client--rendering-offen).
- Kommuniziert mit dem Backend über eine API (REST + Echtzeit-Kanal).

Beide Frontends werden vom **selben Go-Backend** bedient (statische Assets +
API). Unterschiedliche Frontend-Technologie erfordert **keinen** zweiten
Serverprozess – siehe
[Serveraufteilung](#serveraufteilung-ein-server-oder-zwei).

### 6. Realtime – Live-Updates

Damit Signale/Züge im Browser live aktualisiert werden, kommt ein
Push-Kanal dazu: **SSE** (passt gut zu htmx, unidirektional) oder
**WebSocket** (bidirektional). Fallback: Polling.

## Serveraufteilung: ein Server oder zwei?

**Empfehlung: ein Prozess, ein HTTP-Server (modularer Monolith).**

Engine und Webserver laufen im **selben Go-Binary**. Die Web-Handler rufen
die Engine direkt über Go-Schnittstellen auf – nicht über HTTP/gRPC. Das
vermeidet IPC, Serialisierung und doppeltes Deployment.

Warum das hier sinnvoll ist:

- Die Simulation ist **zustandsbehaftet**; zwei Prozesse müssten den Zustand
  teilen oder synchronisieren → deutlich mehr Komplexität.
- Ein Binary ist **einfacher zu entwickeln, zu testen und zu deployen**.
- htmx sowie SSE/WebSocket funktionieren problemlos über denselben Server.

Ein getrennter Server lohnt sich erst, wenn konkrete Gründe vorliegen:

- Web-Schicht soll **unabhängig skalieren** oder neu startbar sein, ohne die
  Simulation zu unterbrechen.
- **Mehrere Frontends/Clients** (z. B. native App) sollen denselben Kern nutzen.
- Klare **Team-/Prozessgrenzen**.

Falls nötig, lässt sich das später trennen: mehrere `cmd/`-Binaries, die
gemeinsame `internal/`-Pakete nutzen; die Engine exponiert dann z. B. gRPC/
REST/WebSocket. Die Modularität im Code macht diese Trennung vorbereitbar,
ohne sie heute zu erzwingen.

> **Nicht verwechseln:** Zwei unterschiedliche **Frontend-Technologien**
> (Portal vs. Game-Client) bedeuten **nicht** zwei Serverprozesse. Beide
> werden von einem Go-Backend ausgeliefert/bedient; der Game-Client ist nur
> ein anderer Client derselben API.

## Nebenläufigkeit & Zeitmodell

- Die **Engine besitzt den Weltzustand** und ist die einzige Schreibinstanz.
- Kommunikation über **Kommandos (rein)** und **Events (raus)** an Abonnenten
  (Web-Kanal). Kein sharing von veränderlichem Zustand über Goroutinen.
- Ein zentraler Tick-Loop; zeitkritische Vorgänge über Simulationstakt statt
  `time.Sleep`-Ketten.

## Vorgeschlagene Projektstruktur (Go)

```
.
├── cmd/
│   └── stwsim/          # main: startet Engine + Webserver
├── internal/
│   ├── engine/          # Tick-Loop, Automatik, Übergabe
│   ├── world/           # Domänenmodell (Stellwerke, Gleise, Züge, ...)
│   ├── control/         # Kommandos & Validierung
│   ├── store/           # Persistenz (SQLite), Repository-Interfaces
│   ├── web/             # HTTP-Handler, Templates
│   └── realtime/        # SSE/WebSocket
├── web/
│   ├── templates/       # Go html/template
│   └── static/          # CSS/JS/Assets
├── docs/
└── go.mod
```

## Datenhaltung

> Woher die Rohdaten kommen (Topologie, Weichen, Signale, Fahrpläne), ist in
> [datenquellen.md](datenquellen.md) dokumentiert – zunächst für die Region
> **Deutschland**.

| Kategorie | Beispiel | Ablage |
| --- | --- | --- |
| Stammdaten (statisch) | Regionen, Stellwerke, Topologie, Fahrpläne | SQLite |
| Konten/Sessions | Spieler, Login | SQLite |
| Laufzeit-Zustand (heiß) | Zugpositionen, Signalstellungen | im Speicher (Engine) |
| Snapshots/Journal | Periodische Zustandssicherung, Ereignisse | SQLite |

Der Zugriff erfolgt ausschließlich über Interfaces im `store`-Paket, sodass
die konkrete Datenbank austauschbar bleibt. Umgesetzt ist das in
[`internal/store`](../internal/store/store.go) (SQLite via `modernc.org/sqlite`,
ohne cgo); Details unter [persistenz.md](persistenz.md).

## Game-Client / Rendering (offen)

Das **Portal** nutzt Go-Templates + htmx (entschieden). Für den **Game-Client**
(Gleisbild) ist die Technologie **noch offen** und unterscheidet sich bewusst
vom Portal. Optionen:

- **SVG**: deklarativ, gut wartbar, DOM-Interaktion – gut für moderate Größen.
- **Canvas**: hohe Performance bei vielen Objekten, mehr manueller Aufwand.
- **WebGL**: für sehr große/aufwändige Darstellungen.

Rahmenbedingungen:

- htmx ist für das Gleisbild **nicht** vorgesehen.
- Anbindung über eine API + Echtzeit-Kanal (SSE/WebSocket).
- Ggf. eigene Build-Pipeline (z. B. TypeScript-Bundler), getrennt vom Portal.

## Authentifizierung

Details siehe [authentifizierung.md](authentifizierung.md). Kurz:

- Login mit **Benutzername + Passwort** (Passwort sicher gehasht).
- Zusätzlich ein **dritter Faktor: TOTP** (Authenticator-App).
- **E-Mail-Verifizierung** des Accounts (Double-Opt-in).
- Session-/Token-Verwaltung für Portal und Game-Client.

## Offene Entscheidungen

- [ ] Rendering-Technologie des Gleisbilds (SVG vs. Canvas vs. WebGL).
- [ ] Echtzeit-Transport: SSE vs. WebSocket vs. Polling.
- [ ] Tick-Rate und Simulations-Zeitmodell (Echtzeit vs. beschleunigt).
- [ ] Format/Protokoll der Zugübergabe und Definition der Kontrollbereichs-
      Grenzen.
- [x] Konkreter **dritter Faktor** für den Login: **TOTP** (entschieden).
- [ ] Authentifizierung: eigene Konten vs. Anbindung an bestehende STS-Accounts.
- [ ] Umgang mit bestehenden STS-Datenformaten (Lizenz/Rechte prüfen!).
- [ ] Unterstützung mehrerer Spielinstanzen.
- [ ] Persistenzstrategie (Snapshots vs. reines Event-Journal).

## Quellen & Hinweise

- Fachlicher Hintergrund: siehe [stellwerksim.md](stellwerksim.md).
- Bei einer Nachbildung sollten **Lizenz- und Nutzungsrechte** der
  STS-Inhalte vorab geklärt werden.
