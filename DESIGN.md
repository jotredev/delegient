---
name: agent-orchestrator-design-system
description: "Referencia para cambios de interfaz, componentes, layout, tema, movimiento e interacción en Delegient."
---

# Sistema de diseño de Delegient

Delegient es una app de escritorio para supervisar agentes de programación en paralelo. La interfaz permite ver qué está trabajando, qué requiere una decisión y qué está listo para entregar.

La jerarquía visual favorece el uso prolongado, la lectura rápida de los estados y el espacio de trabajo del chat y la terminal.

## Referencias y alcance

El sistema de escritorio toma de RapidAuth la separación por tonos, los radios concéntricos y los controles planos en claro y oscuro. Usa los componentes compartidos y los tokens como referencia al extender una pantalla. Conserva la jerarquía y las acciones del flujo al adaptar una superficie heredada.

### Reference implementation map

Use these files to inspect the approved references. They show current behavior and component boundaries; this guide decides which details are intentional future-state rules.

| Surface | Primary reference files |
| --- | --- |
| App shell, page layout, topbar | [center-panel shell](frontend/src/renderer/components/CenterPanelShell.tsx), [page topbar](frontend/src/renderer/components/PageTopbar.tsx), [shell styles](frontend/src/renderer/styles.css) |
| Home landing | [HomePage](frontend/src/renderer/components/HomePage.tsx), [NavRowHighlight](frontend/src/renderer/components/NavRowHighlight.tsx) |
| Tarjetas ilustradas | [Tarjeta de Inicio y tablero](frontend/src/renderer/components/ProjectSourceCard.tsx), [carpeta](frontend/src/renderer/components/FolderIllustration.tsx), [estilos compartidos](frontend/src/renderer/components/illustrated-card.css), [Automatizaciones](frontend/src/renderer/components/AutomationsView.tsx), [Artefactos](frontend/src/renderer/components/ArtifactGalleryCard.tsx) |
| Sidebar, sidebar buttons, project rows | [Sidebar](frontend/src/renderer/components/Sidebar.tsx), [sidebar primitive](frontend/src/renderer/components/ui/sidebar.tsx), [Button](frontend/src/renderer/components/ui/button.tsx), [NavRowHighlight](frontend/src/renderer/components/NavRowHighlight.tsx) |
| Shell resize grips | [ResizeHandle](frontend/src/renderer/components/ResizeHandle.tsx), [useResizable](frontend/src/renderer/hooks/useResizable.ts) |
| Tokens, themes, typography | [tokens](frontend/src/styles/tokens.css), [renderer semantic styles](frontend/src/renderer/styles.css), [docs tokens](frontend/src/docs/src/styles/tokens.css) |
| Tooltips, icons, buttons | [Tooltip](frontend/src/renderer/components/ui/tooltip.tsx), [Button](frontend/src/renderer/components/ui/button.tsx), [icon usage](frontend/src/renderer/components/icons.tsx) |
| Shared dialog and field primitives | [Dialog](frontend/src/renderer/components/ui/dialog.tsx), [Input](frontend/src/renderer/components/ui/input.tsx), [Label](frontend/src/renderer/components/ui/label.tsx) |
| New Task and its selectors | [New chat page](frontend/src/renderer/components/NewChatPage.tsx), [New Task dialog, cloud projects only for now](frontend/src/renderer/components/NewTaskDialog.tsx), [turn settings bar](frontend/src/renderer/components/chat/TurnSettingsBar.tsx), [task launch hook](frontend/src/renderer/components/TaskComposer.tsx), [settings option menu](frontend/src/renderer/components/settings/SettingsOptionMenu.tsx) |
| Clone Repository and Add Project | [Clone Repository](frontend/src/renderer/components/CloneRepositoryDialog.tsx), [Add Project flow](frontend/src/renderer/components/CreateProjectFlow.tsx), [agent sheet](frontend/src/renderer/components/CreateProjectAgentSheet.tsx) |
| Settings and settings selectors | [Settings dialog](frontend/src/renderer/components/SettingsDialog.tsx), [global settings](frontend/src/renderer/components/GlobalSettingsForm.tsx), [project settings](frontend/src/renderer/components/ProjectSettingsForm.tsx), [Select](frontend/src/renderer/components/ui/select.tsx), [Dropdown menu](frontend/src/renderer/components/ui/dropdown-menu.tsx) |
| Kanban board and cards | [Board route](frontend/src/renderer/components/SessionsBoard.tsx), [renderer adapter](frontend/src/renderer/components/SessionsBoardAdapters.tsx), [shared board/card view](packages/product-ui/src/SessionsBoardView.tsx), [board state presentation](frontend/src/renderer/lib/session-presentation.ts) |
| Bandeja de notificaciones | [NotificationCenter](frontend/src/renderer/components/NotificationCenter.tsx), [consulta de historial](frontend/src/renderer/hooks/useNotificationsQuery.ts) |
| Mapa de flujo de trabajo | [pestaña](frontend/src/renderer/components/workflow/WorkflowTab.tsx), [mapa](frontend/src/renderer/components/workflow/WorkflowMap.tsx), [tarjeta base](frontend/src/renderer/components/workflow/WorkflowNodeShell.tsx), [conexiones](frontend/src/renderer/components/workflow/WorkflowEdge.tsx), [estilos](frontend/src/renderer/components/workflow/workflow-map.css), [`components/workflow/*`](frontend/src/renderer/components/workflow), [paneles](frontend/src/renderer/components/workflow/panel) |
| Menú `/` del chat | [ComposerSuggestMenu](frontend/src/renderer/components/chat/ComposerSuggestMenu.tsx), [búsqueda y tipos de sugerencias](frontend/src/renderer/components/chat/composerSuggest.ts) |
| Planeación | [marco](frontend/src/renderer/components/planning/PlanningLayout.tsx), [barra de chats](frontend/src/renderer/components/planning/PlanningChatList.tsx), [planes de un chat](frontend/src/renderer/components/planning/PlanningChatPlans.tsx), [escalones de estado](frontend/src/renderer/components/planning/PlanSteps.tsx), [muro](frontend/src/renderer/components/planning/IdeasWall.tsx), [tarjeta de idea](frontend/src/renderer/components/planning/IdeaCard.tsx), [chat nuevo](frontend/src/renderer/components/planning/PlanningNewChat.tsx), [diseño y capturas](docs/superpowers/specs/2026-12-29-project-planning-design.md) |

When a referenced file and this guide disagree, follow this guide for new work and log a targeted migration rather than spreading the discrepancy.

## 1. Product and reader

- **Reader:** an engineer coordinating several coding-agent sessions, often while switching among repositories, terminals, pull requests, and reviews.
- **Reader's job:** understand the current state in seconds; open the right session; make a precise intervention; return to the board without losing context.
- **Core object:** a session. Each session carries a task, agent, worktree, conversation or terminal, files, PR, checks, review facts, and derived status.
- **Memorable promise:** “I can run several agents without losing the thread.”
- **Product posture:** operational, technically literate, compact, direct. AO does not pretend that software delivery is effortless; it makes the work visible and tractable.

### Working preferences for design changes

- Prefer direct implementation over a long planning conversation when the intended change is clear. Inspect the existing component and nearby primitives first, then make the smallest coherent change.
- Keep updates and handoffs concise. Explain the user-visible result, meaningful tradeoffs, files or surfaces affected, and verification status; do not narrate routine tool use.
- Preserve unrelated work in a dirty worktree. Do not reset, overwrite, or broaden a change without explicit scope.
- Reuse existing primitives, tokens, and interaction patterns before proposing a new abstraction. If a visual mismatch is local, fix it locally.
- Verify visual changes with the narrowest relevant tests and, when possible, the real renderer surface. Report pre-existing verification blockers separately from regressions introduced by the change.
- Treat repeated feedback as a design rule. When a preference recurs—compact copy, sentence case, alignment, no redundant subtext—encode it here instead of solving it as a one-off.

### Non-negotiable hierarchy

When design requirements compete, preserve them in this order:

1. Truthful operational state and safe actions.
2. The user's active task and their next useful action.
3. Terminal, conversation, file, PR, and review context for the active session.
4. Fast scanning across projects and sessions.
5. A coherent visual system and refined motion.

Never use visual polish to obscure a state transition, destructive action, connection failure, or uncertainty.

## 2. Jerarquía visual

- **Claro y oscuro:** ambos temas mantienen las mismas capas y jerarquía. El tema Sistema sigue la preferencia del escritorio.
- **Superficie:** el marco, los paneles y sus piezas se diferencian por tono. La tipografía, la alineación y el espacio separan los grupos.
- **Color:** los acentos señalan estado, foco, selección o progreso. Acompaña el color de estado con una forma, un texto o ambos.
- **Forma y densidad:** usa los radios y la escala compartidos. Reserva las pastillas para estados, contadores y controles donde aporten significado.
- **Ilustraciones:** las tarjetas de acción pueden mostrar una escena compacta. En pantallas de trabajo, la tarea, el chat, la terminal y los datos tienen prioridad.

## 3. App architecture expressed visually

AO has one persistent shell; routes replace the center surface rather than replacing the app's orientation.

### Shell

- **Sidebar:** persistent project navigation and global utility. It answers “where am I?” and “what can I switch to?”
- **Center:** the primary task surface: home, board, session, terminals, settings, or setup.
- **Inspector:** contextual detail and secondary actions. It is collapsible, resizable, and must never make the center task unreadable.
- **Topbar/titlebar:** orientation and high-value actions only. It must not duplicate the entire page's controls.
- **Frame rules:** the 50px top bar holds one 35px control height (`--size-topbar-control`) for tabs, buttons and search fields alike. A page header carries no divider under its title. The inspector parts from the session by tone (its rail on `--group`, a step off the panel), never by a line, and the bar's divider before its tabs keeps its room but draws nothing.

The layout is desktop-first. On constrained widths, preserve task content first, compact or hide sidebar chrome second, and collapse secondary inspector content before reducing control targets below usable size.

### Route rules

- **Home:** intentionally minimal. It introduces the next meaningful action, not a fake dashboard.
  - One centered column (`max-w-[640px]`); no decorative upward translate.
  - "Star us" is a quiet text link with dashed underline on hover — never a filled button, accent pill, or bordered card.
  - Primary actions are a 2×2 grid; standalone agent is a grid cell (Clone to the cloud takes that cell when Developer Mode and Cloud are on), never a full-width extra row. Card labels follow verb + source: Clone a repo, Open a local folder, Open a workspace, Clone to the cloud, Start a standalone agent. Connect Mobile stays in settings — not on home.
  - Los proyectos recientes usan `NavRowHighlight`, compartido con la barra lateral. Las acciones usan `ProjectSourceCard` con su escena, texto y flecha. El color de reposo y el de hover salen de `illustrated-card.css`.
- **Board:** the operational overview. Each lane has a semantic reason to exist and derived status determines placement.
- **Session:** the working room. The conversation or terminal is primary; tabs, files, PRs, and inspector are supporting context.
- **Terminals:** a dedicated surface for standalone shells; do not accidentally route users here from unrelated project-board shortcuts.
- **Settings:** a deliberate configuration surface with grouped sections, explicit save feedback, and no dashboard chrome masquerading as preferences.

### Varios orquestadores

