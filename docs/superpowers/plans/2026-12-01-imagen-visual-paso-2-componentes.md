# Imagen visual de Delegient — Paso 2: componentes base. Plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Llevar los componentes base (`frontend/src/renderer/components/ui/*` y sus superficies compartidas) al lenguaje fijado en el paso 1 (#9): sin bordes ni sombras, capas de gris por tono, escala simétrica y hover suave, con un selector segmentado nuevo animado con Motion. Issue: #10.

**Architecture:** Cada componente se cambia en su propio fichero de `components/ui/*` (variantes `cva` y clases), apoyándose en los tokens del paso 1 (`--piece`, `--flyout`, `--flyout-accent`, `--group`, `--list-row-*`, `--radius-row`, `--radius-group`, `--size-row`, `--list-inset`). Los estilos que viven en `styles.css` (`settings-menu-surface`, `settings-segment`, radios de overlays `html[data-new-desktop-ui]`) se cambian en el mismo task que su componente. Pantallas: solo los usos que dependan de un nombre que desaparece (`settings-segment`, `button-raised`).

**Tech Stack:** Electron + React 19, Tailwind v4.3, shadcn/Radix, `motion` 12 (`motion/react`), Vitest (`npx vitest run`), `tsgo` (`npm run typecheck`).

**Spec:** `docs/superpowers/specs/2026-11-30-imagen-visual-rapidauth-design.md` (paso 2) y los tokens/clases ya en `frontend/src/styles/tokens.css` y `frontend/src/renderer/styles.css`.

## Global Constraints

- Sin bordes de caja, sombras, relieves ni degradados. Separador solo entre grupos de acciones de un menú: 1px `color-mix(in srgb, var(--border) 50%, transparent)`.
- Escala: fila/enlace 44px · radio 12 (`--radius-row`); buscador 40px; contenedor/superficie flotante radio 18 con 6px de margen interior (12 + 6 = 18). Controles: `--radius-control: 10px`.
- Botones: `xs` 28px · `sm` 32px · `default` 36px · `lg` 40px (nuevo); iconos `icon-xs` 28 · `icon-sm` 32 · `icon` 36.
- Hover más tenue que el activo (`--list-row-hover` frente a `--list-row-active`), pastilla redondeada con margen, nunca de borde a borde; hueco mínimo entre filas.
- Iconos: no fijar `size-*` en iconos en línea (la regla `--icon-size` del paso 1 los ajusta al texto).
- Sin barras de scroll (regla global del paso 1); no añadir estilos de scrollbar.
- Motion para cambios de forma/posición (indicador de segmentado y pestañas); hover y pulsación en CSS (`transition` 120ms, `active:scale-[0.98]`); todo con `motion-reduce` respetado.
- No se cambia funcionalidad. Commits en inglés con `Refs #8`, sin atribución a IA.

## Review Focus

- **Tema claro dentro de un grupo blanco:** `--group` y `--piece` son ambos `#ffffff` en claro; un campo o botón secundario dentro de `.settings-grouped-rows`/`.list-surface` desaparecería. Debe seguir distinguiéndose (Task 1 lo fija y lo prueba).
- **Foco con teclado** sin bordes: todo control enfocable muestra un anillo visible (2px `--ring`) en claro y oscuro.
- **Deshabilitado** sigue distinguiéndose de activo (opacidad 50 %) en botones, campos, checkbox y segmentado.
- **Movimiento reducido:** con `prefers-reduced-motion`, el indicador del segmentado y de las pestañas salta sin animar.
- **Etiquetas largas en español** en segmentado y pestañas: se truncan con «…» sin romper la fila.

---

### Task 1: Tokens de control y relleno de piezas dentro de grupos

**Files:**
- Modify: `frontend/src/styles/tokens.css` (`--radius-control`; `--color-bg-settings-input`, `--color-border-settings-input` en oscuro y claro)
- Modify: `frontend/src/renderer/styles.css` (regla nueva para piezas dentro de grupos en claro)
- Test: `frontend/src/renderer/design/foundation-tokens.test.ts`

