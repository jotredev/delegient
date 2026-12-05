# Imagen visual de Delegient — Paso 1: fundamentos. Plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Cambiar la base visual de toda la app de escritorio al lenguaje de RapidAuth (un solo tema, superficies y colores, tipografía y escala, radios, sin sombras), para que la persona lo valide en `npm run dev` antes del paso 2.

**Architecture:** Todo se hace en la capa de tokens y en el tema, sin tocar pantallas: `frontend/src/styles/tokens.css` recibe los valores de RapidAuth y mantiene los nombres heredados como alias (puente); `frontend/src/renderer/styles.css` (`@theme inline`) expone los tokens nuevos a Tailwind; el tema de color queda fijo en «Delegient» y se quita su selector.

**Tech Stack:** Electron + React 19, Tailwind v4.3 (`@tailwindcss/vite`), shadcn/ui, Vitest (`npx vitest run --config vite.renderer.config.ts`), `tsgo` (`npm run typecheck`).

**Spec:** `docs/superpowers/specs/2026-11-30-imagen-visual-rapidauth-design.md`

## Global Constraints

- Fuente de valores: `~/Desktop/rapidauth-v2/app/globals.css` (copiados abajo, no hace falta abrirlo).
- Sin bordes de caja, sombras, relieves ni degradados; solo separadores finos (`--border`).
- Geist y Geist Mono en **todas** las plataformas (incluido macOS), pesos **400 y 500**: `semibold` y `bold` valen 500.
- Escala: contenido 16 px, controles 14 px, secundario 13 px, mínimo 12 px, títulos 24–30 px.
- Radio base `0.5rem`; paneles `18px`. Transición por defecto `120ms`.
- Tema por defecto: Sistema (ya lo es: `readStoredThemePreference()` devuelve `"system"`; no romperlo).
- Un solo estilo de color en el escritorio. El catálogo `packages/shared/theme/palettes.ts` **no se borra** (lo usa el móvil).
- No se cambia funcionalidad ni pantallas concretas en este paso.
- Los colores de estado de las sesiones (`--color-status-*`) y los de marca del logo no se tocan en este paso.
- Commits sin atribución a IA; mensajes en inglés con `Refs #8`.

## Review Focus

- **Una persona con un estilo de color guardado** (p. ej. `ao.theme-style = "dracula"` en localStorage) abre la app: debe ver el tema Delegient, sin parpadeo del estilo antiguo al arrancar.
- **Tema claro y oscuro y cambio en vivo** (Sistema → claro → oscuro): todas las superficies cambian; ninguna queda con un color del tema anterior.
- **macOS:** la interfaz se ve en Geist, no en SF Pro.
- **Texto que no cabe** con la nueva escala en barra lateral, pestañas del inspector y tarjetas del tablero: no debe superponerse ni romper el layout (puede truncarse con «…»).
- **Menús, tooltips y diálogos** sin sombra siguen distinguiéndose del fondo por tono (`--flyout` frente al panel).

---

### Task 1: Un solo tema de color en el escritorio

**Files:**
- Modify: `frontend/src/renderer/lib/theme.ts` (`readStoredThemeStyle`, `applyDocumentThemeStyle`, `previewDocumentThemeStyle`)
- Modify: `frontend/src/renderer/components/settings/GeneralSettingsSection.tsx` (fila de estilo de color, ~l.357-445: `COLOR_THEME_OPTIONS`, `renderColorTheme`, el control con `onHighlight`)
- Modify: `frontend/src/renderer/components/CommandPalette.tsx` (comandos y vista previa de estilos, ~l.53 y ~l.750-760)
- Test: `frontend/src/renderer/lib/theme.test.ts` (crear si no existe), tests existentes de `GeneralSettingsSection` y `CommandPalette`

**Interfaces:**
- Produces: `readStoredThemeStyle(): ThemeStyle` siempre devuelve `DEFAULT_THEME_STYLE` en el escritorio; `applyDocumentThemeStyle(style)` siempre deja el documento sin `data-style-theme`; `previewDocumentThemeStyle(...)` no cambia nada. Las firmas no cambian (otros llamadores siguen compilando).