- El diálogo «Nuevo orquestador» pide solo el nombre (100 caracteres como máximo): Enter crea, Escape cancela y «Crear» se activa en cuanto hay texto. Al crearlo se abre su chat vacío.
- La pestaña del orquestador abierto dice «Orquestador · <nombre>», o solo «Orquestador» si no tiene nombre.
- Con varios orquestadores vivos, el botón «Orquestador» del Tablero abre un menú con sus nombres (y el «#N» de su issue, tenue) y, tras un separador, «Nuevo orquestador». Con uno o ninguno actúa directamente.

### Planeación

- Se entra desde el menú ⋮ del proyecto, bajo «Abrir el Tablero», y desde la paleta de comandos; solo en proyectos locales. Si un chat espera respuesta, la entrada lleva a su derecha el «?» ámbar. Los chats de planeación nunca son filas de la barra lateral.
- Una barra fija (`--group`) de 272 px, 216 px en angosto (`@4xl`): «Nuevo chat» a todo el ancho, «Todos los planes» con el total y una sola lista «Conversaciones» por uso reciente. Cada fila lleva el logotipo del agente, el nombre corto del chat, el indicador de actividad y, si tiene planes, icono, cantidad y flecha; plegada, un «?» ámbar sustituye al icono cuando algún plan espera a la persona. El nombre abre el chat y lo despliega; la flecha solo muestra u oculta; solo uno desplegado.
- Bajo el chat, sus planes en orden de creación, unidos por una línea. El estado de cada plan son tres escalones: la altura cuenta el avance, no solo el color (Por definir 1 gris; Listo 2 verde; En cola 2 verde y el tercero en contorno azul, esperando turno; En marcha 2 azul y el tercero llenándose sin llegar nunca a lleno; En pausa 2 huecos, solo contorno gris; Implementado 3 morado tenue; Te necesita «?» ámbar), y el lector de pantalla lo dice. Con «reducir movimiento» no hay entrada animada ni llenado.
- Un plan se lanza de uno en uno, con un orquestador o con un solo worker, y «Lanzar» pregunta cada vez. Los tres puntos de cada plan ofrecen, tras «Ver documento» y «Descargar .md»: «Crear issue» si no tiene (Por definir y Listo), lanzar (solo Listo), «Ver orquestador» o «Ver worker» (En marcha) y el aviso «En cola»; en pausa o implementado, nada de eso. El menú se cierra al elegir: sus confirmaciones son diálogos y sus errores, avisos. Sin dónde crear issues, la opción del worker sale desactivada con su motivo. El chat no tiene panel de planes a su derecha.
- Lo implementado queda cerrado: un plan implementado solo se renombra o se borra, y un chat con todos sus planes implementados se lee sin cuadro de texto y su nombre y logotipo se atenúan. Borrar pide confirmación; borrar un chat avisa que los planes se conservan.
- El muro reparte tarjetas por turno entre columnas de al menos 15 rem (la 1.ª a la primera columna, la 2.ª a la segunda…), así que se lee por filas y el sitio de cada una depende solo de su orden, nunca de los altos; DOM, teclado y anuncios siguen ese orden. Cada tarjeta lleva: estado con icono y texto, hora, título, resumen, chat de origen, documento y menú. Filtros en un `Segmented`; las hechas quedan tras un botón discreto al final. Una pregunta pendiente se responde en la propia tarjeta.
- El orden de las tarjetas es la prioridad: la primera es la más importante (arriba a la izquierda), sin números, etiquetas ni asas. Una tarjeta se agarra de cualquier parte (salvo un campo de texto o su menú) o con Espacio; se levanta con `--shadow-flyout` y escala 1.02 (las flechas laterales mueven un lugar; arriba y abajo, una fila), las demás se deslizan a su sitio en 220 ms y al soltar o cancelar ella se desliza al suyo. Un viaje más largo que la ventana entra y sale por su borde. Con «reducir movimiento» todo cambia de sitio sin animar. Con un filtro se ordena lo visible; las hechas no se ordenan.
- El chat nuevo se guarda con su primer mensaje, del que toma el nombre. Ofrece solo Claude Code y Codex, y donde iría el permiso del agente dice «Solo lectura».

### Shell resize grips

Sidebar and inspector share `ResizeHandle`. Do not regress:

- On hover only, a 2px line is drawn over the **center-pane border** (sidebar: `.center-panel-surface` left; inspector: panel `border-l`), fading out at the top and bottom, with a short opacity fade in/out. No pill, nothing painted on click/drag, not always-visible.
- The line is pure CSS inside the hit strip (no JS positioning); `useResizable` stays the only width integrator.
- While dragging, width **must stop at the same min/max as the panel**. Never follow raw `clientX` past limits. Inspector also clamps against computed CSS `max-width` (`--session-inspector-max-width`); prop/`rangeRef` max alone is insufficient.
- Call sites must pass the same `minWidth`/`maxWidth` as `useResizable`.

### Brand → home

The sidebar brand mark/name is the home control. Click navigates home. Do **not** add hover or focus fill behind the brand (`[data-sidebar-brand]` opts out of `.sidebar-focusless` wash in `styles.css`).

## 4. Navigation and project rows

The sidebar is a compact directory, not a second dashboard.

- Use a quiet sentence-case section label only when a section needs disambiguation. Prefer no label to ornamental chrome. Never use ALL CAPS labels.
- Projects form one shared list container: no card gap and no individual row border. Use a subtle divider only between sibling rows.
- Project rows are compact: 28–32px visual height in expanded rail, 12–13px label text, and a folder/provider icon that follows the label (see Tooltips and iconography). Keep the hit target at least 32px high.
- Project icon/avatar and label are the primary scan anchors. Do not place status pills, branches, diffs, or PR counts in the row by default.
- Expanded sessions are visibly children through indentation and reduced contrast, never through heavy nesting or permanent decorative rails.
- A local project's row is a chevron, its avatar and its name, and clicking it only opens or closes the project. Hover or focus shows ＋ (New orchestrator, New task, New terminal) and ⋮, whose first group is Open the Board, New orchestrator, New task, New terminal.
- Under a local project sit only its orchestrators: a bold name (the given one, else "Orchestrator"), the planned issue's `#N` faint beside it, the same status glyph as any session and no icon of its own. Every orchestrator has a chevron at the right from the moment it exists, visible without hover and with no count beside it; it opens its workers, indented below with the usual session rules. Open with no worker running, a faint line that cannot be pressed takes their place: “No workers yet” when it has created none, else “No worker is working”. Its ⋮ leads with Rename (double-click renames too) and, like its right-click menu, ends with Delete orchestrator in red, after one confirmation that names it, says what is kept and, when it applies, that it will be stopped and how many active workers and queued tasks it has. Archived orchestrators are listed in Archived sessions, where they are restored or deleted. Collapsed, the row also shows a hidden worker's question or red alert, as a collapsed project does. Tasks opened by hand are on the Board, not in the sidebar. Cloud, shared and remote-host projects still list their sessions directly, with the orchestrator button on the project row.
- The active project/session uses restrained surface contrast plus a clear selection cue; blue is acceptable for focus/active edge, not as a broad row fill.
- Row actions appear on hover or focus without moving the label. Actions must not change the row's measured width or trigger navigation.
- The Projects header's filter button (between the indicator guide and ＋, with a tooltip) chooses which projects show and in what order: visible projects with search, “Only this” and “Show all”, grouped by computer; the quick filters “Only what awaits my reply” and “Hide projects with no active sessions”; and the order (manual, recent activity, name). With a filter on, the button stays filled and shows how many. Hidden is never silent: a last row “N hidden projects” carries the question or red alert of any of them and, pressed, names them. A new project is never born hidden, the open one always shows, pinned ones stay on top, dragging works only in manual order, and a computer's status row is never hidden. One function (`arrangeSidebarProjects`) feeds both lists and the session shortcuts.
- The collapsed rail is icon-first and keeps tooltips, keyboard focus, and fixed titlebar controls usable.
- Interactive nav rows share `NavRowHighlight`: host backgrounds stay transparent on hover/active/focus; the full-size pill owns the fill and fades in and out over 150ms on the standard ease, as in RapidAuth's sidebar (`transition-colors`), with the row's text color on the same curve and both instant under reduced motion. Keyboard focus uses `:focus-visible` (not `:focus-within`) so mouse click focus does not stick the pill on.
- Sidebar chrome uses `top`/`bottom` (not `inset-y` + `h-svh`) so `top-(--sidebar-chrome-offset)` can clear the titlebar without fighting a second height constraint.
- A project terminal is a plain shell in the project's own folder, opened as a tab beside Board in the board's top bar (the shared `TerminalTabFrame` chrome, with ＋ after the last tab), never a sidebar row. With no terminal open the bar keeps its plain Board title. Tabs read Terminal, Terminal 2 and so on, rename on double-click and close with ×, which ends the shell. A thin header over the terminal gives the folder and the checked-out branch as a chip. The board's search hides while a terminal is shown.

## 5. Operational state and color

Status is derived from durable runtime, PR, CI, and review facts. The renderer communicates it; it does not invent or store a separate display truth.

### Semantic mapping

| Meaning | Token / visual treatment | Use |
| --- | --- | --- |
| Working | `--color-status-working` / #60a5fa | active spinner, live activity, progress that is currently observed |
| Needs human input | `--color-status-needs-you` / #f06445 | blocked, question, actionable interruption |
| Validating | `--color-status-validating` / #e58bb5 | AO is turning the PR: checks, review pass, or fixing feedback |
| Review / caution | `--color-status-in-review` / #f59e0b | review pending, changes requested |
| Ready / success | `--color-status-ready` / #4ade80 | mergeable, approved, completed actionable success |
| Merged | `--color-status-merged` / #c084fc | historical terminal completion state |
| Failure | `--color-status-exited` / `--destructive` | failed CI, destructive or failed operation |
| Idle / unknown | muted or passive tokens | neutral, not a hidden failure |

### Status glyph rules

Use one fixed status slot where status belongs. Prefer an icon/glyph over a prose badge.

1. If the session is actively working, show the working spinner in `--color-status-working`.
2. Otherwise, if a PR is relevant, show the PR glyph tinted by its actionable state.
3. Otherwise, show a dot: amber/red for attention, muted for idle/complete.

Sidebar session rows apply these rules with distinct shapes, so colour is never the only signal:

- Working: blue spinner (`--color-status-working`). The title sweep is tinted toward the same blue at low strength (40% mixed into the foreground). The open row keeps the spinner without the sweep, and reduced motion stops both.
- Waiting on the user (a question, a decision or a permission prompt): amber question mark with no circle (`--color-status-in-review`). A question is not an error, so it never takes the red.
- CI failing, merge conflicts, changes requested: red alert icon. A person's review next: amber alert icon. The question mark and the review alert share the amber and differ only by shape: `?` is the agent asking you, `!` is a review that is yours.
- Ready to merge: green pull-request icon. Merged: dimmed purple merge icon.
- A session that changed since the user last opened it: filled muted dot. Once opened: hollow muted ring. The dots stay grey so the sidebar's colour goes to working and to what needs the user.
- A collapsed project shows its strongest state, in this order: an amber question mark in place of its icon when any session waits on the user (an amber corner dot in the icon rail); otherwise its icon keeps a corner dot, breathing muted while any agent works and solid accent for an unopened finished turn. It reads every live session of the project, tasks and orchestrators included.

Do not show multiple competing status chips on a session card or sidebar row. Text labels are allowed when needed for accessibility, an empty state, an inspector summary, or a decision the user must make.

## 6. Tokens: source of truth

Do not introduce one-off hex values, arbitrary radius, or unreviewed spacing. Use `frontend/src/styles/tokens.css` and the semantic aliases in `frontend/src/renderer/styles.css`.

### Capas de superficie

| Uso | Token |
| --- | --- |
| Marco de la ventana | `--frame` |
| Panel de trabajo | `--card` |
| Grupo dentro de un panel | `--group` |
| Pieza o control en un grupo | `--piece` |
| Menú o panel flotante | `--flyout` |
| Hover y selección de filas | `--list-row-hover` y `--list-row-active` |
| Terminal con fondo opaco | `--color-bg-terminal-opaque` |

Usa `--shadow-flyout` para elevar superficies flotantes cuando lo necesiten. Conserva la paleta de texto de la terminal y usa `--color-border` para divisiones estructurales.

### Text stack

- Primary content: `--color-text-primary`
- Secondary explanation: `--color-text-muted`
- Passive metadata / de-emphasized chrome: `--color-text-passive`
- Code and links: `--color-text-markdown-code` and `--color-text-markdown-link`
- Never reduce essential task information to passive contrast.

### Accent rules

- `--color-accent` is for the live edge: primary action, focus ring, meaningful selected state, or progress.
- Success, warning, and destructive colors never decorate neutral UI.
- Do not use color as the only state signal. Pair it with a distinct icon, label, position, or action affordance.

## 7. Typography

Use the font tokens. On macOS they resolve to the system faces (SF Pro / SF Mono); elsewhere to the bundled Geist families. Do not add a new web font or substitute a generic font for visual novelty.

- **UI and body:** `--font-family-base` (`-apple-system` on macOS, `Geist Variable` elsewhere).
- **Code, terminal, compact labels:** `--font-family-mono` (`SF Mono` on macOS, `Geist Mono Variable` elsewhere).
- **Pesos:** la escala de interfaz usa 400 para lectura y 500 para controles, títulos y énfasis. Los alias heredados de semibold y bold resuelven a 500.
- **Numbers:** use tabular figures for metrics, timestamps, diffs, and columns where alignment matters.

### Escala tipográfica

| Uso | Token | Tamaño |
| --- | --- | --- |
| Metadatos compactos | `--font-size-caption` | 12 px |
| Texto secundario | `--font-size-sm` | 13 px |
| Controles y texto de interfaz | `--font-size-base`, `--font-size-md` | 15 px |
| Prosa y mensajes | `--font-size-body` | 16 px |
| Título de diálogo | `--font-size-subtitle` | 18 px |
| Título de estado vacío | `--font-size-heading-sm` | 20 px |
| Encabezado de página | `--font-size-heading` | 24 px |

Use sentence case everywhere a user reads or acts: page titles, buttons, menu items, field labels, section labels, statuses, and compact metadata. Mono is for code-like values (branches, paths, repository URLs, commands, aligned numbers), not for making ordinary UI feel technical. Never use ALL CAPS labels.

## 8. Spacing, dimensions, and shape

### Spacing

The base unit is 4px. Use the token scale, with 4/6/8/10/12/14/16/18px as the normal dense rhythm. Use 24/32/40px for meaningful section separation, not for routine card padding.

- In a component, keep label → value → helper text close.
- Between peer controls, use 4–8px.
- Between related groups, use 12–16px.
- Between distinct regions, use 20–32px.
- Avoid gaps that only exist to make cards feel separate; let containment and dividers do the work.

### Fixed dimensions

- Icon button: 28 / 32 / 36px (`icon-xs` / `icon-sm` / `icon`).
- Button and input: 28 / 32 / 36px, plus a 40px `lg` button; search field 40px (`search-field`); list row and sidebar link 44px (`list-row`, RapidAuth).
- Board action: 30–36px.
- Minimum pointer target for an ordinary row: 32px; use 36px when the interaction is high-frequency or imprecise.
- Default sidebar: 240px; icon rail: 48px; mobile overlay: 288px.
- Page and session topbar row: 36px on every platform. Windows adds its own 36px window titlebar above the panel.

### Radius and borders

- Borders are exceptional structure, never default decoration. Start with spacing, alignment, type, and a restrained surface shift.
- A hairline is 1px and may separate durable regions: shell panes, a modal from its backdrop, a shared list's adjacent rows, a board lane boundary, or an input's hit area when contrast needs it.
- Do not give every card, row, input group, and nested region its own outline. Never add a border simply because a component is rectangular.
- One symmetric radius scale: controls (buttons, inputs, select triggers) `--radius-control` 10px; rows, list items, search fields `--radius-row` 12px; containers and floating surfaces `--radius-group` 18px, which is the row radius plus their 6px inset (`--list-inset`), so corners nest concentrically.
- `--radius-panel` (18px) is for route-level panels, dialogs and sheets.
- `--radius-full` is only for avatars, dots, and intentional pills.
- No shadows, with one exception taken from RapidAuth: floating surfaces (menus, selects, popovers) lift with `--shadow-flyout`, because tone alone cannot separate a menu from the group under it. Buttons, dialogs, sheets and tooltips stay flat.
- Focus is not decoration: keyboard focus draws one inset 2px `--ring` outline (one rule in `styles.css`); mouse focus draws nothing. Text fields keep their caret, menu options their highlight, and the sidebar its fill. Never remove it.
- Avoid cards inside cards. If hierarchy is weak, fix spacing, typography, or surface contrast before adding another border.

## 9. Components and interaction contracts

### Buttons

- One clear primary action per focused region. It uses accent fill or strong foreground contrast.
- Primary and accent labels use medium (500). Filled buttons choose black or white text with the selected 22% lighter bias against their resting fill and keep that text color on hover and press; primary/accent theme tokens provide the same selection for older browsers. This is a visual preference, not a guarantee of minimum WCAG contrast.
- Secondary actions use a quiet surface; tertiary actions are text/icon controls. `secondary` and `outline` both fill with `--piece` and never draw a border.
- Icon-only buttons require an accessible label and tooltip when their meaning is not universally obvious.
- Destructive actions require destructive color and confirmation when the operation is difficult to reverse.
- Destructive color is shared across palettes: Gruvbox red, `#fb4934` in dark mode and `#9d0006` in light mode.
- Disabled states explain why when the missing prerequisite is not obvious.
- Every action is a `Button` (`components/ui/button.tsx`); never a raw `<button>` outside `components/ui/`. Rows, cards, tabs and disclosure toggles use `Pressable` (`components/ui/pressable.tsx`); a dialog ✕ uses `CloseButton`.
- Pick the variant for what the action means, not for a look: `primary` (the one main action), `accent` (brand-blue decision the turn waits on: approve, open link), `secondary` (quiet surface), `ghost`, `quiet` (muted toolbar/row actions), `destructive` (danger fill), `destructive-ghost` (remove/delete/kill), `link` (inline text), `outline` (contrast fallback only). Sizes: `xs` 28, `sm` 32, `default` 36, `lg` 40, plus `icon-xs`/`icon-sm`/`icon`; `shape="pill"` only for chips. A `className` adjusts layout, never the variant's color, height or hover.
- Ghost-family buttons (`ghost`, `quiet`, `destructive-ghost`) hover with a `--list-row-hover` pill and stay on with `--list-row-active`. On-states come from `aria-pressed`, `data-state="open"` or `data-active="true"`, not from swapping variants. Tabs keep `role="tab"` + `aria-selected` and add `data-active` for the look.
- Topbars, settings, and modal footers use the same `Button` variants as the rest of the app. Topbar icons use `quiet` with `size="icon-sm"`; there is no separate topbar button family.
- Every button is flat and borderless: no bevel, edge, gradient or shadow. Pressing scales it to 98% (none under reduced motion); toggle/open states keep the active fill.

### Segmented control and tabs

- A choice between two to five options uses `Segmented` (`components/ui/segmented/`), a port of RapidAuth's: `display="reveal"` names only the chosen option (icons with tooltips), `display="full"` names all. Track `--segmented` (14px radius, 4px inset), 40px options with an 11px radius and 13px labels, the chosen one on `--segmented-active`. Animations are RapidAuth's on Motion (`animate`): 0.45s `power3.out` indicator slide, label reveal, `back.out` icon pop; instant under reduced motion. By default it fills its row; beside a search field give it `w-auto` and its items `flex-none px-3`. `Tabs` share the look. No underline tabs. The session tab strip on the top bar (orchestrator, worker, reviewer, terminals; `TerminalTabFrame`) follows the sidebar: 35px tabs with 12px inside room, muted labels that turn foreground on hover, the hover fill `--sidebar-row-hover` fading over 150ms, and the selected tab on `--sidebar-row-active` with no edge, inset shadow or separators; within a strip that names a pill group (`TabPillGroupContext`, set by `SessionTabsTopbar`) the selected pill slides between tabs on the Segmented indicator's 0.45s power3.out, instant under reduced motion.
- **Excepción aprobada (2026-12-09): ocho pestañas en el panel de un worker.** El panel lateral de un worker del mapa de flujo de trabajo mantiene 8 pestañas (Resumen, Cambios, Instrucciones, Actividad, Historial, Git, Tiempo, Consumo) en modo `reveal`: iconos con tooltip y el nombre de la elegida; si el nombre no cabe, solo el icono. Es la única excepción al límite de 2 a 5 opciones; el panel del issue (4 pestañas) y los subselectores (2) lo cumplen.

### Scrollbars

- No container ever shows a scrollbar, vertical or horizontal. One last rule in `styles.css` hides them everywhere (`scrollbar-width: none`); areas still scroll with wheel, trackpad and keyboard. Do not add scrollbar styling (`scrollbar-thin`, `::-webkit-scrollbar`) to a component.

### Tooltips and iconography

- Tooltips are inverted, as in RapidAuth: `bg-foreground` with `text-background`, no shadow.

- Use Lucide icons through the existing shared icon/button primitives. Icons are functional marks, never decoration or a substitute for a missing information hierarchy.
- Inline icons follow the text they sit with: `--icon-size` is 3px over the font size (15px controls → 18px, 13px secondary → 16px, 12px meta → 15px). One rule in `styles.css` applies it to every app icon (`svg.icon`), so do not set `size-*` on an inline icon to pick its size; change the text size instead. Only deliberately large marks (empty states, high-level source choices, avatars: `size-5` and up, `size-full`, `size-icon-xl`) and forced exceptions such as `size-3.5!` disclosure chevrons keep a fixed size. Do not enlarge an icon merely to fill empty space.
- Keep stroke weight, optical size, and alignment consistent with nearby controls. Do not mix filled, multicolor, emoji, or custom illustration styles into the working UI.
- A tooltip names an icon-only action, disambiguates a truncated value, or reveals a compact metric. It must be a short phrase, not a paragraph, help article, or duplicate of visible text.
- Tooltips appear after the existing deliberate hover delay, never block pointer interaction, and remain available to keyboard focus. They should use elevated surface contrast and at most a subtle transient elevation—no dramatic shadow, animation, or callout treatment.

### Inputs, dropdowns, menus, and dialogs

- Labels precede inputs. Placeholder text is an example, never the sole label.
- Validation appears close to the field and uses both wording and semantic color.
- Select/dropdown triggers use the secondary button inset surface; chat composer selectors use the ghost hover pill. Switches use inset track/thumb shading, background-only press feedback, and a sliding thumb with reduced-motion support.
- A project's New task page (`NewChatPage`) reads as creating a worker, not as a chat under way: the top bar keeps a provisional tab ("New task", with the chosen agent's icon) that becomes the worker's tab once sent; the heading is "New task in <project>" with one muted line saying a worker is created with its own branch and worktree; the composer asks to describe the task; the send button stays the plain arrow. The Scratchpad and a report page keep the chat's welcome.
- Clicking a workspace file in chat opens its tab by default. General settings can enable `FileOpenMenu` for clicks on file chips and links. It offers Open in new tab, Open beside chat (a split to the right, also available with the split panes preview off), and the path's actions. Right-click opens the path menu in either mode.
- The chat composer's context ring (`ContextMeter`) sits right after the model control, before dictation and send, as in Orca: a 16px ring muted at rest, caution amber from 70% of the window and the alarm red from 90%; its card (a floating surface: `--flyout`, the flyout shadow, no edge) reads "Context" with "used / total · %" beside it, a bar in the ring's colour, when the agent compacts on its own, a warning from 70%, and then its actions as full-width rows on the menu-row tone: Compact now, and Switch to 1M context when the model has a larger-window twin (`lib/long-context.ts`; picked the way its own model menu picks it). Shown once the agent has reported usage.
- A select/dropdown trigger is one compact control: selected value first, chevron second; it should not add a second visible label when the surrounding field label already establishes meaning.
- Dropdown content is a single elevated surface with a quiet edge, consistent item height, clear selected/focus state, and dividers only between meaningful groups. Never make each option a separately bordered mini-card.
- Settings and New Task selectors use the same shared menu/select primitive and option rhythm. Model, agent, mode, and settings choices must not invent bespoke pills or popovers.
- Menus group related actions, separate destructive actions once, preserve focus order, and close after a completed single-choice action. Do not use a tooltip to explain a menu item that can be named clearly.
- A menu, popover or hover card opens on its final contents. Read whatever it shows (open targets, counts, lists, previews) before it opens: when the pointer rests on its trigger or row, or at once on a press or focus. Never open on a placeholder row that later swaps, grows or reorders; a layout shift inside an open overlay is a bug.
- Dialogs interrupt for a real decision; do not use them for ordinary navigation or success confirmation.
- Dialogs retain the route context beneath them and restore focus to the trigger on close.

