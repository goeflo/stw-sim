# Authentifizierung & Konten

Diese Seite beschreibt den geplanten Login- und Kontomechanismus: Benutzername
und Passwort, ein **dritter Faktor** sowie die **E-Mail-Verifizierung** des
Accounts. Gilt für **Portal und Game-Client**.

> Status: Entwurf (Stand 2026-12-02). Der konkrete dritte Faktor ist noch
> offen – siehe [Offene Entscheidungen](#offene-entscheidungen).

## Anforderungen

1. **Registrierung** mit Benutzername, E-Mail-Adresse und Passwort.
2. **E-Mail-Verifizierung** (Double-Opt-in) vor (vollständiger) Nutzung.
3. **Login** mit Benutzername/Passwort.
4. **Dritter Faktor** zusätzlich zum Passwort.
5. **Sichere Session-/Token-Verwaltung** für Portal und Game-Client.
6. Schutz gegen gängige Angriffe (Brute-Force, Credential Stuffing, CSRF).

## Faktoren – Begriffe

Üblicherweise unterscheidet man Authentifizierungsfaktoren:

| Kategorie | Bedeutung | Beispiel |
| --- | --- | --- |
| Wissen | etwas, das man **weiß** | Passwort, PIN |
| Besitz | etwas, das man **hat** | TOTP-App, Hardware-Token, Smartphone |
| Biometrie | etwas, das man **ist** | Fingerabdruck, Gesicht |

Der gewünschte **„dritte Faktor“** ist noch zu präzisieren: Je nach Zählung
(Benutzername/Passwort als zwei Dinge vs. Passwort als ein Faktor) kann damit
ein zweiter „echter“ Faktor (Besitz) oder ein zusätzlicher dritter Faktor
gemeint sein. Siehe [Offene Entscheidungen](#offene-entscheidungen).

## Passwörter

- **Niemals im Klartext** speichern. Hashing mit **Argon2id** (bevorzugt) oder
  **bcrypt**.
- **Salt** wird vom Algorithmus automatisch verwaltet; pro Passwort eindeutig.
- **Richtlinie**: Länge vor Komplexität (z. B. Mindestlänge 12 Zeichen),
  Prüfung gegen bekannte Leak-Listen (optional).
- **Brute-Force-Schutz**: Rate-Limiting und temporäre Sperre nach
  Fehlversuchen (pro Konto und pro IP).
- Benutzer-Enumeration vermeiden (gleiche Antwort für „unbekannt“ und
  „falsches Passwort“).

## E-Mail-Verifizierung

- Bei der Registrierung wird ein **Verifizierungstoken** per E-Mail versendet.
- Der Nutzer bestätigt über einen **Link** (Double-Opt-in).
- Token: **einmalig**, **zeitlich begrenzt** und **kryptographisch zufällig**.
- Der Account ist erst nach Bestätigung nutzbar (oder nur eingeschränkt).
- **Erneut senden** möglich, mit Rate-Limit.

## Dritter Faktor (offen)

Mögliche Umsetzungen:

| Verfahren | Kategorie | Bewertung |
| --- | --- | --- |
| **TOTP** (Authenticator-App) | Besitz | Standard, einfach, offline, gut geeignet |
| **WebAuthn / FIDO2** (Passkey/Hardware) | Besitz | Sehr sicher, phishing-resistent, etwas mehr Aufwand |
| **E-Mail-OTP** | Besitz | Einfach, aber schwach (E-Mail-Konto = Angriffsziel) |
| **SMS-OTP** | Besitz | Bekannt, teuer, unsicherer (SIM-Swap) |

Empfehlung: **WebAuthn/FIDO2** (wenn Aufwand vertretbar) oder **TOTP**.
**Recovery-/Backup-Codes** sollten vorgesehen werden, damit Nutzer bei Verlust
des Faktors nicht ausgesperrt sind.

## Sessions & Token

- **Portal**: server-seitige Sessions über Cookie mit `HttpOnly`, `Secure`
  und `SameSite` (Lax/Strict).
- **Game-Client** (API/Echtzeit): kurzlebige Tokens + Refresh, Übertragung
  bevorzugt über sicheren Kanal (z. B. WebSocket-Handshake).
- **CSRF-Schutz** für zustandsändernde Portal-Aufrufe (htmx).
- **Logout** invalidiert die Session serverseitig.

## Datenmodell (Skizze)

| Tabelle | Zweck |
| --- | --- |
| `users` | Benutzername, E-Mail, Status, Zeitstempel |
| `credentials` | Passwort-Hash, Algorithmus/Parameter |
| `email_verifications` | Token, Ablauf, Bestätigt-Status |
| `mfa_factors` | Registrierte Faktoren (z. B. TOTP-Secret, WebAuthn-Keys) |
| `sessions` | Aktive Sessions/Tokens, Ablauf |

## Offene Entscheidungen

- [ ] **Konkreter dritter Faktor**: TOTP, WebAuthn oder andere?
- [ ] Ist der dritte Faktor **verpflichtend** oder optional?
- [ ] **Recovery-/Backup-Codes** vorsehen?
- [ ] Umgang mit vergessenem Passwort (Reset-Flow per E-Mail).
- [ ] Eigene Konten vs. Anbindung an bestehende STS-Accounts.

## Quellen

- OWASP Authentication Cheat Sheet:
  https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html
- OWASP Password Storage Cheat Sheet:
  https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html
- (Abrufhinweis: Die Quellen sind als Referenz genannt; fachliche Details
  wurden hier aus dem allgemeinen Stand der Technik zusammengefasst.)