- [ ] **Step 1: Tests que fallan** en `theme.test.ts`:
  - `it("ignores a stored color style and uses Delegient")`: con `localStorage.setItem("ao.theme-style", "dracula")`, `expect(readStoredThemeStyle()).toBe(DEFAULT_THEME_STYLE)`.
  - `it("never sets data-style-theme")`: tras `applyDocumentThemeStyle("dracula")`, `expect(document.documentElement.dataset.styleTheme).toBeUndefined()`.
  - `it("keeps the theme preference default at system")`: sin nada guardado, `expect(readStoredThemePreference()).toBe("system")`.
  - En el test de `GeneralSettingsSection`: no existe el control de estilo de color (busca por su etiqueta actual, p. ej. `queryByText("Color theme")` o la clave i18n que use) → `toBeNull()`.
  - En el test de `CommandPalette`: no hay comandos de estilo de color (los ids/labels de `THEMES`, p. ej. "Dracula") → `queryByText("Dracula")` es `null`.
- [ ] **Step 2:** `npx vitest run --config vite.renderer.config.ts src/renderer/lib/theme.test.ts src/renderer/components/settings/GeneralSettingsSection src/renderer/components/CommandPalette` → FALLAN.
- [ ] **Step 3:** Implementar en los tres ficheros (quitar el selector y los comandos; `previewDocumentThemeStyle` pasa a no hacer nada). Borrar imports que queden sin uso. Actualizar los tests existentes que probaban el selector o la vista previa (se eliminan, porque la función ya no existe).
- [ ] **Step 4:** Mismo comando → PASAN. `npm run typecheck` sin errores.
- [ ] **Step 5:** Commit `feat(theme): use a single Delegient color theme on desktop` con `Refs #8`.

### Task 2: Superficies y colores de RapidAuth, con puente de alias

**Files:**
- Modify: `frontend/src/styles/tokens.css` — bloque oscuro (`:root, :root.dark, .dark`, l.16+) y bloque claro (`:root[data-theme="light"]`, l.714+), y las elevaciones (`--elevation-*`, l.629-636 y l.849-856)
- Modify: `frontend/src/renderer/styles.css` — `@theme inline` (l.63+)
- Test: `frontend/src/renderer/design/foundation-tokens.test.ts` (crear)

**Interfaces:**
- Produces (tokens nuevos en `tokens.css`, ambos temas): `--frame`, `--piece`, `--flyout`, `--flyout-accent`, `--tooltip`, `--tooltip-foreground`, `--segmented`, `--segmented-active`, `--row-hover`, `--link`, `--success`, `--warning`, `--data-teal`, `--data-orange`, `--data-violet`, `--sidebar*` (los 8 de shadcn).
- Produces (Tailwind, en `@theme inline`): `--color-frame`, `--color-piece`, `--color-flyout`, `--color-flyout-accent`, `--color-tooltip`, `--color-tooltip-foreground`, `--color-segmented`, `--color-segmented-active`, `--color-row-hover`, `--color-link`, `--color-data-teal`, `--color-data-orange`, `--color-data-violet` → clases `bg-frame`, `bg-piece`, `bg-flyout`, `bg-segmented`, `bg-row-hover`, `text-link`… que usarán los pasos 2-4.

**Valores (copiar tal cual):**

| Token | Oscuro (`:root`) | Claro (`[data-theme="light"]`) |
| --- | --- | --- |
| `--background` / `--frame` | `#0d0d0e` | `#ececec` |
| `--foreground` | `#f2f2f3` | `#232325` |
| `--card` / `--sidebar` | `#18191c` | `#f6f6f6` |
| `--popover` / `--flyout` | `#222327` | `#ffffff` |
| `--flyout-accent` | `#2d2e33` | `#f0f0f1` |
| `--muted` | `#222327` | `#efefef` |
| `--muted-foreground` | `#8b8c92` | `#8e8e93` |
| `--accent` / `--sidebar-accent` / `--piece` / `--segmented-active` | `#2a2b30` | `#ffffff` |
| `--segmented` | `#1f2024` | `#ececee` |
| `--row-hover` | `#202124` | `#ffffff` |
| `--primary` | `hsl(0 0% 88%)` | `hsl(240 5.9% 10%)` |
| `--primary-foreground` | `hsl(0 0% 6%)` | `hsl(0 0% 98%)` |
| `--secondary` | `hsl(0 0% 13%)` | `hsl(240 4.8% 95.9%)` |
| `--secondary-foreground` / `--accent-foreground` | `hsl(0 0% 88%)` | `hsl(240 3.7% 15.9%)` |
| `--border` / `--input` / `--sidebar-border` | `#34353a` | `#dcdcde` |
| `--ring` / `--link` / `--sidebar-ring` | `hsl(246 70% 74%)` | `hsl(243 75.4% 58.6%)` |
| `--destructive` | `#f07a7a` | `#d14b4b` |
| `--destructive-foreground` | `#09090b` | `#ffffff` |
| `--success` | `#5fd08f` | `#2e9e57` |
| `--warning` | `hsl(38 80% 62%)` | `hsl(32 85% 38%)` |
| `--tooltip` / `--tooltip-foreground` | `#f2f2f3` / `#18191c` | `#232325` / `#f6f6f6` |
| `--data-teal` / `--data-orange` / `--data-violet` | `#1fb37f` / `#e0652f` / `#9085e9` | `#199e70` / `#eb6834` / `#6250d6` |
| `--sidebar-primary` / `-foreground` | `hsl(0 0% 88%)` / `hsl(0 0% 6%)` | `hsl(240 5.9% 10%)` / `hsl(0 0% 98%)` |

