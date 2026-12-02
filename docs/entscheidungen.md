# Entscheidungen (Decision Log)

Diese Seite sammelt **getroffene Grundsatzentscheidungen** des Projekts –
kurz, nachvollziehbar und mit Konsequenzen. Offene Punkte stehen in den
jeweiligen Fachseiten.

> Format je Eintrag: Kontext → Entscheidung → Konsequenzen. Stand jeweils
> vermerkt.

## Übersicht

| Nr. | Entscheidung | Status | Datum |
| --- | --- | --- | --- |
| [D1](#d1-zwei-getrennte-frontends) | Zwei getrennte Frontends (Portal vs. Game-Client) | entschieden | 2026-12-02 |
| [D2](#d2-ein-serverprozess-modularer-monolith) | Ein Serverprozess (modularer Monolith) | entschieden | 2026-12-02 |
| [D3](#d3-backend-go-sqlite) | Backend Go, SQLite (austauschbar gekapselt) | entschieden | 2026-12-02 |
| [D4](#d4-dritter-faktor-totp) | Dritter Faktor: TOTP | entschieden | 2026-12-02 |
| [D5](#d5-e-mail-verifizierung) | E-Mail-Verifizierung des Accounts | entschieden | 2026-12-02 |
| [D6](#d6-region-deutschland) | Zunächst nur Region Deutschland | entschieden | 2026-12-02 |
| [D7](#d7-genauigkeitsziel-realitätsnah-wo-daten-gut-sind) | Genauigkeitsziel: realitätsnah, wo Daten gut sind | entschieden | 2026-12-02 |

## D1: Zwei getrennte Frontends

- **Kontext:** Die Oberfläche zur Stellwerksbedienung ist stark interaktiv und
  unterscheidet sich deutlich von einer Informations-Website.
- **Entscheidung:** Es gibt **zwei** Frontends: (a) **Portal/Internetseite**
  mit Go-Templates + htmx; (b) **Game-Client/Gleisbild** als eigene
  Browser-App mit **noch offener** Technologie (nicht htmx).
- **Konsequenzen:** Klare API-Grenze zwischen beiden; der Game-Client braucht
  einen Echtzeit-Kanal. Details: [architektur.md](architektur.md).

## D2: Ein Serverprozess (modularer Monolith)

- **Kontext:** Überlegung, ob Simulation und Web getrennte Server sein sollen.
- **Entscheidung:** **Ein** Go-Binary mit Engine + HTTP-Server; Web ruft Engine
  **in-process** auf.
- **Konsequenzen:** Kein IPC/Netzwerk-Overhead, einfacheres Deployment.
  Aufteilung bleibt über `internal/`-Pakete vorbereitbar. Details:
  [architektur.md](architektur.md).

## D3: Backend Go, SQLite

- **Kontext:** Technologiewahl Backend/Datenbank.
- **Entscheidung:** **Go** als Backend; **SQLite** als Start-Datenbank,
  **austauschbar** über Repository-Interfaces.
- **Konsequenzen:** SQLite Single-Writer; Persistenz nur über `store`-Paket.

## D4: Dritter Faktor TOTP

- **Kontext:** Anforderung eines dritten Faktors neben Benutzername/Passwort.
- **Entscheidung:** **TOTP** (RFC 6238, Authenticator-App).
- **Konsequenzen:** QR-Enrollment, verschlüsselte Secret-Ablage,
  Toleranzfenster/Replay-Schutz, Recovery-Codes. Details:
  [authentifizierung.md](authentifizierung.md).

## D5: E-Mail-Verifizierung

- **Kontext:** Schutz vor Fake-/Spam-Accounts.
- **Entscheidung:** **E-Mail-Verifizierung** (Double-Opt-in) vor (voller)
  Nutzung des Accounts.
- **Konsequenzen:** Versand von Verifizierungstokens; Reset-/Resend-Flow nötig.
  Details: [authentifizierung.md](authentifizierung.md).

## D6: Region Deutschland

- **Kontext:** Umfang der ersten Ausbaustufe.
- **Entscheidung:** Zunächst **nur Deutschland** als Region.
- **Konsequenzen:** Datenquellen zunächst auf Deutschland beschränkt; das
  Datenmodell bleibt regionen-agnostisch. Details:
  [datenquellen.md](datenquellen.md).

## D7: Genauigkeitsziel realitätsnah, wo Daten gut sind

- **Kontext:** Kernfrage der Datenvalidität – real vs. vereinfacht.
- **Entscheidung:** **Realitätsnah, wo die Daten gut sind.** Infrastruktur aus
  OSM/GTFS, aber nur in Regionen mit ausreichender Datenqualität
  (**automatisches Scope-Gate**). Fehlendes wird **regelbasiert** ergänzt,
  **nicht** manuell gepflegt.
- **Konsequenzen:**
  - Deterministische, selbstprüfende Import-Pipeline mit **Qualitäts-Gate**,
    Versionierung und **automatischem Rollback**.
  - Gebiete unterhalb der Qualitätsschwelle fallen **automatisch** aus dem
    Angebot.
  - Keine manuelle Datenmanipulation. Details:
    [datenquellen.md](datenquellen.md).