**Interfaces:**
- Produces: `--radius-control: 10px`; `--color-bg-settings-input: var(--piece)`; `--color-border-settings-input: transparent`; en claro, dentro de `.settings-grouped-rows, .list-surface`, `--piece: var(--segmented)` (#ececee) para que las piezas se vean sobre el grupo blanco.

- [ ] **Step 1: Test** `describe("foundation tokens: controls")` con: `dark["--radius-control"] === "10px"`; `dark["--color-bg-settings-input"] === "var(--piece)"`; `dark["--color-border-settings-input"] === "transparent"`; y `stylesCss` contiene una regla `:root[data-theme="light"] :is(.settings-grouped-rows, .list-surface)` con `--piece: var(--segmented)`.
- [ ] **Step 2:** `npx vitest run src/renderer/design/foundation-tokens.test.ts` → FAIL.
- [ ] **Step 3:** Cambiar los tokens y añadir la regla.
- [ ] **Step 4:** Mismo comando → PASS; `npx vitest run` completo en verde.
- [ ] **Step 5:** Commit `feat(design): control radius and borderless settings inputs`.

### Task 2: Botón

**Files:**
- Modify: `frontend/src/renderer/components/ui/button.tsx` (`buttonVariants`, `GHOST_PILL_CLASS`)
- Modify: `frontend/src/renderer/styles.css` (retirar `button-raised` y sus reglas `html[data-new-desktop-ui] .button-raised…`, o dejarla como alias de `piece` si hay usos fuera de `ui/*`)
- Test: `frontend/src/renderer/components/ui/button.test.tsx` (crear si no existe)

**Interfaces:**
- Produces: variantes `primary`, `accent`, `secondary`, `outline`, `ghost`, `quiet`, `destructive`, `destructive-ghost`, `link` (mismos nombres); tamaño nuevo `lg`. `secondary` y `outline` = relleno `--piece`, sin borde, hover `color-mix(in srgb, var(--piece) 80%, var(--foreground) 6%)`. `ghost`/`quiet` = pastilla `--list-row-hover` al hover, `--list-row-active` en `aria-pressed`/`aria-expanded`. Base: `rounded-(--radius-control)`, sin clase `border`, `active:scale-[0.98] motion-reduce:active:scale-100`.

- [ ] **Step 1: Tests** (`render(<Button variant=… size=…/>)` y `toHaveClass`/`not.toHaveClass`): ninguna variante lleva `border` ni `shadow-*`; `size="default"` → `h-9`; `size="lg"` → `h-10`; `size="sm"` → `h-8`; `size="xs"` → `h-7`; `size="icon"` → `size-9`; base con `rounded-(--radius-control)` y `active:scale-[0.98]`.
- [ ] **Step 2:** Ejecutar → FAIL.
- [ ] **Step 3:** Cambiar `buttonVariants`; buscar `button-raised` fuera de `ui/*` (`rg -l button-raised frontend/src`) y sustituirlo por la variante `secondary` o retirar la clase.
- [ ] **Step 4:** Tests del fichero y suite completa en verde; `npm run typecheck` limpio.
- [ ] **Step 5:** Commit `feat(design): borderless buttons on the control scale`.

### Task 3: Campo, checkbox e interruptor

**Files:**
- Modify: `frontend/src/renderer/components/ui/input.tsx`, `checkbox.tsx`, `switch.tsx`
- Test: `frontend/src/renderer/components/ui/field-controls.test.tsx` (crear)

**Interfaces:**
- Produces: `Input` = `h-9 rounded-(--radius-control) bg-(--piece) border-0`, foco `focus-visible:ring-2 focus-visible:ring-ring/45`. `Checkbox` = `size-[18px] rounded-[6px] border-0 bg-foreground/10 hover:bg-foreground/20`, marcado `bg-foreground text-background` (RapidAuth). `Switch` sin borde: pista `bg-foreground/15`, marcado `bg-foreground`, botón `bg-background`; tamaño actual.

- [ ] **Step 1: Tests:** cada control renderizado no tiene `border`/`border-border*`/`shadow-*` en su raíz; `Input` tiene `h-9` y `focus-visible:ring-2`; `Checkbox` tiene `size-[18px]` y `rounded-[6px]`; con `disabled` los tres tienen `disabled:opacity-50`.
- [ ] **Step 2:** FAIL. **Step 3:** Implementar. **Step 4:** Verde + typecheck.
- [ ] **Step 5:** Commit `feat(design): borderless input, checkbox and switch`.

### Task 4: Superficies flotantes (menús, select, popover)

**Files:**
- Modify: `frontend/src/renderer/components/ui/dropdown-menu.tsx`, `context-menu.tsx`, `select.tsx`, `popover.tsx`, `option-menu.tsx`, `hover-card.tsx`, `components/diffs/review-menu-styles.ts`, `components/ui/menu-styles.ts`, `components/settings/SettingsMenuTrigger.tsx`
- Modify: `frontend/src/renderer/styles.css` (bloque `html[data-new-desktop-ui]` de `--radius-overlay-row`/`--radius-overlay` y `.settings-menu-surface`)
- Test: `frontend/src/renderer/components/ui/floating-surfaces.test.tsx` (crear) y `foundation-tokens.test.ts`

**Interfaces:**
- Produces: superficie flotante = `bg-(--flyout) rounded-(--radius-group) p-1.5`, sin borde ni sombra; fila = `h-9 rounded-(--radius-row) px-3 gap-3`, resaltado `bg-(--flyout-accent)`; hueco entre filas `gap-0.5`. `--radius-overlay-row: var(--radius-row)` y `--radius-overlay: calc(var(--radius-row) + var(--list-inset))`. Trigger de select/opción = botón `secondary` (Task 2), `h-9`.

- [ ] **Step 1: Tests:** abrir (`defaultOpen`) `DropdownMenu`, `Select`, `Popover`; su contenido no tiene `border`/`shadow-*` y sí `rounded-(--radius-group)`; un item tiene `rounded-(--radius-row)`; `foundation-tokens` comprueba los dos tokens de overlay.
- [ ] **Step 2:** FAIL. **Step 3:** Implementar; separadores solo entre grupos con el color al 50 % (Global Constraints).
- [ ] **Step 4:** Verde + typecheck.
- [ ] **Step 5:** Commit `feat(design): borderless floating menus on the symmetric scale`.

### Task 5: Diálogo y hoja lateral

**Files:**
- Modify: `frontend/src/renderer/components/ui/dialog.tsx` (contenido, cabecera y pie del diálogo de ajustes, l.~58, ~121-132), `sheet.tsx`
- Test: `frontend/src/renderer/components/ui/overlays.test.tsx` (crear)

**Interfaces:**
- Produces: diálogo = `bg-(--flyout) rounded-(--radius-panel) p-5`, sin sombra; cabecera y pie sin `border-b`/`border-t` (separa el espacio). Hoja = flotante a 12px del borde de la ventana (`inset-y-3 right-3`), `rounded-(--radius-panel)`, sin `border-l`, `bg-(--flyout)`.

- [ ] **Step 1: Tests:** `Dialog` y `Sheet` abiertos: el contenido no tiene `border*`/`shadow-*`, sí `rounded-(--radius-panel)`; la cabecera/pie del diálogo de ajustes no tienen `border-b`/`border-t`; la hoja derecha tiene `right-3`.
- [ ] **Step 2–4:** FAIL → implementar → verde + typecheck.
- [ ] **Step 5:** Commit `feat(design): borderless dialog and floating sheet`.

### Task 6: Tooltip, insignia y aviso de actualizaciones

**Files:**
- Modify: `frontend/src/renderer/components/ui/tooltip.tsx`, `badge.tsx`, `frontend/src/renderer/components/HarnessUpdateNotice.tsx` (variante `card` l.~460 y lista l.~425)
- Test: `tooltip`/`badge` en `overlays.test.tsx`; `HarnessUpdateNotice.test.tsx` si existe

**Interfaces:**
- Produces: tooltip invertido como RapidAuth: `bg-foreground text-background rounded-md`, flecha del mismo color, sin sombra. Insignias sin borde: `outline` → `bg-foreground/8`; `success`/`warning` → `bg-success/12 text-success` / `bg-warning/12 text-warning`. Aviso `card`: `bg-(--flyout) rounded-(--radius-group)` sin borde ni sombra; su lista sin `divide-y`/`border-y`, filas con hueco.

- [ ] **Step 1: Tests:** tooltip abierto con `bg-foreground`; ninguna variante de `Badge` lleva `border-*` de color; el aviso `card` no tiene `border`/`shadow-*`.
- [ ] **Step 2–4:** FAIL → implementar → verde + typecheck.
- [ ] **Step 5:** Commit `feat(design): inverted tooltip, borderless badges and update notice`.

### Task 7: Selector segmentado nuevo y pestañas

**Files:**
- Create: `frontend/src/renderer/components/ui/segmented.tsx`
- Modify: `frontend/src/renderer/components/ui/tabs.tsx`; usos de `settings-segment` (`rg -l settings-segment frontend/src`, 3 ficheros) y `HARNESS_TABS_CLASS`/`HARNESS_TAB_CLASS` en `settings/harness/harness-ui.tsx`
- Modify: `frontend/src/renderer/styles.css` (retirar `@utility settings-segment` y `settings-segment-item`)
- Test: `frontend/src/renderer/components/ui/segmented.test.tsx` (crear)

**Interfaces:**
- Produces: `Segmented<T extends string>({ value: T; onValueChange(value: T): void; options: ReadonlyArray<{ value: T; label: string; icon?: ReactNode; disabled?: boolean }>; "aria-label": string; className?: string })`, sobre `@radix-ui/react-radio-group` (ya en uso). Raíz `rounded-[14px] bg-(--segmented) p-1`; opción `h-10 rounded-[10px] px-3 text-sm` truncada; indicador `motion.span` con `layoutId` (único por instancia, `useId()`) `bg-(--segmented-active)`, transición `{ type: "spring", duration: 0.45, bounce: 0.15 }`, y sin animación si `useReducedMotion()`. `Tabs` (`TabsList`/`TabsTrigger`) toma el mismo aspecto (pista `--segmented`, activo `--segmented-active`, indicador con `layoutId`); las pestañas de Agentes dejan la línea inferior y usan este aspecto.

- [ ] **Step 1: Tests:** renderiza las opciones como `radio`; al hacer clic llama `onValueChange` con el valor; la opción activa tiene `aria-checked="true"` y contiene el indicador; opción `disabled` no llama al callback; con `useReducedMotion` simulado a `true` el indicador no recibe transición (`transition` con `duration: 0`); etiqueta larga tiene `truncate`.
- [ ] **Step 2:** FAIL. **Step 3:** Implementar `Segmented`, adaptar `Tabs`, sustituir los 3 usos de `settings-segment` y las pestañas de Agentes; retirar las utilidades viejas.
- [ ] **Step 4:** Verde + typecheck.
- [ ] **Step 5:** Commit `feat(design): animated segmented control and tabs`.

### Task 8: Revisión en la app (puerta del paso 2)

- [ ] El orquestador arranca la app aislada (`DELEGIENT_DATA_DIR=~/.delegient/dev/run-delegient/data`, puerto 3500, `--remote-debugging-port=9333`), recorre con Playwright Inicio, Ajustes (General, Agentes con sus pestañas, Atajos), ⌘K, un menú, un diálogo y una hoja, en claro y oscuro; comprueba los cinco puntos de Review Focus; sin pulsar acciones que inicien sesión o muten datos; apaga la app.
- [ ] `DESIGN.md`: actualizar las reglas de botones, campos, menús, diálogos, tooltips y segmentado.
- [ ] La persona revisa en su ventana; ajustes que pida → commits en la misma rama.