**Puente (alias heredados, ambos temas):** `--color-bg-primary: var(--frame)`, `--color-bg-secondary: var(--card)`, `--color-bg-sidebar: var(--sidebar)`, `--color-bg-tertiary: var(--muted)`, `--color-bg-elevated: var(--flyout)`, `--color-bg-topbar: var(--frame)`, `--color-bg-topbar-raised: var(--card)`, `--color-interactive-hover: var(--row-hover)`, `--color-interactive-active: var(--piece)`, `--color-text-primary: var(--foreground)`, `--color-text-muted: var(--muted-foreground)`, `--color-text-markdown-link: var(--link)`, `--color-border: var(--border)`, `--color-border-strong: var(--border)`. El resto de alias heredados apuntan al equivalente más cercano de la tabla. `--elevation-sm|md|lg|xl: none` en ambos temas.

- [ ] **Step 1: Test que falla** `foundation-tokens.test.ts`: lee `tokens.css` y `renderer/styles.css` con `readFileSync` y extrae declaraciones por bloque (función auxiliar `declarations(css, selector): Record<string,string>` en el propio test). Casos:
  - `it("uses RapidAuth surfaces in dark")`: en `:root` → `--frame` `#0d0d0e`, `--card` `#18191c`, `--flyout` `#222327`, `--piece` `#2a2b30`, `--segmented` `#1f2024`, `--row-hover` `#202124`, `--border` `#34353a`.
  - `it("uses RapidAuth surfaces in light")`: en `:root[data-theme="light"]` → `--frame` `#ececec`, `--card` `#f6f6f6`, `--flyout` `#ffffff`, `--segmented` `#ececee`, `--border` `#dcdcde`.
  - `it("bridges legacy names to the new surfaces")`: `--color-bg-primary` es `var(--frame)` y `--color-interactive-hover` es `var(--row-hover)` en ambos bloques.
  - `it("has no shadows")`: `--elevation-sm|md|lg|xl` valen `none` en ambos bloques.
  - `it("exposes the new surfaces to Tailwind")`: `styles.css` contiene `--color-frame: var(--frame)`, `--color-piece: var(--piece)`, `--color-flyout: var(--flyout)`, `--color-segmented: var(--segmented)`, `--color-row-hover: var(--row-hover)`.
- [ ] **Step 2:** `npx vitest run --config vite.renderer.config.ts src/renderer/design/foundation-tokens.test.ts` → FALLA.
- [ ] **Step 3:** Aplicar valores, puente y `@theme inline` según las tablas.
- [ ] **Step 4:** El test PASA; `npm run typecheck` sin errores; `npx vitest run --config vite.renderer.config.ts src/renderer/lib/theme-tokens.test.ts src/renderer/components/WindowTitlebar.test.tsx src/renderer/components/chat/comment-design.test.tsx` (leen `tokens.css`): pasan o se actualizan los valores esperados.
- [ ] **Step 5:** Commit `feat(design): RapidAuth surfaces and colors behind the legacy token names` con `Refs #8`.

### Task 3: Tipografía, escala, radios y transición

**Files:**
- Modify: `frontend/src/styles/tokens.css` — escala `--font-size-*` (l.188-201, `--font-size-command-input` l.454, `--font-size-settings-title` l.517), pesos (l.203-204), `--radius` (l.48), `--radius-panel` (l.280), y quitar el bloque de fuentes de macOS `:root[data-ao-platform="darwin"]` (l.705-710)
- Modify: `frontend/src/renderer/styles.css` — `@theme inline`: `--text-base`, pesos `--font-weight-*`, `--default-transition-duration`
- Test: `frontend/src/renderer/design/foundation-tokens.test.ts` (ampliar)

