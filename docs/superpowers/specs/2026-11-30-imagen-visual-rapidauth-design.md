# Nueva imagen visual de Delegient con la guía de RapidAuth — diseño

Issue: [jotredev/delegient#8](https://github.com/jotredev/delegient/issues/8).

## Intención

Delegient todavía se ve como Agent Orchestrator renombrado. La persona quiere que se sienta **suyo**:
la misma familia visual que sus otros productos, RapidAuth y Forge614 (que está adoptando la misma guía
en la rama `feature/rapidauth-visual-redesign`), con componentes personalizados y animados y una
pantalla de carga cuidada. También nota que la app **arranca con letra demasiado pequeña**.

Éxito: al abrir Delegient se reconoce el lenguaje de RapidAuth, se lee con comodidad y cada cambio se
ha visto y aprobado en la app real antes de seguir.

## Objetivos

- Adoptar el lenguaje visual de RapidAuth como base de toda la app de escritorio.
- Subir la escala de letra.
- Componentes base personalizados, con microinteracciones.
- Nueva pantalla de carga (telón) con el logo del robot director.
- Reescribir `DESIGN.md` para que describa el lenguaje nuevo.

## No objetivos

- Cambiar funcionalidad o flujos: solo imagen y movimiento.
- Cambiar la librería de iconos: se quedan **Myna UI** (`@mynaui/icons-react`, con Lucide de respaldo),
  centralizados en `frontend/src/renderer/components/app-icons.tsx`. La persona hará su propia librería
  de iconos y se cambiará más adelante desde ese archivo.
- La app móvil (`packages/mobile`): fuera de este issue.
- Icono de la app y logo: ya hechos en #1.
- Un paquete de diseño compartido entre RapidAuth, Forge614 y Delegient: más adelante, cuando el
  estilo esté asentado en los tres.

## Anti-objetivos (lo que lo haría un fracaso aunque funcione)

- Aspecto de «dashboard típico de IA»: filas de cifras, anillos, tarjetas con degradado, sombras.
- Morado como color de interfaz. La interfaz es negro y grises; el color solo dice estados (y la marca,
  en el logo).
- Cambios grandes sin que la persona los haya visto en la app: cada paso se valida antes de seguir.
- Romper la legibilidad del contenido denso (terminal, diffs, código) por agrandar todo sin criterio.

## Fuente de la guía (repo `~/Desktop/rapidauth-v2`)

- `docs/en/18-ui-style-guide.md` y `docs/es/18-guia-de-estilos-ui.md`, con capturas en `docs/images/ui/`.
- `app/globals.css`: tokens en claro y oscuro.
- ADR 0016 «Visual language without borders or shadows» y ADR 0019 «Dashboard layout made of panels».
- `docs/en/17-components.md`: componentes y variantes.
- Para la carga: el diseño previo de Delegient de la persona,
  `~/Desktop/delegient/docs/superpowers/specs/2026-11-21-primer-arranque-diseno-visual.md`
  (sección «La carga») y su maqueta `docs/superpowers/mockups/2026-11-22-carga-barra-etapas/`.

## Decisiones tomadas por la persona

1. **Base visual: RapidAuth** (opción A). Superficies y tokens de RapidAuth: marco (`--frame`), panel
   (`--sidebar` / `--card`), pieza sobre panel (`--piece`), menú flotante (`--flyout`, `--flyout-accent`),
   segmentado (`--segmented`, `--segmented-active`), hover de fila (`--row-hover`), y los semánticos
   (`--foreground`, `--muted-foreground`, `--ring`, `--link`, `--success`, `--warning`, `--destructive`).
   Sin bordes de caja, sombras, relieves ni degradados; solo separadores finos. Paneles con 12 px entre
   ellos, radio 18 px y 20 px de padding por defecto. **Geist y Geist Mono, pesos 400 y 500** (semibold y
   bold se mapean a 500). **Tema Sistema por defecto.** Transición por defecto 120 ms.
2. **Escala de letra:**

   | Uso | Tamaño |
   | --- | --- |
   | Texto principal: mensajes del chat, descripciones, contenido | 16 px |
   | Controles: botones, menús, barra lateral, pestañas | 15 px (subido de 14 por la persona el 2026-12-01) |
   | Texto secundario: metadatos, fechas, estados | 13 px |
   | Mínimo absoluto | 12 px |
   | Títulos de pantalla | 24–30 px |

3. **Animación, cada librería con su contrato:**
   - **Motion** (`motion`, ya instalado, MIT) para **componentes**: microinteracciones de hover y
     pulsación, muelles, cambios de forma y tamaño (`layout`), entradas y salidas (`AnimatePresence`),
     gestos. Referencia de sensación: las microinteracciones de bencho.dev (pestañas que se estiran,
     islas que cambian de forma, números que ruedan).
   - **GSAP** (licencia propia gratuita de GSAP; ya lo usan RapidAuth y Forge614) para **secuencias
     coreografiadas**: la carga, el onboarding y las transiciones grandes entre pantallas.
4. **Iconos:** se quedan los actuales (ver No objetivos).
5. **Carga:** la carga de «telón» del diseño previo de Delegient, adaptada al **robot director**:
   telón invertido a pantalla completa; arriba el logo y «Delegient» con la versión; en el centro la
   barra de etapas reales («Servicio local», «Agentes de programación», «Tu configuración») con brillo
   mientras corre cada una, pastilla de porcentaje y estado de error en ámbar con «Reintentar»; abajo a
   la izquierda el contador mecánico grande; al terminar, la barra se funde y el telón se abre en dos
   mitades. El progreso sale de lo que de verdad arranca, no de un tiempo fijo. En lugar de «tejer» la
   «D» (que ya no es el logo), el robot director se arma por partes con las etapas (por ejemplo: casco
   → visor y ojos → batuta → los tres agentes); el detalle exacto se valida en el paso de la carga.
6. **Un solo tema de color: Delegient.** En el escritorio se quita el selector de estilos de color
   (Orchestrate, Vercel, GitHub, Catppuccin, Tokyo Night, Dracula, Nord, Gruvbox, Rosé Pine…): solo
   quedan claro, oscuro y Sistema. El catálogo de `packages/shared/theme/palettes.ts` se mantiene para la
   app móvil (fuera de este issue) hasta que se revise allí; el escritorio deja de leerlo para sus
   superficies.
7. **Forma de trabajo: paso a paso.** Cada paso se implementa, lo revisa el orquestador, la persona lo
   ve en la app real (`npm run dev`) y lo aprueba o pide ajustes antes de pasar al siguiente.

## Decisiones del orquestador (revisables por la persona)

- **Tokens heredados: puente, no renombrado masivo.** En el paso 1 los nombres de `tokens.css` que usan
  las pantallas se mantienen como alias de los valores nuevos, para que el paso sea pequeño y revisable.
  Cada paso siguiente migra sus pantallas a los nombres nuevos, y en el paso 11 se borran los alias que
  ya nadie use.
- **Superficies densas** (terminal, diffs, bloques de código, tablero, chat): sin sombras ni bordes de
  caja, pero con los **separadores finos** que la guía permite entre filas, hunks y tarjetas, y con un
  padding menor que el de los paneles (8–12 px) donde el contenido lo pida. Los paneles de 20 px son el
  valor por defecto, no una obligación para el contenido denso.
- **Letra monoespaciada** de terminal, diffs y código: **14 px** (hoy 13). Los anchos por defecto de la
  barra lateral, el inspector y las columnas del tablero se pueden ajustar para que quepa la nueva escala
  sin cortar textos; los anchos que la persona haya cambiado a mano se respetan.
- **Colores de estado de las sesiones:** se conservan los cuatro estados (trabajando, necesita atención,
  en revisión, listo) con un color propio cada uno, ajustados para cumplir contraste AA en claro y
  oscuro. `--success`, `--warning` y `--destructive` de RapidAuth se usan para resultados y errores, no
  para sustituir esos estados.
- **Movimiento reducido:** como en la guía de RapidAuth, se respeta `prefers-reduced-motion`: Motion y
  GSAP acortan o eliminan desplazamientos, y la carga muestra una versión sin telón (progreso simple con
  las mismas etapas).
- **Logo del robot por partes:** el logo ya es un SVG de piezas separadas
  (`frontend/src/renderer/components/DelegientLogo.tsx`: casco con visor, auricular, ojos, mano, batuta y
  tres puntos de agentes), así que se puede animar pieza a pieza sin trabajo de arte nuevo.
- **GSAP:** se añade como dependencia del frontend. Su licencia estándar gratuita permite usarlo en esta
  app (la única restricción es no usarlo en herramientas que compitan con el constructor visual de
  Webflow, que no es el caso).
- **Capturas:** durante los pasos, la persona valida en `npm run dev`; las capturas de referencia en claro
  y oscuro se hacen al final (paso 11), en `docs/images/ui/`.
- **Tests:** se actualizan los tests que comprueban clases o estilos cambiados; cada paso termina con
  typecheck y la suite del frontend en verde.

## Enfoques considerados

| Enfoque | Qué es | Pros | Contras | Elegido |
| --- | --- | --- | --- | --- |
| 1. Tokens primero, luego pantalla a pantalla | Sustituir los valores de `frontend/src/styles/tokens.css` por los de la guía, quitar bordes y sombras de `components/ui/*`, después retoques por pantalla y añadir las piezas de RapidAuth que falten | Resultados visibles pronto, bajo riesgo, revisable por pasos | Durante un tiempo conviven pantallas pulidas y pantallas solo retocadas por tokens | **Sí** |
| 2. Rehacer marco y pantallas con los componentes de RapidAuth | Portar `DashboardShell`, paneles, migas y cabeceras y reconstruir cada pantalla encima | Lo más fiel a RapidAuth | Mucho más trabajo y riesgo; Delegient tiene pantallas (chat, terminal, tablero, inspector) que RapidAuth no tiene | No |
| 3. Paquete de diseño compartido entre los tres productos | Extraer tokens y componentes a un paquete común | Una sola fuente para toda la familia | Proyecto aparte que toca tres repos | No, más adelante |

## Estado actual relevante

- Tailwind **v4.3** con `@tailwindcss/vite`, `tw-animate-css` y **shadcn/ui** (41 componentes en
  `frontend/src/renderer/components/ui/`), igual que RapidAuth. Geist y Geist Mono ya se cargan con
  `@fontsource-variable`.
- Tokens en `frontend/src/styles/tokens.css` (~43 KB, heredado de Agent Orchestrator) con un puente
  `@theme` hacia Tailwind; escala de letra actual de 8 a 14 px en la interfaz (base 13 px).
- Tema: `nativeTheme.themeSource` en `frontend/src/main.ts` ya admite «system».
- Catálogo de estilos de color compartido con el móvil en `packages/shared/theme/palettes.ts`
  (Orchestrate por defecto, Vercel, GitHub, One, Catppuccin, Tokyo Night, Dracula, Nord, Gruvbox,
  Rosé Pine…).
- Carga actual: `frontend/src/renderer/components/DaemonStartupLoader.tsx` (logo con «respiración» CSS).
- `DESIGN.md` todavía se titula «Design system — Agent Orchestrator» y describe ese lenguaje.

## Pasos (cada uno se valida en la app antes del siguiente)

1. **Fundamentos:** tokens de superficie y semánticos en claro y oscuro, escala de letra, pesos 400/500,
   radios, transición por defecto y tema Sistema por defecto. Toda la app cambia de base.
2. **Componentes base** (`components/ui/*`): botón, campo, menú flotante, diálogo, hoja lateral,
   tooltip, pestañas y **segmentado** (nuevo, al estilo de RapidAuth), sin bordes ni sombras, con sus
   microinteracciones en Motion.
3. **Layout y marco:** marco de la ventana, barra superior fina, paneles y cabecera de página.
4. **Barra lateral:** sesiones, proyectos, filas, selección, hover y subelementos.
5. **Pantalla de inicio.**
6. **Carga** (GSAP, telón con el robot director).
7. **Sesión:** chat, terminal, inspector y pestañas.
8. **Tablero** (kanban de sesiones).
9. **Ajustes.**
10. **Onboarding y diálogos** restantes.
11. **`DESIGN.md`** reescrito sobre el lenguaje final, con capturas en claro y oscuro (se va
    completando en cada paso y se cierra aquí).

Cada paso deja la app funcionando y los tests en verde. El contenido denso (terminal, diffs, bloques
de código) conserva su propia escala monoespaciada legible aunque suba el resto.

## Lo que queda a criterio del constructor

- La equivalencia exacta entre los tokens heredados de `tokens.css` y los de RapidAuth, conservando
  los colores de estado operativo de las sesiones (trabajando, necesita atención, en revisión, listo) y
  los colores de marca del logo (cian `#3fd8f2`, ámbar `#ffb02e`, magenta `#ff4fb3`).
- Curvas y duraciones concretas de cada microinteracción, dentro del contrato de Motion y GSAP.
- Cómo se reparte cada paso entre workers.
