# Verbesserungsvorschläge für adr-instructions

Sortiert nach Nutzen. Die Vorschläge stammen aus den bekannten Grenzen der
ersten Umsetzung. Punkte mit **[erledigt]** sind umgesetzt; die Notiz
darunter beschreibt, wie.

## Korrektheit und Robustheit

1. **`check` exakt machen.** Im Moment ignoriert `check` Unterschiede bei
   Zeilenenden und Leerraum. Eine Datei kann also als aktuell gelten, obwohl
   `generate` sie neu schreiben würde. Besser wäre ein Vergleich mit genau den
   Bytes, die `generate` erzeugen würde, notfalls hinter einer Option.
   **[erledigt]** `check` vergleicht die Bytes, die `generate` mit denselben
   Einstellungen schreiben würde (inklusive `initializeManagedSection`,
   `overwriteExistingFile` und `--compat`). Der Diff zeigt nur die verwalteten
   Abschnitte.
2. **Relative Links.** Ein Link wie `../diagrams/x.png` aus einer ADR
   funktioniert in `AGENTS.md` nicht mehr. Machbar wäre eine Warnung
   `relative-link`. Ein optionales Umschreiben auf den Pfad der Zieldatei wäre
   ebenfalls möglich, ändert aber den Inhalt und sollte daher nur auf
   ausdrücklichen Wunsch passieren.
   **[erledigt]** Warnung `relative-link` mit Zeilennummer; kein Umschreiben.
3. **Überschriftenebenen.** Ein `####` innerhalb einer Entscheidung steht auf
   derselben Ebene wie das erzeugte `#### Decision`. Eine Warnung wäre der
   sichere Weg. Die Ebenen zu verschieben würde den Quelltext verändern.
   **[erledigt]** Warnung `heading-level-conflict`; keine Verschiebung.
4. **Leere Zieldatei.** Eine vorhandene, leere Datei könnte man wie eine neue
   behandeln, statt sie abzulehnen. Verloren gehen könnte dabei nichts.
   **[erledigt]** In beiden Schreibmodi.

## Kompatibilität mit dem Maven-Plugin

5. **Option für die Plugin-Markierung.** Mit einer Option wie
   `--compat maven` (Vorschlag) würde das Tool die Generated-Zeile und den
   Kopftext des Plugins schreiben. Beide Tools könnten dann dieselben Dateien
   pflegen, ohne dass `check` Drift meldet.
   **[erledigt]** `--compat maven` / `compatibility: maven`. Der verwaltete
   Abschnitt ist für die Reference-Fixtures byte-identisch mit dem Plugin.
6. **Weitere Reference-Fixtures übernehmen,** zum Beispiel `custom-pattern`,
   `multiple-targets`, `reproducible`, `protect-existing-file` und
   `overwrite-existing-file`.
   **[erledigt]** Elf weitere Fixtures, darunter `check-stale`, `check-current`,
   `all-targets` und `no-adrs`.

## Bedienung

7. **`check --format json`.** Ein maschinenlesbarer Bericht pro Target
   (current, stale, missing, malformed) wäre in CI leichter auszuwerten.
   **[erledigt]** Bericht auf stdout mit den Zuständen `up-to-date`, `missing`,
   `stale`, `malformed`, `uninitialized` und `error`.
8. **Maschinenlesbare Diagnosen.** Mit `--diagnostics-format json` oder als
   GitHub-Actions-Annotationen (`::warning file=…,line=…::`) würden Fehler
   direkt im Pull Request erscheinen.
   **[erledigt]** Globales Flag `--diagnostics-format text|json|github`.
9. **Weitere Targets.** Cursor (`.cursor/rules`), Gemini (`GEMINI.md`) oder
   frei konfigurierbare Ziele mit Pfad und Zeilenlimit in der
   Konfigurationsdatei. Das braucht keine neue Architektur, weil sich Targets
   nur in Pfad und Limit unterscheiden.
   **[erledigt]** `gemini-cli`, `cursor` (mit Rule-Frontmatter für neue Dateien)
   und `customTargets` in der Konfiguration.
10. **Status im Kopf der Ausgabe.** Datum und Entscheider aus der Frontmatter,
    als optionales Feld im JSON.
    **[erledigt]** `date` und `decisionMakers` immer im JSON, in Markdown mit
    `--show-metadata`.
11. **Weitere MADR-Varianten.** Abschnittsnamen auf Deutsch oder frei
    konfigurierbar, zum Beispiel `decisionHeading: "Entscheidung"`.
    **[erledigt]** Konfigurationsschlüssel `sections` mit Namenslisten pro
    Abschnitt.

## Release und Distribution

12. **`goreleaser check` in CI**, damit die Release-Konfiguration nicht erst
    beim ersten Tag scheitert.
13. **Supply-Chain-Absicherung.** GitHub Actions auf Commit-SHAs pinnen,
    Dependabot für `go.mod` und die Actions, SBOM und Signaturen mit cosign im
    Release.
14. **`golangci-lint` und `govulncheck`** als zusätzliche Jobs in CI.
15. **Paketmanager** wie Homebrew oder Scoop. Die ursprüngliche Spezifikation
    hatte das ausgeschlossen, es wäre aber ein naheliegender nächster Schritt.

## Tests

16. **Fuzzing regelmäßig laufen lassen**, etwa als nächtlicher CI-Job, und
    gefundene Fälle als Korpus einchecken.
17. **Symlink-Tests sichtbar machen**, zum Beispiel mit `go test -v` auf Linux
    in CI, damit Übersprünge auffallen.
18. **Benchmark für große ADR-Sammlungen**, zum Beispiel 1000 Dateien, damit
    spätere Änderungen die Laufzeit nicht unbemerkt verschlechtern.

## Validierung

19. **Abgleich mit madrlint.** Nur die Regeln übernehmen, die die Projektion
    betreffen. Template- und Stilregeln bleiben bei madrlint.
    **[erledigt]** `misplaced-subsection` (Warnung, nach MADR07) und
    `missing-chosen-option` (Info, nach MADR03, Präfixe über
    `sections.chosenOption` konfigurierbar). Die Zuordnungstabelle
    steht in `docs/reference/diagnostics.md`, der madrlint-Schritt im
    CI-Beispiel in `docs/guides/ci-cd.md`.

## Bewusst nicht vorgeschlagen

KI-Zusammenfassungen, ein MCP-Server und pfadbezogene Anweisungen. Die
Spezifikation schließt sie aus, und sie würden den deterministischen
Charakter des Tools aufweichen.
