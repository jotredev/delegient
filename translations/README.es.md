<div align="center">

<img src="../frontend/assets/icon.png" alt="Delegient logo" width="96" height="96" />

### Delegient

<h4>Deja de hacer de niñera de tus agentes. Empieza a integrar trabajo real.</h4>

<p>
  Ejecuta una flota de agentes de programación sin perder el control de las ramas, las revisiones ni los fallos de CI.
</p>

[![GitHub stars](https://img.shields.io/github/stars/jotredev/delegient?style=flat&logo=github&color=1A9BF0)](https://github.com/jotredev/delegient/stargazers)
[![GitHub release](https://img.shields.io/github/v/release/jotredev/delegient?style=flat&logo=github&color=1A9BF0)](https://github.com/jotredev/delegient/releases/latest)
[![GitHub downloads](https://img.shields.io/github/downloads/jotredev/delegient/total?style=flat&logo=github&color=1A9BF0)](https://github.com/jotredev/delegient/releases)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-0B1A33?style=flat)](../LICENSE)

<br />

[Versiones](https://github.com/jotredev/delegient/releases) &nbsp;&bull;&nbsp; [Contribuir](../CONTRIBUTING.md)

[English](../README.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · **Español** · [Français](README.fr.md) · [Deutsch](README.de.md) · [Português (Brasil)](README.pt-BR.md)

<br />

<img src="../docs/assets/readme/hero.png" alt="Kanban de Delegient con sesiones de workers agrupadas por estado en vivo" width="100%" />

</div>

<br />

## Por qué Delegient

Un agente de programación puede encargarse de una tarea. Ejecutar varios implica dividir el trabajo, evitar que las ramas choquen y seguir cada cambio a través de la CI, la revisión y la integración. Delegient es un espacio de trabajo local de escritorio pensado para eso: cada tarea tiene su propio agente, rama y worktree, y tu código se queda en tu máquina.

## Funciones

### El orquestador dirige la flota

Dile al agente principal del proyecto qué quieres construir. Planifica el trabajo, inicia un worker para cada parte en su propio worktree y solo vuelve a ti cuando algo requiere tu atención.

<img src="../docs/assets/readme/site/orchestrator.jpg" alt="El orquestador divide una función de facturación en tres workers, cada uno en su propio worktree con un agente de programación distinto" width="100%" />

### Un solo tablero para todas las sesiones

Las sesiones se ordenan solas en columnas según el agente, su PR, la CI y las revisiones, así que lo que te necesita queda arriba.

<img src="../docs/assets/readme/site/board.jpg" alt="El tablero Kanban con las columnas Working, Needs you, In review y Ready to merge" width="100%" />

### Si la CI falla, la corrige el agente adecuado

Las comprobaciones fallidas, los comentarios de revisión y los conflictos de integración vuelven al worker responsable de la rama hasta que se aprueba el PR. Un agente revisor puede leer cada PR antes que una persona.

<img src="../docs/assets/readme/site/feedback.jpg" alt="Cronología de un pull request en la que una comprobación fallida y un comentario de revisión se devuelven a Claude Code, que sube una corrección" width="100%" />

### Usa el agente en el que ya confías

Elige el agente y el modelo para cada tarea y trabaja desde el Chat estructurado o desde la interfaz de terminal propia del agente. Cada worker tiene además un navegador para previsualizar y probar su aplicación.

#### Agentes compatibles

La compatibilidad como worker, en Chat y como revisor varía según el agente; las guías de configuración de agentes recogen la matriz actualizada.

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

Controla desde el teléfono los agentes que se ejecutan en tu escritorio. Instala la aplicación para iPhone o Android. Escanea el código QR en **Settings → Mobile** para vincularla con tu escritorio. Funciona en el Wi-Fi de casa y fuera de ella.

- **Recibe avisos.** Una notificación push te avisa cuando un agente tiene una pregunta o necesita aprobación.
- **Responde.** Contesta en el chat, aprueba la solicitud o abre la terminal del agente.
- **Inicia trabajo.** Crea un nuevo worker y elige su agente y modelo.
- **Revisa.** Consulta los pull requests y los resultados del revisor.

<img src="../docs/assets/readme/site/mobile.jpg" alt="La aplicación móvil muestra a un agente que pregunta qué proveedor de correo usar y la respuesta enviada desde el teléfono" width="100%" />

### Cloud Agents

Ejecuta workers en espacios de trabajo alojados en lugar de en tu máquina. Elige **Clone to the cloud** y un repositorio de GitHub para empezar.

- **Sigue funcionando.** Las tareas continúan con el portátil cerrado.
- **Síguelo de cerca.** Abre el chat, los archivos y la terminal desde la aplicación de escritorio.
- **Nada en tu máquina.** El código, los worktrees y los agentes viven en la nube.

Consulta la guía de Cloud para configurarlo.

## Instalación

Descarga desde [GitHub Releases](https://github.com/jotredev/delegient/releases/latest). La aplicación se actualiza sola.

| Plataforma | Descarga |
| :-- | :-- |
| **macOS** (Apple silicon) | [`Delegient-darwin-arm64.dmg`](https://github.com/jotredev/delegient/releases/latest/download/Delegient-darwin-arm64.dmg) |
| **macOS** (Intel) | [`Delegient-darwin-x64.dmg`](https://github.com/jotredev/delegient/releases/latest/download/Delegient-darwin-x64.dmg) |
| **Windows** | [`delegient-win32-x64.exe`](https://github.com/jotredev/delegient/releases/latest/download/delegient-win32-x64.exe) |
| **Linux** (AppImage) | [`delegient-linux-x64.AppImage`](https://github.com/jotredev/delegient/releases/latest/download/delegient-linux-x64.AppImage) |
| **Linux** (Debian/Ubuntu) | [`delegient-linux-x64.deb`](https://github.com/jotredev/delegient/releases/latest/download/delegient-linux-x64.deb) |
| **Linux** (Fedora/RHEL) | [`delegient-linux-x64.rpm`](https://github.com/jotredev/delegient/releases/latest/download/delegient-linux-x64.rpm) |

Abre Delegient y selecciona el repositorio que quieres que gestione. La aplicación de escritorio ejecuta el daemon por ti, así que no necesitas ninguna CLI. Consulta la guía de instalación para configurar las CLI de los agentes y resolver problemas.

## Documentación

| Documento | Empieza aquí si necesitas |
| :-- | :-- |
| [docs/documentation-map.md](../docs/documentation-map.md) | Qué documentos están pensados para personas, cuáles son contratos legibles por máquina y cuál prevalece si divergen. |
| [docs/architecture.md](../docs/architecture.md) | Modelo mental del backend, ciclo de vida, persistencia, CDC, derivación del estado y límites del daemon. |
| [docs/backend-code-structure.md](../docs/backend-code-structure.md) | Responsabilidad de los paquetes y ubicación de cada aspecto del backend. |
| [docs/cli/README.md](../docs/cli/README.md) | Comportamiento de la CLI y correspondencia con las rutas del daemon. |
| [docs/development.md](../docs/development.md) | Requisitos previos, compilación, pruebas y solución de problemas para el desarrollo local. |
| [docs/STATUS.md](../docs/STATUS.md) | Qué se distribuye actualmente en `main` y qué sigue en desarrollo. |

## Contribuir

Empieza por la [guía de desarrollo](../docs/development.md), donde encontrarás los requisitos previos, la configuración local y los comandos de prueba. Lee [CONTRIBUTING.md](../CONTRIBUTING.md) antes de abrir un pull request y utiliza [GitHub Issues](https://github.com/jotredev/delegient/issues) para informar de bugs o proponer funciones.

### Informar de un bug

[Abre un informe de bug](https://github.com/jotredev/delegient/issues/new?template=bug_report.yml) desde tu propia cuenta de GitHub. Bastan unas frases sobre lo que hiciste y lo que salió mal; la versión, el sistema operativo y los pasos para reproducirlo ayudan si los tienes.

Un agente de programación local puede ayudarte a recopilar pruebas con la [skill de triaje de bugs](../.agents/skills/bug-triage/SKILL.md); deja sus registros y notas en archivos adjuntos y revisa el borrador antes de enviarlo tú mismo. No pidas a un bot que presente issues por ti.

## Historial de estrellas

<a href="https://www.star-history.com/#jotredev/delegient&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=jotredev/delegient&type=Date&theme=dark" />
    <img src="https://api.star-history.com/svg?repos=jotredev/delegient&type=Date" alt="Gráfico del historial de estrellas de jotredev/delegient" width="100%" />
  </picture>
</a>

## Telemetría del producto

Delegient recopila telemetría limitada de uso y fiabilidad, nunca tu código, prompts, conversaciones con agentes ni credenciales. Incluye un ID de instalación y tu nombre de usuario de GitHub; si inicias sesión en AO Cloud, también incluye tu ID de usuario de AO Cloud y la dirección de correo de esa cuenta, que se registra una sola vez como propiedad de persona en PostHog (nunca se lee de la configuración de git). Desactívala por completo en Settings > General > Privacy > Share usage analytics; esto abarca el escritorio, el daemon y un teléfono vinculado. [Consulta exactamente qué recopilamos y cómo desactivarlo](../docs/telemetry.md).

## Licencia

Delegient está disponible bajo la [licencia Apache 2.0](../LICENSE).

Fork de [Agent Orchestrator](https://github.com/OrchestratorInc/agent-orchestrator) (OrchestratorInc), licencia Apache-2.0.