### Modal composition

Every modal is one composed, elevated surface: a restrained overlay, one clear title, a close control, the decision/form body, and a concise action area when needed. Modal content has no ornamental header band, no nested card stack, no gradient, and no explanatory prose unless it changes the user's decision.

Cmd+K, the board's archive, and the cloud New task dialog may use the shared `overlay-glass` surface to keep the underlying task visible. This exception is limited to those transient surfaces: use the shared background and blur tokens, preserve text contrast, and fall back to a solid surface in translucent windows or when reduced transparency is requested.

- **Clone Repository:** compact back, title, and close controls establish its place in the Add Project sequence. Repository URL is code-like and uses mono; owner/provider identity may be an unobtrusive visual cue. Destination is one full-width chooser row with its action embedded at the trailing edge. Validate after intent to continue and place field errors directly below the field; do not turn errors into a large alarm card.
- **Add Project:** present one decision at a time. With Cloud on, the first step is two tiles, On this computer and Cloud, with one line each saying where agents run; the local sources come only after On this computer. The sources (Clone a repo, Open a local folder, Open a workspace, Start a standalone agent) are a 2×2 grid of the same tiles, matching the Home grid. A tile is borderless: a faint `interactive-hover` fill at rest, `interactive-active` on hover with no transition, a bare muted icon aligned with the title, and one short line saying why you would pick it, not restating the label. Steps cross-fade in place while the panel springs to the new height; nothing slides sideways. Cloud sign-in and project creation remain part of this same flow rather than a competing dashboard.
- **Settings:** use one modal split into a quiet navigation rail and a content pane. The rail is a list of compact icon-and-text rows with a restrained selected surface; it is not a collection of pills. The content pane gives the active section one sentence-case title, fields in logical groups, and no redundant introduction. Each group is one card with no outline: a filled background groups it and hairline dividers separate its items (rows fit their content with 10px vertical padding); the page title and section headings share the rows' 16px text inset. For project settings, keep the persistent save action anchored in the rail/footer position so it is predictable and does not float beside every field.
- **Errors and status:** show error text close to the failed action or field. Reserve a full-width alert region for a blocking, form-level failure; it is a state treatment, not a permanently outlined component.