**Interfaces:**
- Produces: `--font-size-body: 16px` (nuevo, contenido) y la clase Tailwind `text-base` = 16 px, que usará el paso 7 para el chat.

**Escala (px):** `nano`, `xs`, `2xs`, `caption` → **12**; `sm-md`, `sm`, `md-sm` → **13**; `base`, `md` → **14**; `brand` 16; `subtitle` 18; `heading-sm` 20; `heading` 24; `heading-lg` 26; `settings-title` 30; `command-input` 16; nuevo `body` 16. Tailwind: `--text-xs: var(--font-size-sm)` (13), `--text-sm: var(--font-size-md)` (14), `--text-base: var(--font-size-body)` (16). Pesos: `--font-weight-medium: 500`, `--font-weight-semibold: 500`, `--font-weight-bold: 500`, `--font-weight-light: 400`. `--radius: 0.5rem`; `--radius-panel: 18px`. `--default-transition-duration: 120ms`.

- [ ] **Step 1: Tests que fallan** (en el mismo fichero):
  - `it("never goes below 12px")`: todas las `--font-size-*` de `:root` en px son `>= 12`.
  - `it("uses the agreed scale")`: `--font-size-sm` `13px`, `--font-size-md` `14px`, `--font-size-body` `16px`, `--font-size-heading` `24px`, `--font-size-settings-title` `30px`.
  - `it("maps Tailwind base to 16px body text")`: `styles.css` contiene `--text-base: var(--font-size-body)`.
  - `it("loads only weights 400 and 500")`: `--font-weight-semibold` y `--font-weight-bold` valen `500`.
  - `it("uses Geist on every platform")`: no existe el selector `:root[data-ao-platform="darwin"]` con `--font-family-base`.
  - `it("uses RapidAuth radii and transition")`: `--radius` `0.5rem`, `--radius-panel` `18px`; `styles.css` contiene `--default-transition-duration: 120ms`.
- [ ] **Step 2:** Ejecutar el fichero → FALLAN los nuevos casos.
- [ ] **Step 3:** Aplicar la escala, pesos, radios, transición y quitar el bloque de macOS.
- [ ] **Step 4:** El fichero PASA; `npm run typecheck`; **suite completa** `npx vitest run --config vite.renderer.config.ts` (primer plano): los tests que fijaban tamaños, pesos o fuentes concretas se actualizan a la nueva escala; ningún fallo de lógica.
- [ ] **Step 5:** Commit `feat(design): Geist everywhere, 400/500 weights and a larger type scale` con `Refs #8`.

### Task 4: Revisión en la app con la persona (puerta del paso 1)

- [ ] **Step 1:** El orquestador arranca la app desde un worktree o el checkout de la rama (`cd frontend && npm run dev`) solo si la persona lo pide; si no, le pasa el comando.
- [ ] **Step 2:** La persona revisa, en claro, oscuro y Sistema: superficies, letra, menús sin sombra y los puntos de Review Focus. Se anotan los ajustes pedidos.
- [ ] **Step 3:** Ajustes pedidos → nuevos commits en la rama; el paso 2 no empieza hasta la aprobación.

---

## Pasos siguientes (esqueleto; cada uno se detalla en su propio plan tras aprobar el anterior)

2. **Componentes base** (`components/ui/*`): botón, campo, menú (`bg-flyout`, `bg-flyout-accent`), diálogo, hoja lateral, tooltip (`bg-tooltip`), pestañas y **`Segmented`** nuevo; sin bordes ni sombras; microinteracciones con Motion.
3. **Layout y marco:** marco `bg-frame`, barra superior fina con migas, `Panel` (radio 18, padding 20, 12 px entre paneles) y `PageHeader`.
4. **Barra lateral:** filas, selección (`bg-piece`), hover (`bg-row-hover`), subelementos con guía.
5. **Inicio.**
6. **Carga** con GSAP (añadir `gsap`): telón con el robot por piezas desde `DelegientLogo.tsx`; versión con movimiento reducido.
7. **Sesión:** chat a `text-base` (16 px), terminal y código a 14 px monoespaciado, inspector.
8. **Tablero.** 9. **Ajustes.** 10. **Onboarding y diálogos.**
11. **`DESIGN.md`** reescrito, capturas claro/oscuro en `docs/images/ui/`, y borrado de los alias del puente que ya nadie use.
