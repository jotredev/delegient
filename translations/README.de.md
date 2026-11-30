<div align="center">

<img src="../frontend/assets/icon.png" alt="Delegient logo" width="96" height="96" />

### Delegient

<h4>Schluss mit dem Babysitten von Agenten. Echte Arbeit mergen.</h4>

<p>
  Betreibe eine ganze Flotte von Coding-Agenten und behalte Branches, Reviews und CI-Fehler trotzdem im Griff.
</p>

[![GitHub stars](https://img.shields.io/github/stars/jotredev/delegient?style=flat&logo=github&color=1A9BF0)](https://github.com/jotredev/delegient/stargazers)
[![GitHub release](https://img.shields.io/github/v/release/jotredev/delegient?style=flat&logo=github&color=1A9BF0)](https://github.com/jotredev/delegient/releases/latest)
[![GitHub downloads](https://img.shields.io/github/downloads/jotredev/delegient/total?style=flat&logo=github&color=1A9BF0)](https://github.com/jotredev/delegient/releases)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-0B1A33?style=flat)](../LICENSE)

<br />

[Releases](https://github.com/jotredev/delegient/releases) &nbsp;&bull;&nbsp; [Mitwirken](../CONTRIBUTING.md)

[English](../README.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Español](README.es.md) · [Français](README.fr.md) · **Deutsch** · [Português (Brasil)](README.pt-BR.md)

<br />

<img src="../docs/assets/readme/hero.png" alt="Delegient-Kanban mit Worker-Sessions, gruppiert nach ihrem Live-Status" width="100%" />

</div>

<br />

## Warum Delegient

Ein Coding-Agent kann eine Aufgabe erledigen. Mehrere parallel zu betreiben heißt: die Arbeit aufteilen, Branch-Konflikte vermeiden und jede Änderung durch CI, Review und Merge begleiten. Delegient ist ein lokaler Desktop-Workspace genau dafür: Jede Aufgabe erhält einen eigenen Agenten, Branch und Worktree, und dein Code bleibt auf deinem Rechner.

## Funktionen

### Der Orchestrator steuert die Flotte

Sag dem Hauptagenten eines Projekts, was gebaut werden soll. Er plant die Arbeit, startet für jeden Teil einen Worker in einem eigenen Worktree und meldet sich nur, wenn er dich braucht.

<img src="../docs/assets/readme/site/orchestrator.jpg" alt="Der Orchestrator teilt ein Billing-Feature auf drei Worker auf, jeder in einem eigenen Worktree mit einem anderen Coding-Agenten" width="100%" />

### Ein Board für jede Session

Sessions ordnen sich anhand von Agent, PR, CI und Reviews selbst in Spalten ein, sodass alles, was dich braucht, oben steht.

<img src="../docs/assets/readme/site/board.jpg" alt="Das Kanban-Board mit den Spalten Working, Needs you, In review und Ready to merge" width="100%" />

### CI schlägt fehl, der richtige Agent behebt es

Fehlgeschlagene Checks, Review-Kommentare und Merge-Konflikte gehen an den Worker zurück, dem der Branch gehört, bis der PR genehmigt ist. Ein Reviewer-Agent kann jeden PR lesen, bevor ein Mensch es tut.

<img src="../docs/assets/readme/site/feedback.jpg" alt="Eine Pull-Request-Timeline, in der ein fehlgeschlagener Check und ein Review-Kommentar an Claude Code zurückgehen, das einen Fix pusht" width="100%" />

### Nutze den Agenten, dem du schon vertraust

Wähle Agent und Modell pro Aufgabe und arbeite dann im strukturierten Chat oder in der nativen Terminal-Oberfläche des Agenten. Jeder Worker erhält außerdem einen Browser, um seine App anzuzeigen und zu testen.

#### Unterstützte Agenten

Die Unterstützung für Worker, Chat und Reviewer unterscheidet sich je nach Agent; die aktuelle Übersicht steht in den Einrichtungsanleitungen für Agenten.

<table>
  <tr valign="middle">
    <td width="33%" valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/claude-code.svg" alt="Claude Code" width="24" height="24" align="middle" /> &nbsp; <b>Claude Code</b></td>
    <td width="33%" valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/codex.svg" alt="Codex" width="24" height="24" align="middle" /> &nbsp; <b>Codex</b></td>
    <td width="33%" valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/cursor-dark.svg" /><img src="../frontend/src/renderer/assets/agents/cursor-light.svg" alt="Cursor" width="24" height="24" align="middle" /></picture> &nbsp; <b>Cursor</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/opencode-dark.svg" /><img src="../frontend/src/renderer/assets/agents/opencode-light.svg" alt="opencode" width="24" height="24" align="middle" /></picture> &nbsp; <b>opencode</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/aider.svg" alt="Aider" width="24" height="24" align="middle" /> &nbsp; <b>Aider</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/copilot-dark.svg" /><img src="../frontend/src/renderer/assets/agents/copilot-light.svg" alt="GitHub Copilot" width="24" height="24" align="middle" /></picture> &nbsp; <b>GitHub Copilot</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/grok-dark.svg" /><img src="../frontend/src/renderer/assets/agents/grok-light.svg" alt="Grok Build" width="24" height="24" align="middle" /></picture> &nbsp; <b>Grok Build</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/kimi-dark.svg" /><img src="../frontend/src/renderer/assets/agents/kimi-light.svg" alt="Kimi" width="24" height="24" align="middle" /></picture> &nbsp; <b>Kimi</b></td>
    <td valign="middle" nowrap><img src="../docs/assets/readme/agents/pi-coding-agent.svg" alt="Pi" width="24" height="24" align="middle" /> &nbsp; <b>Pi</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/amp-dark.svg" /><img src="../frontend/src/renderer/assets/agents/amp-light.svg" alt="Amp" width="24" height="24" align="middle" /></picture> &nbsp; <b>Amp</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/auggie-dark.svg" /><img src="../frontend/src/renderer/assets/agents/auggie-light.svg" alt="Auggie" width="24" height="24" align="middle" /></picture> &nbsp; <b>Auggie</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/droid-dark.svg" /><img src="../frontend/src/renderer/assets/agents/droid-light.svg" alt="Droid" width="24" height="24" align="middle" /></picture> &nbsp; <b>Droid</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/crush.svg" alt="Crush" width="24" height="24" align="middle" /> &nbsp; <b>Crush</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/cline-dark.svg" /><img src="../frontend/src/renderer/assets/agents/cline-light.svg" alt="Cline" width="24" height="24" align="middle" /></picture> &nbsp; <b>Cline</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/goose-dark.svg" /><img src="../frontend/src/renderer/assets/agents/goose-light.svg" alt="Goose" width="24" height="24" align="middle" /></picture> &nbsp; <b>Goose</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/qwen-dark.svg" /><img src="../frontend/src/renderer/assets/agents/qwen-light.svg" alt="Qwen Code" width="24" height="24" align="middle" /></picture> &nbsp; <b>Qwen Code</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/continue-dark.svg" /><img src="../frontend/src/renderer/assets/agents/continue-light.svg" alt="Continue" width="24" height="24" align="middle" /></picture> &nbsp; <b>Continue</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/devin-dark.svg" /><img src="../frontend/src/renderer/assets/agents/devin-light.svg" alt="Devin" width="24" height="24" align="middle" /></picture> &nbsp; <b>Devin</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/kiro.svg" alt="Kiro" width="24" height="24" align="middle" /> &nbsp; <b>Kiro</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/kilocode-dark.svg" /><img src="../frontend/src/renderer/assets/agents/kilocode-light.svg" alt="Kilo Code" width="24" height="24" align="middle" /></picture> &nbsp; <b>Kilo Code</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/vibe.svg" alt="Mistral Vibe" width="24" height="24" align="middle" /> &nbsp; <b>Mistral Vibe</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/muse.svg" alt="Muse Code" width="24" height="24" align="middle" /> &nbsp; <b>Muse Code</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/agy.svg" alt="Agy" width="24" height="24" align="middle" /> &nbsp; <b>Agy</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../docs/assets/readme/agents/autohand-stacked-dark.png" /><img src="../docs/assets/readme/agents/autohand-stacked-light.png" alt="Autohand" width="24" height="24" align="middle" /></picture> <b>Autohand</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/kimchi.svg" alt="Kimchi" width="24" height="24" align="middle" /> &nbsp; <b>Kimchi</b></td>
    <td valign="middle" nowrap><img src="../docs/assets/readme/agents/prime-agent.svg" alt="Prime Agent" width="24" height="24" align="middle" /> &nbsp; <b>Prime Agent</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/omp.svg" alt="OMP" width="24" height="24" align="middle" /> &nbsp; <b>OMP</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/fx-dark.svg" /><img src="../frontend/src/renderer/assets/agents/fx-light.svg" alt="fx" width="24" height="24" align="middle" /></picture> &nbsp; <b>fx</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/unreal-agent-dark.png" /><img src="../frontend/src/renderer/assets/agents/unreal-agent-light.png" alt="Unreal Agent" width="24" height="24" align="middle" /></picture> &nbsp; <b>Unreal Agent</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/mimo-code.svg" alt="MiMo Code" width="24" height="24" align="middle" /> &nbsp; <b>MiMo Code</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/gemini.svg" alt="Gemini CLI" width="24" height="24" align="middle" /> &nbsp; <b>Gemini CLI</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/deepseek-harness-dark.svg" /><img src="../frontend/src/renderer/assets/agents/deepseek-harness-light.svg" alt="DeepSeek" width="24" height="24" align="middle" /></picture> &nbsp; <b>DeepSeek</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/opencode-dark.svg" /><img src="../frontend/src/renderer/assets/agents/opencode-light.svg" alt="OpenCode 2" width="24" height="24" align="middle" /></picture> &nbsp; <b>OpenCode 2</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/codewhale-dark.svg" /><img src="../frontend/src/renderer/assets/agents/codewhale-light.svg" alt="Codewhale" width="24" height="24" align="middle" /></picture> &nbsp; <b>Codewhale</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/command-code-dark.svg" /><img src="../frontend/src/renderer/assets/agents/command-code-light.svg" alt="Command Code" width="24" height="24" align="middle" /></picture> &nbsp; <b>Command Code</b></td>
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/openhands-dark.svg" /><img src="../frontend/src/renderer/assets/agents/openhands-light.svg" alt="OpenHands" width="24" height="24" align="middle" /></picture> &nbsp; <b>OpenHands</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/hermes.png" alt="Hermes Agent" width="24" height="24" align="middle" /> &nbsp; <b>Hermes Agent</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/tau.png" alt="Tau" width="24" height="24" align="middle" /> &nbsp; <b>Tau</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/mastra-code.svg" alt="Mastra Code" width="24" height="24" align="middle" /> &nbsp; <b>Mastra Code</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/open-interpreter-dark.svg" /><img src="../frontend/src/renderer/assets/agents/open-interpreter.svg" alt="Open Interpreter" width="24" height="24" align="middle" /></picture> &nbsp; <b>Open Interpreter</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/minimax-code.svg" alt="MiniMax Code" width="24" height="24" align="middle" /> &nbsp; <b>MiniMax Code</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/memcode.png" alt="memcode" width="24" height="24" align="middle" /> &nbsp; <b>memcode</b></td>
  </tr>
  <tr valign="middle">
    <td valign="middle" nowrap><picture><source media="(prefers-color-scheme: dark)" srcset="../frontend/src/renderer/assets/agents/docker-agent-dark.svg" /><img src="../frontend/src/renderer/assets/agents/docker-agent-light.svg" alt="Docker Agent" width="24" height="24" align="middle" /></picture> &nbsp; <b>Docker Agent</b></td>
    <td valign="middle" nowrap><img src="../frontend/src/renderer/assets/agents/stakpak.png" alt="Stakpak" width="24" height="24" align="middle" /> &nbsp; <b>Stakpak</b></td>
  </tr>
</table>

<br />

### Delegient for Mobile

Steuere die Agenten auf deinem Desktop vom Smartphone aus. Installiere die App für iPhone oder Android. Scanne den QR-Code unter **Settings → Mobile**, um sie mit deinem Desktop zu koppeln. Das funktioniert im heimischen WLAN und unterwegs.

- **Benachrichtigungen.** Eine Push-Nachricht meldet sich, wenn ein Agent eine Frage hat oder eine Freigabe braucht.
- **Antworten.** Antworte im Chat, gib die Anfrage frei oder öffne das Terminal des Agenten.
- **Arbeit starten.** Lege einen neuen Worker an und wähle Agent und Modell.
- **Prüfen.** Sieh dir Pull Requests und Reviewer-Ergebnisse an.

<img src="../docs/assets/readme/site/mobile.jpg" alt="Die mobile App zeigt einen Agenten, der fragt, welcher Mail-Anbieter verwendet werden soll, und die vom Smartphone gesendete Antwort" width="100%" />

### Cloud Agents

Lass Worker in gehosteten Workspaces statt auf deinem Rechner laufen. Wähle **Clone to the cloud** und ein GitHub-Repository, um loszulegen.

- **Läuft weiter.** Aufgaben laufen auch bei zugeklapptem Laptop weiter.
- **Mitverfolgen.** Öffne Chat, Dateien und Terminal in der Desktop-App.
- **Nichts auf deinem Rechner.** Code, Worktrees und Agenten liegen komplett in der Cloud.

Die Einrichtung beschreibt der Cloud-Leitfaden.

## Installation

Lade die App aus den [GitHub Releases](https://github.com/jotredev/delegient/releases/latest) herunter. Die App aktualisiert sich selbst.

| Plattform | Download |
| :-- | :-- |
| **macOS** (Apple silicon) | [`Delegient-darwin-arm64.dmg`](https://github.com/jotredev/delegient/releases/latest/download/Delegient-darwin-arm64.dmg) |
| **macOS** (Intel) | [`Delegient-darwin-x64.dmg`](https://github.com/jotredev/delegient/releases/latest/download/Delegient-darwin-x64.dmg) |
| **Windows** | [`delegient-win32-x64.exe`](https://github.com/jotredev/delegient/releases/latest/download/delegient-win32-x64.exe) |
| **Linux** (AppImage) | [`delegient-linux-x64.AppImage`](https://github.com/jotredev/delegient/releases/latest/download/delegient-linux-x64.AppImage) |
| **Linux** (Debian/Ubuntu) | [`delegient-linux-x64.deb`](https://github.com/jotredev/delegient/releases/latest/download/delegient-linux-x64.deb) |
| **Linux** (Fedora/RHEL) | [`delegient-linux-x64.rpm`](https://github.com/jotredev/delegient/releases/latest/download/delegient-linux-x64.rpm) |

Öffne Delegient und wähle das Repository aus, das es verwalten soll. Die Desktop-App führt den Daemon für dich aus, eine CLI ist daher nicht erforderlich. Im Installationsleitfaden findest du Hinweise zur Einrichtung der Agenten-CLI und zur Fehlerbehebung.

## Dokumentation

| Dokument | Hier beginnen, wenn du Folgendes brauchst |
| :-- | :-- |
| [docs/documentation-map.md](../docs/documentation-map.md) | Welche Dokumente sich an Menschen richten, welche maschinenlesbare Verträge sind und welche bei Abweichungen Vorrang haben. |
| [docs/architecture.md](../docs/architecture.md) | Backend-Mentalmodell, Lifecycle, Persistenz, CDC, Statusableitung und Daemon-Grenzen. |
| [docs/backend-code-structure.md](../docs/backend-code-structure.md) | Paketverantwortung und Zuordnung der einzelnen Backend-Bereiche. |
| [docs/cli/README.md](../docs/cli/README.md) | CLI-Verhalten und Zuordnung der Daemon-Routen. |
| [docs/development.md](../docs/development.md) | Voraussetzungen, Build-Schritte, Testausführung und Fehlerbehebung für lokale Entwicklung. |
| [docs/STATUS.md](../docs/STATUS.md) | Was aktuell auf `main` ausgeliefert wird und woran noch gearbeitet wird. |

## Mitwirken

Der [Entwicklungsleitfaden](../docs/development.md) erklärt Voraussetzungen, lokale Einrichtung und Testbefehle. Lies [CONTRIBUTING.md](../CONTRIBUTING.md), bevor du einen Pull Request öffnest, und nutze [GitHub Issues](https://github.com/jotredev/delegient/issues) für Bugs und Funktionswünsche.

### Einen Bug melden

[Melde einen Bug](https://github.com/jotredev/delegient/issues/new?template=bug_report.yml) über dein eigenes GitHub-Konto. Ein paar Sätze dazu, was du getan hast und was schiefgelaufen ist, reichen aus; Version, Betriebssystem und Schritte zur Reproduktion helfen, falls du sie hast.

Ein lokaler Coding-Agent kann mit dem [Bug-Triage-Skill](../.agents/skills/bug-triage/SKILL.md) beim Sammeln von Belegen helfen; lege seine Logs und Notizen in Anhängen ab und prüfe den Entwurf, bevor du ihn selbst einreichst. Bitte lass keinen Bot Issues für dich einreichen.

## Sternverlauf

<a href="https://www.star-history.com/#jotredev/delegient&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=jotredev/delegient&type=Date&theme=dark" />
    <img src="https://api.star-history.com/svg?repos=jotredev/delegient&type=Date" alt="Diagramm des Sternverlaufs für jotredev/delegient" width="100%" />
  </picture>
</a>

## Produkttelemetrie

Delegient erfasst begrenzte Nutzungs- und Zuverlässigkeitstelemetrie, niemals deinen Code, deine Prompts, Agenten-Konversationen oder Zugangsdaten. Sie umfasst eine Installations-ID und deinen GitHub-Benutzernamen; wenn du dich bei AO Cloud anmeldest, zusätzlich deine AO-Cloud-Benutzer-ID und die E-Mail-Adresse dieses Kontos, einmalig als PostHog-Personeneigenschaft gesetzt (niemals aus der Git-Konfiguration gelesen). Unter Settings > General > Privacy > Share usage analytics schaltest du alles ab, für Desktop, Daemon und ein gekoppeltes Smartphone. [Genau nachlesen, was wir erfassen und wie du widersprichst](../docs/telemetry.md).

## Lizenz

Delegient steht unter der [Apache License 2.0](../LICENSE) zur Verfügung.

Fork von [Agent Orchestrator](https://github.com/OrchestratorInc/agent-orchestrator) (OrchestratorInc), lizenziert unter Apache-2.0.