#### Settings language and agent-management rules

- Settings names describe the user's job, not internal vocabulary. Use **Agents** for installing and configuring agent tools, and **Accounts** for signing in and managing Codex accounts. Do not use “Harness” or “Subscriptions” as navigation labels for these surfaces.
- Remove introductory copy when the title, control, or nearby status already explains the task. Keep only text that changes a decision, explains a failure, or provides a required next step.
- Use concise, sentence-case labels and ordinary search placeholders such as “Search agents”. Avoid trailing ellipses in simple search fields and avoid repeating the same context in a label, placeholder, and subtext.
- Agent installation rows use one shared install control: a ghost **Install · <method>** button with a borderless chevron menu for other methods. The installed state is terminal: show muted **Installed** text (not a button), hide installation details, and do not show a separate check icon or retry/details affordance.
- When a completed install method is trustworthy, the secondary line may say “Installed via Homebrew”, “Installed via npm”, or “Installed via Official”. Never display internal cache fingerprints, hashes, or other implementation identifiers as user-facing versions.
- Installation details are an expandable disclosure below the row's primary controls. Animate the details region between collapsed and expanded states, keep the disclosure control below the details, and align the content with the agent icon/list edge.
- Icon-only actions must have an accessible name and a tooltip when their meaning is not obvious. If a text action already fits naturally, prefer the text action over an icon-only control.

### Kanban board and cards

