# Límite de workers en paralelo por proyecto — diseño

Issue: [jotredev/delegient#14](https://github.com/jotredev/delegient/issues/14).

## Intención

Hoy Delegient no limita nada: el orquestador lanza tantos workers como decide, y cada uno es un agente
completo que gasta cuota o dinero y carga la máquina. La persona quiere un **tope de workers a la vez
por proyecto**, que haga cumplir el daemon (no el prompt), con **cola** cuando se llega al tope y
respetando las **dependencias** entre tareas. Y quiere ver en el **Flujo de trabajo** la totalidad del
trabajo: lo que está en cola (con su motivo y lo que hará), lo que corre y lo integrado.

Éxito: con el límite en 3 y 5 tareas independientes, arrancan 3 y 2 quedan en cola, que arrancan solas
cuando se integran las primeras; una tarea dependiente no arranca hasta que se integra aquella de la que
depende; y todo eso se ve en el tablero y en el Flujo de trabajo.

## Objetivos

- Ajuste por proyecto `maxParallelWorkers`: 1, 3, 5, 10, 20 o Ilimitado. Por defecto 5.
- Cola en el daemon para lo que lanza el orquestador: por encima del límite, o con dependencias sin
  integrar, `delegient spawn` deja la tarea en espera (no la rechaza) y el daemon la arranca sola.
- El orquestador recibe un aviso claro al quedar en cola y otro cuando la tarea arranca.
- Prompt del orquestador con el límite y la regla de dependencias.
- Tablero: «N de M workers activos» y las tareas en espera con su motivo.
- Flujo de trabajo: cada tarea en cola se ve completa (motivo, agente, dependencias, instrucciones).

## No objetivos

- La sección «Choques» (#13). Cuando exista, este límite entrará allí; aquí no se toca.
- Limitar sesiones de orquestador, revisores o automatizaciones: solo cuentan workers.
- Parar o pausar workers que ya corren si se baja el límite.
- Coordinar el límite entre varios hosts o Delegient Cloud: cuenta lo que gestiona este daemon.

## Anti-objetivos

- Que el orquestador pueda saltarse el límite (por ejemplo pidiendo «arrancar igualmente»).
- Que una tarea en cola desaparezca o se pierda al reiniciar el daemon o dormir el Mac.
- Romper cómo viven hoy las sesiones de los workers (estados, tablero, seguimiento de PRs, reanudación).

## Decisiones de la persona

1. **Cuándo se libera un sitio (opción A).** Un worker ocupa su sitio desde que arranca hasta que su
   trabajo está terminado, revisado e integrado en la rama (su PR se integra). Mientras espera revisión o
   CI sigue ocupándolo; si el revisor pide correcciones, las hace sin esperar sitio.
2. **Quién respeta el límite (opción 2).** Lo que lanza el orquestador respeta siempre el límite: va a la
   cola sin excepción. Lo que lanza la persona a mano cuenta para el «N de M», pero ella decide: si el
   cupo está lleno, la app le pregunta «Poner en cola» o «Iniciar igualmente».
3. **Cómo se construye la cola (camino 1).** Una lista de espera aparte en el daemon, sin crear el worker
   hasta que hay sitio. No se añade un estado nuevo a las sesiones.
4. **Visibilidad.** En el Flujo de trabajo se ve la totalidad del trabajo: la tarea en cola con su motivo
   («sin sitio (5 de 5)» o «espera a #N»), el agente, modelo y razonamiento con que arrancará, sus
   dependencias y las instrucciones que recibirá. Al arrancar, la misma tarjeta pasa a «Trabajando».

## Enfoques considerados

| Enfoque | Qué es | Por qué sí / no |
|---|---|---|
| **1. Lista de espera aparte** (elegido) | El daemon guarda la petición de spawn y crea el worker cuando hay sitio | No toca el ciclo de vida de las sesiones; encaja con el mapa, que ya pinta «En cola» / «En espera» para nodos sin worker. El tablero necesita una lista aparte |
| 2. Worker creado «dormido» | La sesión existe desde el principio con un estado nuevo «en espera» | Se ve como cualquier worker, pero el estado nuevo afecta a tablero, avisos, seguimiento de PRs y reanudación: riesgo alto |
| 3. `spawn` que espera bloqueado | El comando del CLI no vuelve hasta que hay sitio | Descartado: deja al orquestador bloqueado sin poder hacer nada más |

## Cómo funciona hoy (lo que toca el cambio)

- Spawn: `delegient spawn` (`backend/internal/cli/spawn.go`) → `POST /api/v1/sessions`
  (`httpd/controllers/sessions.go`, `SpawnSessionRequest` en `dto.go`) → `Manager.Spawn`
  (`session_manager/manager.go`). El CLI rellena `parentSessionId` con `DELEGIENT_SESSION_ID`, así que el
  daemon sabe si quien pide es un orquestador.
- La app lanza workers a mano desde `TaskComposer.tsx` con el mismo `POST /api/v1/sessions`.
- Configuración: `ProjectConfig` (`domain/projectconfig.go`), bloque `Worker`, guardado como JSON en la
  fila del proyecto (`storage/sqlite/store/project_store.go`). UI en `ProjectSettingsForm.tsx`, pestaña
  Agentes.
- Plan: `WorkflowNode` (`domain/workflow.go`) con `SubIssueNumber` y `DependsOn`; el estado
  `integrated` sale de que el sub-PR se integró en la rama del issue (`domain/workflow_state.go`). El
  worker se enlaza al nodo por número de issue (`service/workflow/tracker.go`).
- Prompt del orquestador: `session_manager/prompt.go`, `issueFlowPrompt`. La línea de sub-issues ya dice
  «within the project's worker limit», aunque el límite no existe.
- Aviso al orquestador desde el daemon: precedente en `service/session/move.go` (`tellOrchestrator`).
- Tablero: `SessionsBoard.tsx`, cabecera con `board.header.activeWorkers`.
- Flujo de trabajo: `components/workflow/…`; la pestaña Instrucciones dice «todavía no ha empezado» si no
  hay sesión, aunque el plan ya trae el encargo por apartados (`node.brief`).

## Diseño

### Ajuste

- `ProjectConfig.MaxParallelWorkers`: valores 1, 3, 5, 10, 20 o Ilimitado; si falta, vale 5. Así los
  proyectos existentes también quedan en 5 *(decisión mía: el issue pide 5 por defecto)*. Un proyecto que
  hoy tenga más de 5 workers corriendo no pierde ninguno; solo los nuevos que pida el orquestador esperan.
- Selector en Ajustes del proyecto → Agentes → Worker, junto al agente, modelo y razonamiento. Debajo, una
  línea: «Solo cuenta el trabajo que puede ir en paralelo: una tarea que depende de otra espera a que
  esa se integre».
- La representación de Ilimitado en JSON y la validación quedan al constructor, con la condición de que
  un valor fuera de la lista se rechace.

### Qué cuenta como worker activo

Un worker del proyecto (`Kind == worker`) ocupa sitio mientras **no esté cerrado** (`IsTerminated` o estado
`terminated`) **ni integrado** (estado `merged`). Un worker pausado (hibernado, Mac dormido) conserva su
sitio. Un worker que se cierra o falla sin integrar lo libera *(decisión mía)*. Cuentan todos los workers
del proyecto, los lance quien los lance.

Un worker que nunca abre PR (una tarea directa de investigación, por ejemplo) ocupa su sitio hasta que se
cierra. En el flujo del orquestador todo worker termina en un sub-PR, así que allí no se atasca; fuera de
él, el tablero muestra quién ocupa sitio y la persona puede cerrarlo *(decisión mía, coherente con «su
sitio se libera al terminar, revisar e integrar»)*.

La comprobación de sitio y la creación (o el paso a la cola) van bajo un candado por proyecto, para que dos
spawns a la vez no ocupen el mismo hueco. Un «Iniciar igualmente» puede dejar activos por encima del
límite; la cola sigue parada hasta que los activos bajen de él *(decisión mía)*.

### Cola

- Tabla nueva en SQLite (migración) con cada petición en espera: proyecto, número de issue si lo hay,
  sesión que lo pidió, la petición de spawn completa, motivo actual y fecha. Sobrevive a reinicios.
- **Cuándo entra en cola una petición**: si la pide un orquestador (`parentSessionId` es una sesión
  `orchestrator`) o la app pidió explícitamente cola, y además:
  - no hay sitio (activos ≥ límite), motivo `capacity`; o
  - su issue es un nodo del plan con dependencias sin integrar, motivo `dependencies`.
  Si no, se lanza como hoy.
- **Enlace con el plan**: por número de issue, como ya enlaza hoy el worker con su nodo. El prompt del
  orquestador ya lanza siempre con `--issue <sub-issue>`. Un spawn sin issue, o con un issue que no está
  en el plan, solo se somete al límite, no a dependencias, y no tiene tarjeta en el Flujo de trabajo
  *(decisión mía)*.
- **Qué se resuelve al arrancar**: la petición guardada se reproduce tal cual, y lo que hoy se resuelve en
  `Manager.Spawn` (agente, modelo y razonamiento por defecto del proyecto, rama base, worktree) se resuelve
  en ese momento, no al encolar. Así una tarea dependiente parte de la rama del issue con la dependencia ya
  integrada. Mientras está en cola, la tarjeta muestra lo que usaría si arrancara ahora *(decisión mía)*.
- **Peticiones sin orquestador** (la app sin pedir cola, o el CLI en una terminal sin
  `DELEGIENT_SESSION_ID`) nunca se bloquean.
- **Orden**: por llegada dentro del proyecto. Una tarea que espera dependencias no frena a las de detrás.
- **Arranque**: el daemon reevalúa la cola cuando un worker se cierra o se integra, cuando un nodo pasa a
  `integrated`, cuando se registra el plan, cuando cambia el ajuste y al arrancar. Una comprobación
  periódica cubre cualquier evento perdido. Al haber sitio, saca la primera petición lista y llama a
  `Manager.Spawn` con la petición guardada, como si llegara en ese momento.
- **Duplicados**: pedir otra vez el mismo issue del mismo proyecto mientras está en cola devuelve la
  entrada existente *(decisión mía)*.
- **Quitar de la cola**: desde la app (tablero y Flujo de trabajo) y desde el CLI. El orquestador puede
  quitar sus propias entradas (no salta el límite, solo renuncia a una tarea). Si la quita la persona, el
  daemon avisa al orquestador que la pidió. Si el orquestador vuelve a registrar el plan sin ese nodo, la
  entrada se quita sola y sin aviso, porque fue él quien la quitó *(decisiones mías)*.
- **Si el arranque falla**, la entrada sale de la cola y se avisa al orquestador con el error, igual que un
  spawn fallido hoy *(decisión mía)*.

### Respuesta del spawn

- En cola, `POST /api/v1/sessions` responde «aceptado, en cola» con el id de la entrada, la posición, el
  motivo y «N de M». No devuelve id de sesión porque aún no existe.
- `delegient spawn` imprime para el agente, en inglés como el resto de textos para agentes:
  «Worker limit of M reached; the task is queued and starts on its own when a place frees.» o, por
  dependencias, «The task waits for #N to be merged into the issue branch; it is queued and starts on its
  own.». Sale con código 0.
- Cuando la tarea arranca, el daemon avisa al orquestador que la pidió (o, si ya no está, al orquestador
  activo más reciente del proyecto): «Queued task #N started as session <id>.», con origen Delegient. Si
  no hay ningún orquestador, la tarea arranca igual y queda en el log *(decisión mía)*.
- Si la persona quita una tarea de la cola, el aviso es: «The user removed queued task #N from the queue.
  Do not spawn it again unless the user asks.».

Los tres textos para el agente (en cola, arrancada y quitada) son propuesta y necesitan tu aprobación,
igual que el prompt.

### Lanzar a mano desde la app

- Antes de lanzar un worker de un proyecto, `TaskComposer` consulta la capacidad del proyecto (activos,
  límite y en cola). Si está lleno, muestra un diálogo con «Poner en cola» y «Iniciar igualmente».
- «Poner en cola» manda la petición pidiendo cola; «Iniciar igualmente» la manda como hoy.
- A mano no se aplican las dependencias del plan: decide la persona *(decisión mía)*.

### Prompt del orquestador

Se sustituye la línea actual de `issueFlowPrompt`:

> - Independent sub-issues run in parallel, within the project's worker limit. A dependent one waits:
>   start it only after the PR it depends on is merged into the issue branch, so it starts from that code.

por esta *(propuesta, necesita tu aprobación)*:

> - Independent sub-issues run in parallel, up to {{WORKER_LIMIT}} workers at once in this project. A
>   worker keeps its place until its sub-PR is merged into the issue branch. Spawn every sub-issue once
>   the plan is registered: past the limit, `delegient spawn` queues the task and Delegient starts it when
>   a place frees, and tells you. A dependent sub-issue also waits in the queue until the PR it depends on
>   is merged into the issue branch, so it starts from that code.

Con Ilimitado, la primera frase dice «There is no limit on workers at once in this project.». El prompt
lleva el límite vigente al crear el orquestador; si cambia después, el daemon sigue mandando.

### Tablero

- Cabecera: «N de M workers activos» (o «N workers activos» con Ilimitado).
- Sección «En espera» con cada tarea en cola: nombre o issue, motivo («sin sitio» / «espera a #N»),
  desde cuándo y «Quitar de la cola».

### Flujo de trabajo

- La tarjeta del nodo en cola muestra el motivo: «Sin sitio (5 de 5)» o «Espera a #N».
- Panel del worker en cola:
  - Resumen: motivo, posición, agente/modelo/razonamiento con que arrancará y dependencias.
  - Instrucciones: el encargo por apartados del plan (ya existe en `node.brief`) y el texto que recibirá
    al arrancar, en lugar de «todavía no ha empezado».
- Al arrancar, el nodo se enlaza a la sesión por su issue, como hoy, y sigue en la misma tarjeta.

### Textos

Todo texto visible por el sistema de traducciones, en los 10 idiomas.

## Criterios de aceptación (del issue)

- Un proyecto nuevo tiene el límite en 5; el selector ofrece 1, 3, 5, 10, 20 e Ilimitado.
- Con el límite en 3, pedir 5 tareas independientes desde el orquestador arranca 3 y deja 2 en espera,
  que arrancan solas al integrarse las primeras.
- Una tarea que depende de otra no arranca hasta que la anterior está integrada.

## Qué queda al constructor

- Esquema exacto de la tabla y del endpoint de capacidad, y los nombres de rutas y campos.
- Cómo se engancha la reevaluación a los eventos existentes y el intervalo de la comprobación periódica.
- Diseño visual del diálogo, la sección «En espera» y el motivo en la tarjeta, siguiendo `DESIGN.md`.
- Cómo se construye por adelantado el texto que recibirá el worker, usando el mismo código que al
  arrancar.