- El tablero resume el trabajo del proyecto en cuatro columnas: **En desarrollo**, **Validando**, **Tu turno** y **Listo**. El estado derivado decide la columna. El filtro **Tu turno** deja solo los trabajos que requieren atención. Los demás filtros y el selector **Kanban / Lista** comparten ese conjunto de sesiones.
- The archive is not part of the board surface. A quiet Archived sessions button with its count sits under the lanes (30px, with an even 4px gap to the row's divider and the panel's bottom and left edges, so its label sits on the sidebar account row's line) and opens the archive in the Cmd+K surface: a full-height modal (it keeps its size however few cards match) with a focused search field over a grid of the archived sessions as compact board cards (same menu and actions; no Terminated status, PR progress line or footer strip: the title, then the branch with the time at its end, then the PRs on their own line), at least three to a row, every card in a row as tall as the tallest, newest first. One selection lights one card (the hover fill and a `border-strong` edge, switched instantly with no fade): the arrow keys move it through the grid as laid out (Left/Right one card within the row, stopping at its ends, Up/Down one row in the same column, Home/End, PageUp/PageDown), and the pointer takes it only when it actually moves. The search field keeps focus and points at the selected card (a combobox over a grid, since each card holds its own buttons and links). Enter or a click opens the session; ⌘↵ restores the selected card; ⌘⌫ asks to delete it through the same confirm as its trash button (from the search only when there is no text before the caret, so it never takes over text editing). Tab walks the selected card's own controls, then the close ✕, then back to the search. The search bar ends in the dialog's close ✕, and Cmd+K's Archived sessions (current project) and Archived sessions in a sidebar project's ⋮ and right-click menu (one shared list, with the count trailing, hidden while the archive is empty) open the same modal. Every entry point to it is named Archived sessions, a place, never a bare Archive, which reads as archiving the project; Archive stays the verb for archiving one session. It opens over whatever page is showing, never navigating there (only opening or restoring a session from it moves the user), and closing it leaves the page as it was.
- Las columnas tienen separación por espacio y tono. Cada encabezado muestra color semántico, nombre y contador.
- La tarjeta tiene la misma anatomía y las mismas piezas que la tarjeta del worker del mapa de flujo de trabajo: `WorkflowStatusPill`, `WorkflowNextStep` y `WorkflowAgentLine`, sin copias. De arriba abajo:
  1. Pastilla de estado y, a la derecha, solo la hora. La pastilla nunca se encoge ni se parte mientras quepa en la tarjeta; si no caben, la hora baja de línea. Compartir y archivar salen al pasar el puntero o enfocar, sobre la hora, sin mover el título; con **Archivar** fijo (PR fusionado) van a su lado.
  2. Título y, debajo, la rama.
  3. Chips neutros que bajan de línea: issue (`#98`), PR (`PR #128`, con el icono de su estado y, si hay comentarios, su número y los avatares dentro del chip) y tipo. Issue y PR son enlaces. Las personas de una sesión compartida cierran la fila.
  4. Línea **Siguiente**, con la regla y los textos del mapa. «Todavía no abre su PR» solo sale si la sesión tiene un issue: una tarea suelta puede no abrir nunca un PR.
  5. Barra de progreso solo mientras trabaja, como en el mapa; después, los artefactos.
  6. Pie: logo y nombre del agente a la izquierda; memoria y CPU a la derecha, que bajan de línea si no caben.
- Para un mismo estado, texto, icono y color de la pastilla son los del mapa («Validando» es azul; el color de las columnas no cambia). El Tablero no tiene tarjeta de revisión, así que conserva «Revisión fallida», «Reintentando revisión» y «Revisión cancelada»; en la fallida y la cancelada no hay línea **Siguiente**, porque «Esperando la revisión» contradiría a la pastilla. La vista Lista usa la misma pastilla. El resumen de PR distintos y el estado sin verificar se escriben bajo los chips, nunca junto a la pastilla.
- Sin efecto hover en la tarjeta, como en el mapa: al pasar el puntero o pulsar no cambian fondo, sombra, posición ni escala, y no hay brillo ni flecha. Quedan el cursor de mano, compartir y archivar, el hover propio de esos botones y de los enlaces, y el contorno `--ring` de 2 px con el foco de teclado. La vista Lista y la selección del archivo sí reaccionan.
- Title gets the visual weight. Avatar is small and recognisable, branch is mono and muted, PRs are compact evidence links, and timestamps/numbers use tabular figures where they scan in columns.
- One fixed action slot may appear on hover/focus without shifting the title. Destructive action remains visually quiet until intentional hover/focus but always keyboard reachable.
- Needs-human attention may use the dedicated semantic color and restrained motion. Do not pulse multiple cards, animate lane counts, or make success/caution states compete for attention.

### Shared-list rule

When several peer objects are primarily chosen or scanned—projects, settings sections, source choices, dropdown options—use a shared surface with adjacent rows and subtle dividers where necessary. Use individual cards only when each object carries a distinct, actionable operational payload, as board sessions do. Settings cards follow this with no outline: the filled background groups them and hairline dividers separate the items (rows fit their content with 10px vertical padding).

### Tarjetas ilustradas

- **Inicio y tablero vacío** reutilizan `ProjectSourceCard`. La escena de carpeta usa `FolderIllustration` con el icono de la acción. Debajo van el título, la descripción y la flecha de navegación.
- **Automatizaciones y Artefactos** comparten la superficie, el espaciado y la jerarquía de la tarjeta. Las plantillas ilustran el trabajo recurrente y la galería muestra el tipo de documento dentro de la carpeta.
- El hover usa la transición compartida. La ilustración responde al puntero cuando el sistema permite movimiento. El foco de teclado y el estado deshabilitado siguen visibles.

### Menú de comandos y skills

- `/` muestra **Comandos**, **Skills** y **Del agente**. La última sección reúne las entradas que el proveedor publica sin identificar su tipo. **De la app** identifica los atajos integrados.
- Cada fila muestra el nombre y una línea de descripción. El puntero y el teclado comparten una sola fila activa. El foco sigue en el campo del chat mientras se escribe o se recorren las sugerencias.
- La búsqueda compara el catálogo disponible por nombre y descripción y renderiza hasta 50 resultados. Mantén esa diferencia entre el catálogo y las filas que se muestran.

### Bandeja de notificaciones

- La campana abre un panel de altura limitada al espacio disponible. La cabecera mantiene visible la acción **Borrar todo** mientras el historial se desplaza dentro del panel.
- Cada aviso muestra el tipo con un icono, la hora y el título. El mensaje, la tarea, el proyecto y el equipo aparecen cuando aportan contexto. El texto largo puede ocupar varias líneas.
- **Requiere atención** identifica un aviso pendiente aunque ya se haya leído. **Resuelto** usa un tono neutro. El estado de lectura se indica con el fondo de la fila.
- La acción de borrar cada aviso aparece al pasar el puntero o al enfocar la fila con el teclado. En pantallas táctiles permanece visible.

| Claro | Oscuro |
| --- | --- |
| ![Bandeja de notificaciones en tema claro](docs/images/ui/notifications-light.webp) | ![Bandeja de notificaciones en tema oscuro](docs/images/ui/notifications-dark.webp) |

### Mapa de flujo de trabajo

La pestaña **Flujo de trabajo** de un orquestador dibuja el plan del issue como un mapa de nodos: issue, workers, PR final, revisor, CI, sincronización con main y punto final. Reutiliza la paleta y las tarjetas del tablero (`--sb-*`). Estas excepciones están aprobadas solo para este mapa:

- **Tarjetas sin borde** sobre el tono del carril, como las del tablero. La selección es un anillo de 1,5 px. Es una excepción a «evita tarjetas con contorno»: los nodos son objetos operativos con carga propia.
- **Cuadrícula de puntos sutil** solo en el lienzo del mapa. Indica que la superficie se desplaza y se elimina con un único componente.
- **Rojo (coral) para «pidió cambios»**: la línea PR final→revisión, la píldora del revisor, el cuadrito de la ronda y la línea «Siguiente» del worker. El ámbar se queda para «en revisión» y «atascado».
- **Conexiones y puntos de unión más fuertes** que los bordes: primer plano mezclado al 25 % (líneas) y al 35 % (puntos) sobre el carril, porque los tokens de borde son demasiado tenues para trazar conexiones. Las líneas no llevan flechas; la de integración es discontinua hasta que el worker se integra y morada y continua después.
- **Atribución de React Flow oculta** (licencia MIT).
- **Tooltip plano compartido** en los controles de icono. No se usa el tooltip invertido con flecha de la maqueta.
- **Ajuste a la vista** con mínimos de 0,8 en horizontal y 0,6 en vertical. Si el mapa no cabe, se ancla arriba a la izquierda para que la primera tarjeta se vea entera y el resto se recorre arrastrando.
- **Un solo revisor, el del PR final** (horizontal): los workers se apilan en una columna y convergen en el PR final; después van la revisión y el CI, y luego sincronización y punto final. Issue, PR final, sincronización y punto final comparten una línea central a la altura de los workers, y cada tarjeta se centra en ella sea cual sea su altura, para que sus líneas queden rectas. Revisión y CI corren a la vez: se apilan en la misma columna, una encima y otra debajo de esa línea, y las dos salen del PR final y llegan a la sincronización. En vertical, los workers bajan al PR final por el carril derecho. Ningún worker tiene tarjeta de revisión propia: las revisiones que tuviera se ven en su panel.
- **Puntos de unión a media tarjeta** (horizontal): las conexiones salen del centro de los lados de cada tarjeta, también cuando su altura cambia, y llegan al círculo del punto final a la altura de su centro. Siguen siendo curvas, como siempre.
- **Pestaña oculta**: un panel sin tamaño no ajusta ni cambia la orientación del mapa.
- **La tarjeta de sincronización siempre se ve**: fantasma cuando el daemon no tiene un nodo de sincronización.
- **Pulsos con Web Animations sobre `transform`** en las líneas de los workers que trabajan y en la línea PR final→revisión mientras se revisa. No se muestran con movimiento reducido.
- **Sin borde en las tarjetas que necesitan a la persona**: lo dice su píldora ámbar, no un anillo. El único anillo es el de selección.
- **Píldoras en reposo sin tinte**: el estado inactivo es texto atenuado sobre fondo transparente, para que solo los estados con significado lleven color.
- **Sin lazo de retorno**: pedir cambios no añade líneas; la recta PR final→revisión se pinta roja y continua.
- **Tarjeta de revisión**: se titula «Revisión» («Revisión de #N» en su nombre accesible y en el tooltip del título). Mantiene su ancho de 176 px, más angosta que la del worker.
- **Tarjeta del CI**: misma carcasa, píldora y tipografía que la de revisión, titulada «CI». La píldora dice en espera, corriendo, en verde, con fallos o sin CI; debajo van «N de M en verde» y hasta cinco checks, primero los que fallan y los que corren, y «y N más» para el resto. Muestra siempre los del último commit del PR final; el panel los lista todos con su enlace a GitHub. La vista previa de los ajustes usa la misma tarjeta con checks de ejemplo.
- **Rondas como cuadritos numerados**: rojo pidió cambios, verde aprobó, azul con contorno la ronda en curso; «ronda N · commit» de la última va al lado si cabe y, si no, debajo, en cifras tabulares. Se muestran las últimas que caben; las anteriores se resumen en un `+N` que las lista en su tooltip.
- **La revisión es la del commit actual del PR final**: sin revisión pedida dice «Sin pedir»; con el PR final ya integrado o cerrado sin veredicto, «Sin revisión». Los estados sin rondas se dicen con una frase. La píldora de la tarjeta y la del panel coinciden.
- **Atascado**: si la revisión falla o no termina, píldora ámbar, el motivo en la línea «Siguiente» ámbar, cuántos comandos se le bloquearon (la lista va en su tooltip y en el panel) y un botón «Ver qué pasó» que abre su panel.
- **Reintentando**: si Delegient ya está repitiendo el pase, la píldora dice «Reintentando» con su spinner y la línea «Siguiente» da el motivo, pero sin botón: todavía no espera a la persona.
- **Línea «Siguiente» del worker**: una sola línea dice qué falta o qué va a pasar, con fondo suave del color del estado (neutro si solo se espera). Si la pastilla y la barra de progreso ya lo dicen todo, no hay línea. Sustituye a las notas sueltas (cambios pedidos, informe pendiente, cola); la pregunta al orquestador va en su tooltip.
- **El worker dice solo lo suyo**: nunca repite el fallo, reintento o cancelación de una revisión; muestra «Esperando revisión» y el problema queda en la tarjeta de revisión o en el panel.
- **Terminada sin PR**: una parte que informó que acabó, no abrió PR y ya no está trabajando dice «Terminada» en verde y cuenta como lista, aunque su sesión se cierre después.
- **El estado de la tarjeta del issue es del issue**: «En curso», «Integrado»; el pie con el orquestador no lo describe a él.
- **Integrado dice dónde**: la pastilla lleva la rama en su tooltip. Si el worker sigue activo después, la tarjeta sigue «Integrado» y añade un aviso ámbar.
- **Agente en una línea**: logo y «agente · modelo» al pie de la tarjeta del worker, abajo aunque la fila la estire; la de revisión muestra solo el agente. Rol, modelo y razonamiento van al tooltip; la tarjeta del issue conserva el rol.
- **«Espera a» compacto**: una fila de chips numerados que baja de línea. Verde con marca: lista o integrada; azul: en curso; ámbar con alerta: problema o te necesita; atenuado: sin empezar. Con todo integrado se lee «Empezó después de #N», sin marcas.
- **Ningún texto se corta** en pastillas, línea «Siguiente», chips ni pies: bajan de línea y la tarjeta crece.
- **Sin color al pasar el puntero, sin animaciones de entrada y sin franja de resumen.** Mientras hay trabajo en curso, las tarjetas activas —trabajando o esperando a la persona— se ven encendidas y el resto se atenúa por opacidad; pasar el puntero o enfocar una tarjeta manda encima. Una tarjeta seleccionada nunca se atenúa y, sin tarjetas activas, no se atenúa nada.

### Paneles del flujo de trabajo

El panel lateral que abre una tarjeta del mapa (`components/workflow/panel/*`) sigue la maqueta aprobada como fuente visual, igual que el mapa. Excepciones aprobadas solo para estos paneles (2026-12-09):

- **Bloques `--sb-card` sobre el carril `--sb-lane`.** Cada sección del panel es un bloque de 14 px de radio sin contorno sobre el carril, como las tarjetas del tablero; dentro, las filas van sobre `--sb-chip`. Es el agrupamiento por tono, no cajas anidadas con borde.
- **Cabecera sin tarjeta**: número y rol en mono, título de 18 px, píldora de estado tintada (la misma del mapa) y dos líneas «Worker · agente · modelo · razonamiento» y «Revisor · agente · veredicto».
- **Respuesta de integración tintada.** El bloque «¿Se puede integrar...?» mezcla verde o coral al 9 % con `--sb-card`; nunca depende solo del color: lleva la respuesta en texto y cada condición con icono y texto.
- **Panel de ancho fijo de 640 px** (mín. de 640 px y 55 % del panel), igual para todos los paneles y todas las pestañas: cambiar de pestaña nunca cambia su tamaño. Debajo de 900 px de ancho se coloca bajo el mapa y debajo de 700 px pasa a una hoja (ver abajo).
- **Tres disposiciones según el ancho del panel de la pestaña (2026-12-11).** Con 900 px o más el panel va al lado del mapa; de 700 a 899 px, bajo el mapa (60 % del alto, mínimo 280 px); por debajo de 700 px es una **hoja** que cubre todo el panel de la pestaña, con el mapa montado debajo, y su primer elemento enfocable es el botón «Volver al mapa» (recibe el foco al abrir). Escape y «Volver al mapa» cierran la hoja y devuelven el foco a la tarjeta. La hoja entra desde abajo como el panel bajo el mapa y, con movimiento reducido, sin movimiento. El ancho de 640 px solo existe al lado del mapa; no hay un modo ancho. Las 8 pestañas del worker mantienen 328 px mínimos (8 × 40 px más el relleno) y, en una hoja más estrecha, la barra se desplaza en horizontal sin barra visible: todas siguen alcanzables con teclado (flechas, Inicio, Fin) y puntero.
- **Sin contornos: se agrupa por tono y con separadores finos.** Ninguna sección ni fila lleva borde; el foco es el único contorno (2 px inset `--ring`).
- **El estado se dice con icono y texto**, nunca solo con color (píldora, condiciones de integración, estados de CI y de comentarios).
- **Reloj en vivo y Gantt.** Los relojes se calculan desde la hora del servidor más el tramo abierto que cuenta; un tramo abierto `stopped` congela todos los relojes y muestra «Detenido». En el Gantt, lo detenido es un hueco con contorno discontinuo y la etiqueta «Detenido» (la convención del hueco) y **nunca se suma a ningún total**. Los números usan cifras tabulares.
- **Datos que el daemon no da: estado vacío honesto.** Cuando un campo no existe (o aún no llega) el panel lo dice con una frase y no inventa texto, estimaciones ni resultados; el dato se conecta cuando el daemon lo expone.
- **Un gráfico es una tabla más una imagen.** Cada gráfico (Gantt de Tiempo) va junto a una tabla real con los mismos datos («Registro de tramos», «Por worker»); el lienzo es `role="img"` con un resumen y la tabla es la vía de teclado y lectores de pantalla.
- **Sin color al pasar el puntero y sin franja de resumen. Movimiento del panel aprobado por la persona (2026-12-10), solo para el panel; el mapa sigue sin animación de entrada.** Al abrirse, el panel entra desde la derecha (desde abajo bajo el mapa): 24 px → 0 y opacidad 0 → 1 en 280 ms con `cubic-bezier(0.215, 0.61, 0.355, 1)`; al cerrarse hace lo inverso en 200 ms con ease-in y se desmonta. El hueco del mapa cambia al instante (el mapa no se reajusta ni se redibuja por fotograma). Al abrir y al elegir otra tarjeta, la cabecera, la barra de pestañas y las secciones suben 8 px y aparecen en 280 ms, escalonados 30 ms (la maqueta). Cambiar de pestaña no anima el contenido; el único movimiento es el deslizamiento del `Segmented`. Con movimiento reducido todo es instantáneo.
- **Cambios**: es la vista Archivos de la sesión (`SessionFileExplorer`: commits, Cambios/Archivos, contraer todo, acciones por archivo y «revisado») sobre una tarjeta de 14 px que ocupa el alto que queda del panel, leyendo y comentando en la sesión del worker, con los comentarios del revisor bajo su línea; «Abrir en» (el botón del topbar) abre su copia de trabajo. Si la copia ya no existe se revisan los parches del PR: sin el selector Cambios/**Archivos** (no hay archivos que mostrar), y editar, abrir y comentar desactivados con su motivo.
- **Git**: la rama y de dónde sale en mono sobre `--sb-lane`, y dos contadores de 20 px en cajas `--sb-lane` dentro de la tarjeta (la maqueta los usa; son la excepción a «sin teselas de métricas repetidas»).
- Colores solo desde tokens (`--sb-*`, `--color-*`); tooltip plano compartido; el teclado y los atributos `aria-*` nunca se relajan.

### Terminal and conversation

- The terminal is a working surface, not a decorative dark panel. Preserve its own palette, contrast, scroll behavior, and selection semantics.
- Never layer translucent UI or decorative gradients over live terminal content.
- Chat and TUI are alternate interfaces for the same session. Their surrounding orientation and actions must remain coherent across mode changes.

## 10. Motion, transitions, and feedback

Motion is functional and modest.

- Fast feedback: `--duration-fast` (120ms) for hover, color, icon, and small opacity changes.
- Normal movement: `--duration-normal` (150ms) for small layout and panel state changes.
- Sidebar and route shell may use the established ~280ms settle transition where layout must remain spatially legible.
- Use ease-out for entry, ease-in for exit, and ease-in-out for positional movement.
- The working spinner/pulse may animate to show liveness. Do not animate text, metrics, or layout merely to make the interface feel busy.
- Animations that loop or run while the user types animate only `transform` or `opacity`. Chromium runs those on the compositor; any other property (`background-position`, `mask-position`, `width`, `top`, `box-shadow`, color) restyles and repaints the element on the main thread every frame and delays input. `will-change` does not change that.
- For a light sweep across text, copy `.sidebar-working-shimmer` in `styles.css`: a masked copy of the text moved with `transform`. Do not add new uses of `.chat-working-shimmer`, which animates `background-position`.
- Check a new looping animation in a DevTools performance trace: while the page is otherwise idle it should show no Recalculate Style or Paint on every frame.
- Respect reduced-motion preferences: remove nonessential transforms and reduce transitions to immediate state changes.

## 11. Platform and responsive behavior

- **macOS:** maintain traffic-light clearance and the fixed titlebar navigation cluster. Page and session headers are the drag region; controls inside them opt out.
- **Windows/Linux:** each page renders its own header inside the center panel; preserve the Windows titlebar and Linux native frame and collapsed-sidebar inset.
- **Restauración de ventana:** el perfil de escritorio guarda posición, tamaño, maximización y zoom de la ventana principal. Si el monitor guardado ya no está conectado, se utiliza el área visible de la pantalla principal.
- **Narrow center panels:** compact secondary actions, then inspector content, before hiding the task itself.
- **Sidebar:** may collapse to its icon rail or an overlay; every icon must remain labeled through tooltip and accessible name.
- **Inspector:** collapses to zero without reflowing the active terminal/chat into an unusable transient width.
- **Keyboard:** every action that is visible on hover must be reachable by focus; shortcuts must respect the current route and never trigger a surprising cross-surface navigation.

## 12. Accessibility and resilience

- Meet contrast requirements in both dark and light themes; test real token pairs rather than assumed hex values.
- Visible focus rings use the semantic focus/ring token and are never removed for mouse-centric aesthetics.
- Communicate loading, error, offline, empty, and permission states explicitly.
- Preserve text alternatives for icons, provider avatars, status glyphs, and action-only buttons.
- Do not infer that a session is dead from an absent or failed runtime probe; the UI must communicate uncertainty accurately.
- Preserve spatial continuity while data streams: avoid flicker, sudden reorder, and broad skeleton replacement for a small local update.

### Interaction lifecycle to design and test

For every approved surface, design the full lifecycle rather than only the happy-path screenshot:

| Moment | Required question |
| --- | --- |
| Arrive | Is the purpose and next action clear without tutorial copy? |
| Leave untouched | Is there a calm, complete default state with no fake urgency? |
| Begin | Does focus move predictably and does the control state make the pending decision obvious? |
| Active / submitting | Is progress local, truthful, and free of layout shift or duplicate submit affordances? |
| Finish | Does success move the user forward naturally; does failure explain the actionable next step in place? |
| Interrupt | Do Escape, close, navigation, lost focus, daemon/network failure, disabled actions, and changed project/session state preserve user work and restore a predictable focus target? |

Test meaningful variants: dark/light theme, expanded/collapsed sidebar, long project or task text, keyboard-only use, narrow central pane, loading/error/empty state, and a state change arriving while the surface is open.

## 13. Explicit anti-patterns

Reject these patterns in renderer work unless a specific exception is approved:

- Generic SaaS hero/feature-grid language inside the application shell.
- Decorative gradients, glows, glass (except the Cmd+K, archive, and cloud New task surfaces defined above), blobs, textures, or ornamental shadows.
- ALL CAPS labels, uppercase tracking used as decoration, or mono used to make ordinary prose look technical.
- A rainbow of status colors, decorative accent borders, or color-only meaning.
- Oversized avatars or icons that compete with task names and state.
- Large empty padding that lowers operational density without aiding comprehension.
- Uniform rounded cards separated by gaps when a shared container with dividers better expresses a list.
- A border around every row, field, option, card, and nested panel; stacks of outlined containers; or a drop shadow on permanent content.
- Repeated labels, helper paragraphs, captions, or subtext that merely restate an obvious control or choice.
- A new button, select, tooltip, menu, dialog, or icon treatment when the matching shared primitive already exists.
- Repeated metric tiles when one table, timeline, or state glyph is clearer.
- Tiny low-contrast explanatory copy that conceals an important system state.
- Fake terminal screenshots, fake progress, or generic “AI” illustration.
- Moving controls on hover, layout shifts on data refresh, or shortcut behavior that changes routes unexpectedly.

## 14. Implementation rules

- Start with existing renderer components, shadcn primitives, semantic tokens, and nearby patterns.
- Do not create a parallel token system, raw inline color palette, or one-off global style for a single screen.
- Keep visual behavior in the renderer; daemon facts and lifecycle logic remain in the backend.
- For a new named token, prove that existing semantic roles cannot express the need. Add it to `frontend/src/styles/tokens.css`, then expose it through `styles.css` only when Tailwind/component usage requires it.
- For visual changes, test dark and light themes, compact sidebar, narrow center panel, keyboard focus, disabled/loading/error states, and at least one screen with real long project/session names.

## 15. Design QA checklist

Before calling a visual change done, verify:

1. Does the reader see the active task and next useful action before secondary metadata?
2. Is every color semantic and every status truthful?
3. Did we reuse existing tokens and primitives?
4. Is every word sentence case, necessary, and at the right point in the decision—not a label or subtext duplicate?
5. Did we remove default borders/shadows and then add back only the structural ones this surface genuinely needs?
6. Are peer choices a shared list with dividers rather than spaced, individually bordered cards?
7. Are dense lists grouped and scan-friendly without becoming cramped? Are project rows compact enough for an all-day sidebar?
8. Does focus work without hover? Does reduced motion remain coherent? Are icon-only actions named by accessible label and, where needed, tooltip?
9. Does the change hold on dark/light themes, all desktop platforms, compact sidebar, narrow center width, long text, and loading/error/empty states?
10. Did we avoid introducing a generic dashboard/card-grid pattern where AO already has a stronger operational model?

### Review outcome

Approve only when the answer to every applicable check is yes. Otherwise classify the finding so the next step is concrete:

- **Blocker:** creates misleading operational state, inaccessible action/focus, unsafe destructive affordance, or a new one-off primitive.
- **Must fix:** violates an explicit visual rule: heavy/individual borders, gradient, permanent decorative shadow, ALL CAPS label, noisy helper copy, or duplicated component treatment.
- **Follow-up migration:** a legacy surface outside this reference boundary that should be aligned later; record it without using it to lower the standard for this change.

## Capturas de referencia

Capturas de Electron en macOS con datos de ejemplo. Cada enlace abre la imagen a tamaño completo.

| Superficie | Tema claro | Tema oscuro |
| --- | --- | --- |
| Inicio y accesos a proyectos | [Claro](docs/images/ui/home-light.webp) | [Oscuro](docs/images/ui/home-dark.webp) |
| Tablero con tareas | [Claro](docs/images/ui/kanban-light.webp) | [Oscuro](docs/images/ui/kanban-dark.webp) |
| Tarjetas del tablero vacío | [Claro](docs/images/ui/board-folders-light.webp) | [Oscuro](docs/images/ui/board-folders-dark.webp) |
| Menú `/` del chat | [Claro](docs/images/ui/slash-menu-light.webp) | [Oscuro](docs/images/ui/slash-menu-dark.webp) |

## Decisions log

| Date | Decision | Rationale |
| --- | --- | --- |
| 2026-09-03 | Dark-first, token-led, compact operational UI | Matches AO's long-running desktop workflow and renderer source of truth. |
| 2026-09-03 | Geist/Geist Mono remain the typographic system | They are bundled, legible at dense sizes, and already define renderer hierarchy. |
| 2026-10-09 | macOS uses SF Pro / SF Mono; Geist stays the bundled default elsewhere | System faces match native macOS chrome and get optical sizing for free. |
| 2026-09-03 | Color is reserved for semantics and active focus | Parallel-agent supervision depends on fast, trustworthy scanning. |
| 2026-09-03 | Shared list containers with dividers are preferred over spaced sibling cards | Better density and clearer grouping for projects and sessions. |
| 2026-09-03 | Existing platform shell behavior is part of the design system | macOS traffic lights, Windows titlebar, and collapsible inspector are product behavior, not incidental CSS. |
| 2026-09-03 | The approved reference set is intentionally narrow | AO is mid-migration; unfinished screens must not become accidental design authority. |
| 2026-09-03 | Sentence case and concise decision-relevant copy are mandatory | The interface should carry operational clarity through hierarchy and state, not verbose explanation or technical-looking labels. |
| 2026-09-03 | Borders and shadows are structural/elevational exceptions | The future UI favors one composed surface, shared lists, quiet dividers, and stable hierarchy over a field of outlined cards. |
| 2026-09-04 | Settings language follows the user's task, not internal architecture | “Agents” describes installation/setup and “Accounts” describes sign-in/account management more clearly than “Harness” or “Subscriptions”. |
| 2026-09-04 | Installed agent rows use a terminal, compact state | A disabled Installed button is clearer than a detached check icon; stale details must not make a completed installation look actionable. |
| 2026-09-04 | Only trustworthy user-facing data belongs below an agent name | The model catalog's `binaryVersion` is an internal cache fingerprint, so it must not be presented as a CLI version. |
| 2026-09-16 | Home: quiet Star-us link; 2×2 action grid with standalone in-grid; recent rows use NavRowHighlight | Rejected accent CTAs, Connect Mobile on home, and flat hover washes — keep home minimal and aligned with sidebar row chrome. |
| 2026-09-16 | Brand mark clicks to home with no hover/focus fill | Separate home affordance and sidebar focus wash on the brand were rejected. |
| 2026-09-16 | Resize grips: fixed 80vh hover pill on center-pane border; clamp to panel min/max ∩ CSS max-width | Rejected always-on/`::after`/inset grips and unclamped pointer-following (inspector flew past both limits). |
| 2026-10-08 | Resize grips: replaced the 80vh pill with a hover-only 2px line on the edge that fades out at both ends | The pill (including active/click state and cursor-following variants) looked bad; JS border tracking removed. |
| 2026-10-09 | Home: with Developer Mode and Cloud on, Clone to the cloud replaces the standalone cell; card labels use verb + source; cards rest on `bg-card` and hover to `bg-accent`; recent rows sit under the grid with no heading of their own, one 40px line each (no path), hover pill on `bg-card` | A fifth full-width row broke the 2×2 grid; the old translucent hover made cards darker instead of lifting them; the separate recent-projects title and two-line rows made home taller than it needs to be. |
| 2026-10-14 | Installed agent rows show muted "Installed" text; install is one ghost "Install · <method>" with a borderless chevron menu | A disabled filled button read as a control, and the bordered split pill broke the settings rule that only inputs, selects and switches carry an edge or fill. Supersedes the 2026-09-04 disabled-button row. |
| 2026-10-14 | Settings cards: no outline, filled background groups them, hairline dividers between items, rows fit their content with 10px vertical padding | The person asked for borders only between items, not around containers. Rows sit 16px in from the card edge and the page title and section headings follow that inset. |
| 2026-10-15 | New Task is a page, not a modal (cloud projects keep the dialog for now): the session's own chat with no session yet. An empty header-height strip (window drag on macOS) holds the session header's place, the empty chat centers in the window, the agent sits at the top of the model menu, and the project is the only control in a tray hung under the composer. Sending keeps everything in place with no composer shimmer; the composer stays usable for queued follow-ups while the session sets up, and the session header slides into the strip. Welcome sample prompts are a centered row of bordered pill chips with short labels | The modal hid the chat the task becomes, and every handoff moved the composer; the chips are an intentional pill exception, read as suggestions rather than list rows. |
| 2026-11-01 | Add Project: Local/Cloud is a first step of two tiles, and the sources are a 2×2 grid of the same borderless tiles | Cloud sat in the same list as local sources, mixing "where agents run" with "where the code comes from"; tiles in both steps keep the flow consistent with Home. |
| 2026-11-04 | One `Button` for every action, `Pressable` for rows/cards/tabs; ghost buttons use the growing hover pill; no press scale anywhere | The person disliked the tap-scale and found ~280 raw buttons and ~200 variant-restyling overrides; the sidebar's hover pill is the ghost interaction they want everywhere. |
| 2026-11-05 | Every settled chat turn opens with "Worked for <time>": the fold, with a chevron, when the turn has steps; plain text when it went straight to its answer. The time never repeats on the action row. As a turn settles nothing in view jumps: "Worked for" fades into the row reserved under the prompt, the reply slides up into the room its steps left, and the live row fades where it was | The person wanted the time on every reply, and the time moved between the top of some turns and the action row of others; the settle handover dipped the whole chat and glided it back. |
| 2026-11-08 | Sidebar updates are one 36px filled row above the footer (no outline or shadow): what is happening ("Update available", "Downloading update", "Ready to install", "Update failed") ending in the update icon, an arrow in a brand-blue circle. The whole row is the button that does the next thing (download, restart, retry), and hovering it steps the fill up a shade instantly (no fade, no growing pill inside an already filled strip); a download in progress is not pressable. Once a download starts the same circle fills with its progress, and when ready it is a solid brand-blue disc with the restart arrow cut out (never a circular icon inside a ring); a failed update is the same disc in the destructive red. No dismiss control and no separate button. "Update available" is plain text with the version (one "v", nightlies cut to their base) beside it in small dimmed text, and no hover card; and release notes live in Settings → Updates and the restart dialog. A failure's reason is in the row's tooltip. Downloads never show a percentage. Failing update checks never reach the sidebar; only a failed download or install does | The team found the orange "Update check failed" card loud for something nobody can act on, the grey "Restart to update" slab read as disabled, the percentage was noise, and the footer stacked up to five rows. An icon whose circle becomes the progress keeps one shape from Update to Restart. |
| 2026-11-10 | The board's archive is a searchable modal of session cards in the Cmd+K surface, opened from a quiet Archive button under the lanes | The inline archive could not be searched and crowded the board. Compact palette-style rows were tried and rejected: the person wants the archived cards themselves, only inside the modal. |
| 2026-11-13 | The archive's entry points (board button, sidebar project menu, Cmd+K) are labelled Archived sessions, not Archive | A bare Archive beside a project's other actions read as the verb, archiving the whole project. A noun names the place; Archive stays the verb for one session. |
| 2026-11-18 | The sidebar update row carries no brand blue. Available and downloading keep the arrow in a ring, drawn in the foreground colour, with the ring as download progress. When a build is ready the row reads "Update ready" and ends in a small "Restart" label on the `primary` button surface; a failed update ends in "Retry" on the `secondary` surface, with the icon in the destructive red. The whole row is the button. The status can wrap to keep the full text visible alongside the action. Supersedes the brand-blue ring and discs of 2026-11-08 | The solid brand-blue Ready disc read as off-brand next to the neutral shell, and an icon alone did not say that pressing restarts the app. |
| 2026-11-18 | Looping animations animate only `transform` or `opacity`; working sidebar titles sweep a masked copy of the title with `transform` | The old `background-position` sweep repainted every working row each frame and delayed typing while replies streamed (ADEMark A8 median 50.1 to 35.4 ms). |
| 2026-11-19 | Sidebar activity carries colour: the working spinner is blue, the working title sweep is tinted blue at low strength, the unread dot stays filled grey, and a collapsed project keeps its icon with the orchestrator button's corner dot for working and unopened finished turns (the red attention alert still replaces it) | Working and finished turns were both grey, so a long list had to be read row by row; the board already used the working blue. A green unread dot was tried and dropped: it competed with ready-to-merge green and made every changed row loud. Swapping a project's avatar for a spinner or dot hid which project it was; the corner dot already means "new reply" on the orchestrator button. |
| 2026-11-22 | Filled buttons keep `--radius-md` corners (in step with the window radius) and use an edge 13% darker than the fill, a 12% top highlight, an 8% bottom shade and a 1% outer shadow; selected tab pills share the bevel. The Orchestrate accent is one mid-tone blue, `#338ad3`, with white text in dark and light. Small text in the accent (links, inline code, skill tokens, file-status letters) uses `--color-brand-logo-text` (`#66a4de` dark, `#2f6da4` light). Supersedes the pastel `#79b0dc` dark and navy `#304c83` light accents | Tuned in the button lab across all themes. One accent in both modes reads as one brand; the fill is too dark for small text, so text gets its own shade that clears 4.5:1. |
| 2026-11-23 | Under Interface v2 (see the 2026-11-24 row), expanded project sessions hang off a tree rail: a 1.5px spine at 15% of the muted text colour under the project icon, an 8px arm into each row's centre, a rounded elbow into the last child, and each row's pill starting 2px after its arm | Requested so a project's sessions read as its children at a glance. The list paints the spine once and each row its own arm, so the spine stays whole while a row is dragged and nothing animates (no layout animation in the sidebar, #8859). |
| 2026-11-23 | Onboarding actions are the shared `Button` at its own sizes in one row under each step: Back (`quiet`, icon and label) at the start, then a way past the step (`ghost`: Skip, Skip setup) and the primary last. No custom arrow tile or enlarged buttons. The welcome page says what Orchestrator is in its opening line and narrates the preview as three numbered steps on a thin rail, the playing step's number filled and the others dimmed (chosen from five copy directions). After setup there is no guided tour: Home opens with Add Project over it, and a new project lands on its orchestrator's chat, which asks for the project's first task with orchestration sample tasks | The oversized arrow button broke consistency, Sign in's "Or continue without an account" sentence under the button read as awkward, and the team wants the app to make the first project and task obvious without a guide |
| 2026-11-24 | A workspace file the chat can open, and a file @-mentioned in a sent message, shows its Files-tree icon (Pierre Trees' complete set, in the tree's colours) on a faint wash of the accent (`--color-chat-file-bg`) with a pale shade of the accent as text (`--color-chat-file-text`), both mixed from the theme's accent so a named theme recolours them, and 2px of margin on each side. Code names and paths not in the workspace keep the plain inline-code chip, and hover stays as before | Every path, function name and missing file looked like the same blue chip, so nothing showed what opens. Reusing the tree's icons makes a file look the same in chat and in Files |
| 2026-11-24 | **Interface v2** (Developer mode preview, off by default; Settings > General). Under `html[data-new-desktop-ui]` (`styles.css`, last block): the dark centre panel is darker than the sidebar and frame (a 15% black plate when translucent; opaque swaps the theme's page and sidebar colours, so the frame takes the page colour and the panel the sidebar colour); the translucent shell tint is 5 points more opaque (75%, 77% light); in translucent dark, menus and popovers lift 6% toward white so they stay above the darker centre; the centre panel edge is 30% of the strong hairline (15% with the sidebar closed), and in dark a 3% text tint (2% with the sidebar closed) so it reads a step lighter than the frame; selected tabs and dropdown triggers are flat (triggers keep a 2% text-tint edge in light and none in dark, where any edge adds up with the tinted face into a ring; in dark a trigger's face brightens 6% toward white on hover and 10% while pressed or open, where light deepens it), and a selected tab does not change on hover; the composer has an 18px corner (`--radius-chat-composer`, 20px with the flag off) and 10px of padding on every side (12px with the flag off), and its add, dictate and send buttons and its pickers take its radius less that padding (8px), so their corners run concentric with its own; the user's message bubble tightens by 1px to 9px above and below and 11px at the sides (10px and 12px with the flag off); sidebar row actions keep their hover fill, with corners at the row's radius less their 4px inset (6px) and 14px icons; hovers are instant and nothing fades, except a menu or popover opening, which scales 0.96 to 1 over 160ms on `cubic-bezier(0.16, 1, 0.3, 1)`, opaque throughout; primary and accent buttons are the Radix Themes classic button (primary as its high-contrast form, edge drawn as an inset ring, no border), while secondary, destructive and other filled buttons are flat with a 4% text-tint edge; buttons, inputs, select triggers, top-bar tab pills and split buttons take the centre panel's corner radius (`--radius-control` = `--radius-center-panel`); in dark the chat composer has a 6% text-tint hairline, and with the New Chat project tray under it the two share one outline (the composer's bottom edge breaks over the tray, whose sides flow out through 6px fillets); on a page with no top bar (new chat) the panel keeps the floating frame with its top at the window inset, so toggling the sidebar slides the top edge between the inset and the bar's band with the sidebar; the sidebar's slide and everything that follows it use one 450ms drawer ease-out, `cubic-bezier(0.32, 0.72, 0, 1)` (`SHELL_PANEL_DRAWER`, CSS `--ease-shell-panel`); collapsing the sidebar leaves a 48px rail of the nav buttons (Search, Automations, Artifacts, Usage as 32px squares with 16px icons, account, mobile and settings at the foot, 12px from the window's left and bottom edges): the sidebar keeps its layout and is clipped to the rail on the same curve, each nav pill narrows to a square around its unmoving icon as its label fades, and the project and session lists fade out; the Settings nav collapses to the same rail with a Back icon at the foot; page titles slide with the sidebar from their open inset to just past the titlebar cluster; on macOS the window edge spacing grows 2px (centre panel inset 8px so its radius drops to 10px, sidebars 2px further in, traffic lights 2px right) while the top bar keeps its 50px height with 32px controls (8.5px above and below), the sidebar's first row starts on the centre panel's top line, and the panel's top edge slides only on a sidebar toggle, never on a page change; nested chat lists (an open tool-call group, related-call subgroups, a subagent's steps, background updates) hang off the sidebar's tree rail, with each arm on its row's header line; overlays nest their corners by R = r + d (an outer corner is the inner corner plus the gap): rows, highlights and search fields keep 8px, so a menu, select or option menu panel (1px edge, 4px padding) takes 13px and Cmd+K (rows 7px in) 15px, and a segmented switch inside one takes its track's radius less its padding; selects, option menus, popovers, hover cards and Cmd+K share the menus' 5% edge, select rows are menu rows (28px, full-strength labels, 12% highlight) and Cmd+K's highlight is 12%; settings triggers, inspector and board fields and settings groups take the control radius, with triggers 28px tall (the composer's pickers keep the composer's concentric size); in dark, settings group dividers are 5%, chat blocks (code, tables, tool output, plans, docks) take the composer's 6% hairline with a 3% table header, and board cards keep a 4% edge, brighten to 8% under the pointer and never shrink on press; switches are flat, and in dark brighten under the pointer and while pressed. With the flag off the rules above stand unchanged | Requested as one previewable look before it becomes the default. Kept as CSS under one attribute so turning it off is exactly the current UI. |
| 2026-11-24 | The Device tab draws the live device inside a hardware frame: a graphite titanium rim like Space Black (a conic light-and-dark sweep with a dark outer edge and a lit inner edge), a black glass bezel, metal side buttons and a soft shadow under the device. The metal is the same in both themes. This is the one place gradients and a permanent shadow are allowed; they stay on the frame and never cover the live screen | A picture of hardware only reads as a device when it looks like metal; the flat black frame vanished on the dark canvas and the flat grey band looked unfinished. |
| 2026-11-24 | Onboarding ends with "How should agents finish their work?": archive chats when their PR merges, review every PR (with the reviewer agent), and work on assigned issues (only when issue intake is available), as rows of the Tools step's list with switches, plus one muted note. The choices become each new project's config. The preview plays the PRs' trips through CI and review on a loop | Gives new users the finishing defaults up front without a settings page, in the same row list and drawing as the rest of onboarding |
| 2026-11-25 | A sidebar row, a collapsed project and Cmd+K show a session waiting on the user as a bare amber question mark (no circle); the red alert stays for CI failing, merge conflicts and changes requested | The red alert for an agent's question read as an error. `--color-status-needs-you` is almost the same red as `--destructive` in dark, so the question takes the review amber (a person's turn), and the question mark keeps it apart from the review alert. |
| 2026-11-25 | Onboarding's last page becomes "What new projects start with" choices under "How should agents finish their work?": a "Default agent" row with an agent picker (the Add Project sheet's agent menu rows; one agent for the orchestrator and workers, which project settings can split), then switch rows for review, "Fix failing checks and merge conflicts", "Fix review comments", archive on merge and assigned issues, replacing the muted note. Sign in is titled "Continue with an account" and moves on by itself once signed in. Tools lists a few harnesses; "N more harnesses" opens the rest in a dialog over the page, so Tools never scrolls a list inside a list | Picking which agent runs new projects is a choice even on a machine that is already set up, without adding a page; the auto-fix behaviours should be switches, not a statement; a signed-in page with nothing left to do should not wait for a click; two scrollbars, and rows drawn over the actions on macOS, came from the nested list scroller |
| 2026-11-26 | Interface v2 menus: compact 28px rows (20px line, 4px padding) in `--foreground`, no leading icons in action menus (words only; a submenu's chevron stays, in the label's colour; an app's logo stays, on "Open in" and its apps, and a menu listing apps keeps every row's icon so its labels line up; option menus keep their logos), destructive rows red; the highlighted row and an open submenu's row take a 12% foreground fill, and a highlighted destructive row takes a 22% red fill with its label lightened a quarter toward the foreground; the menu panel's 1px edge is a 5% foreground hairline; key hints sit at the right edge in the label's size, muted; dividers inset 8px at a quieter tint. A menu row may take one letter that runs it while the menu is open (Rename R, Pin P, Copy path C, Fork F, Open PR O, Copy branch B, Archive A in the session menu; New task N, Open orchestrator O, Open dashboard D, Copy path C, Pin P, Project settings S in the project menu). A row that removes or deletes a project never takes a letter. Overlays open on their final contents: their data is read on hover-rest, press or focus of the trigger, never after opening | Muted labels on the dark menu surface were hard to read, and 31.5px rows set every label after the first on a half pixel, blurring it. The session menu opened on a "Preparing workspace" row that swapped to "Open in" once its lookup returned. |
| 2026-11-26 | Interface v2 fields share one recipe (`styles.css`, end of the v2 block): the input fill, a 3% edge (`--color-border-settings-input`), the control corner and 13px text, with focus turning the edge to a 55% ring tint. Shapes: field 32px (forms, every `SelectTrigger`, which is flat rather than raised), compact and search 28px (in a top bar, the bar's 32px), text area with 8px block padding, and inline edit (no box at rest, the field focus ring when editing). The shared `Input`, `SelectTrigger`, settings, inspector and menu-search fields take it by default; a self-styled field opts in with `data-field` set to `field`, `compact`, `search`, `textarea` or `inline` (`none` opts out), and one that pins its own corner reads `--field-radius`. The recipe uses zero-specificity selectors, so a caller's own utility still wins; the chat composer and the browser address bar keep their own look. Every `Select` opens as the option menu (`ui/select.tsx` draws `OptionMenu`'s panel, rows and label, anchored under the field and sized to its entries, no scroll arrows), at any flag setting | Fields had 8 heights, 4 corners and 4 fills across 120 call sites, and dropdowns drew as raised buttons beside flat inputs of another height. |
| 2026-11-26 | In Developer Mode, a PR's review comments and failing CI draw in chat as one right-aligned 12px muted line per PR, on the side the user's own messages sit, with no box or border: "3 comments from [avatars] coderabbitai on #9120", "and ✕ 2 failing checks" when CI failed too. Up to three 16px avatars (people before bots, bots as rounded squares, as in the Reviews tab) sit 2px apart without overlap, with "+N" for the rest; one or two reviewers are named, more are counted. While the agent works the line ends in "after this turn", and comments that keep arriving update its counts in place; once sent, the same line keeps its place and ends in the newest time among its messages: a review comment's forge time, or for a CI failure, which carries no forge time, when AO delivered it. Clicking anywhere on the row opens every comment on one shared surface (avatar, reviewer, file, then the comment at 13px, hairline dividers between), then the failing checks. Changes requested and merge conflicts keep their left-aligned PR row. Outside Developer Mode, chat keeps the left-aligned PR row for all four, one per queued message | Queued review comments stacked one identical row per comment under the working row (each mid-turn comment is its own queued turn, so #9063's burst merge never saw them together). A quiet line that does not move on pickup was picked from four prototyped options; right-aligned after trying centered, since it reads as input waiting for the agent. Behind Developer Mode while it is tried. Avatars do not overlap because no ring colour matches the chat panel under every theme and Interface v2. |
| 2026-11-27 | Comments and mentions in a shared Cloud session: a message that tags people draws as the user's bubble shape (`CHAT_BUBBLE_SHAPE`: the chat's `rounded-lg`, and in the timeline the bubble's own text size, line height and Interface v2 padding through `.chat-bubble`) with only a dashed `foreground/25` edge and no fill, the same for everyone; a commented passage takes `--color-comment-highlight`, `--color-comment-highlight-strong` while its thread is open, and a quote's edge `--color-comment-quote-edge` (yellow, with light values deepened and checked against the canvas, see `tokens.css`); opening a mention and "Jump to message" share one flash, a background tint (`--color-accent-weak`) that fades back to the message's own surface over 1.6s (`[data-chat-flash]`, `lib/chat-flash.ts`), with a 1px accent outline instead under reduced motion; a team in an inline chip or the @ menu is `TeamTile` `xs` (16px, `rounded-xs`, the nano type step) | A tagged message must read as a message, not a card, and stay distinct from a queued one; comment tints need their own hue because the accent already means selection and focus; a ring or glow on permanent content is against the no-glow rule. |
| 2026-12-09 | El mapa de flujo de trabajo tiene excepciones propias: tarjetas sin borde con anillo de selección, cuadrícula de puntos, rojo para «pidió cambios», conexiones más fuertes que los bordes, atribución de React Flow oculta, ajuste anclado arriba a la izquierda, sincronización siempre visible y pulsos con Web Animations | Es una superficie de lectura y recorrido, no una lista: necesita conexiones legibles y una señal clara de dónde hay trabajo y dónde se devolvió. |
| 2026-12-09 | El panel de un worker del flujo de trabajo mantiene 8 pestañas (Resumen, Cambios, Instrucciones, Actividad, Historial, Git, Tiempo, Consumo) en modo icono con tooltip, como excepción al límite de 2 a 5 del `Segmented`, y sigue la maqueta aprobada (bloques `--sb-card` sobre el carril, respuesta de integración tintada, ancho fijo de 640 px en todas las pestañas, decidido el 2026-12-11). | Las pestañas son vistas hermanas de un mismo objeto y cada una se usa con frecuencia; agruparlas en un menú escondería Cambios y Tiempo. La maqueta es la fuente visual aprobada por la persona. |
| 2026-12-11 | Los paneles del flujo de trabajo tienen un ancho fijo de 640 px (como mucho el 55 % del panel) en todas las pestañas; se quita el ensanchado a 760 px de Cambios y Tiempo y su animación `clip-path` | La persona no quiere que el panel cambie de tamaño al cambiar de pestaña; 640 px deja ver las 8 pestañas, el Gantt y el diff sin saltos. |
| 2026-12-11 | Los paneles del flujo de trabajo pasan a una hoja con botón «Volver al mapa» por debajo de 700 px de ancho de la pestaña y se colocan bajo el mapa entre 700 y 899 px; la barra de 8 pestañas se desplaza en horizontal en una hoja de menos de 328 px | Con 320 a 390 px no cabe un panel lateral; la hoja da todo el ancho, mantiene el mapa debajo y deja las 8 pestañas y el botón de volver alcanzables con teclado. |
| 2026-12-21 | El mapa de flujo de trabajo enciende las tarjetas activas (trabajando o esperando a la persona) y atenúa el resto por opacidad (0,55 en tarjetas, 0,35 en líneas y pulsos) mientras hay trabajo; pasar el puntero manda encima con su atenuación de siempre. Las tarjetas que necesitan a la persona llevan un anillo ámbar de 1 px y las píldoras en reposo no llevan tinte | La persona quiere ver de un vistazo dónde hay trabajo y dónde se la espera; la señal usa opacidad y el ámbar de «turno de una persona», sin color nuevo ni animación, y el estado sigue diciéndose con glifo y texto. |
| 2026-12-28 | Las tarjetas del mapa que necesitan a la persona ya no llevan anillo ámbar; lo dice solo su píldora ámbar | La persona no quiere bordes en las tarjetas: el anillo se leía como un borde añadido, y la píldora ya da la señal con glifo, color y texto. |
| 2026-12-29 | Several orchestrators per project: the project row is chevron, avatar and name and only discloses; ＋ and ⋮ add an orchestrator, task or terminal and reach the Board; the list under a project holds only its orchestrators (bold, named, with the issue number) and their workers; tasks opened by hand live on the Board (#123) | Mixed sessions hid which worker belonged to which orchestrator, the orchestrator had no row of its own, and opening the Board by clicking the name had to be guessed. |
| 2026-12-30 | Every orchestrator always shows its workers' chevron; without running workers it opens onto “No workers yet” or “No worker is working” (#167) | A chevron that only appeared with workers could not be told apart from a list that had not caught up, so there was no way to know whether an orchestrator had any. |
| 2026-12-29 | A project runs several orchestrators: «New orchestrator» asks only for a name in a small dialog, the open orchestrator's tab reads «Orchestrator · <name>», and the board's Orchestrator button lists them in a menu once there is more than one | The name is how the person tells them apart; one orchestrator keeps the single click |
| 2026-12-29 | A project's terminals open as tabs beside Board, each a plain shell in the project's real folder, with a header showing the folder and branch; they are not listed in the sidebar | The person wants a quick shell on their own checkout, as in Orca, without starting an agent or an orchestrator, and the sidebar stays a directory of agent work |
| 2026-12-29 | An orchestrator is deleted from its own menu (⋮ and right-click) in one step, and archived orchestrators appear in Archived sessions (#160) | Orchestrators could be archived but never found again or removed; to the person one is a conversation they can throw away |
| 2026-12-30 | Ideas are ordered by priority by dragging their cards on the wall; the daemon keeps the order and a new idea goes last (#168) | The person asked to rank their plans, with movement that never jumps |
| 2026-12-30 | Project planning lives on its own screen: a chat column beside an idea wall, entered from the project menu and the command palette; planning chats are never sidebar rows (#157) | Ideas outlive the chats that produced them, and the sidebar is for work in progress |
| 2027-01-01 | The planning bar lists every conversation once, with its plans under it and their state as three rising steps; implemented work is closed (#209) | Finding a plan took opening chats one by one, and finished work looked the same as open work |
