# #20 · Tipo de tarea en las tareas directas a un worker — diseño

## Intención

Cada tarea que se lanza a un worker lleva un **tipo**: Feature, Bug, Refactor, Docs, Chore o Test.

- **Para la persona:** ver de un vistazo qué clase de trabajo es cada tarea y filtrar el tablero por tipo.
- **Para el worker:** nombrar su rama, sus commits y su PR con la convención que la persona usa a mano: `fix/arreglar-login`, `fix(login): …`.

Las tareas siguen yendo directas al worker, sin abrir issues; abrir issues es cosa del orquestador (#19).

## Objetivos

- Selector de tipo en «Nueva tarea», con valor por defecto **Automático**.
- En automático, el modelo que ya nombra la tarea propone el tipo; si no puede, queda Feature.
- La rama generada por Delegient empieza por el tipo, por ejemplo `fix/arreglar-login`.
- El worker usa el tipo en sus commits y en el título de su PR.
- El tipo se guarda con la sesión y se conserva al reiniciar.
- Se ve en la tarjeta del tablero y en el tooltip de la fila del sidebar.
- El tablero filtra por tipo.
- Se puede cambiar el tipo de una tarea ya creada.
- `delegient spawn --type <tipo>` para la CLI y el orquestador.
- Todos los textos van por el sistema de traducciones, en los 10 idiomas.

## No objetivos

- Abrir issues o cambiar el flujo del orquestador (#19).
- Tipos para el orquestador, el revisor o los chats sin proyecto. Solo llevan tipo los workers.
- Renombrar una rama ya subida al remoto.
- Tipos personalizados por proyecto. La lista es fija.

## Antiobjetivos

- Romper el enlace entre una PR y su sesión. Delegient debe seguir sabiendo de qué sesión es cada PR.
- Una etiqueta en las filas del sidebar. DESIGN.md lo prohíbe para no competir con el icono de estado; la persona lo confirmó.
- Que una rama escrita a mano por la persona cambie de nombre.
- Que la tarea tarde más en arrancar por culpa del tipo.

## Decisiones de la persona

1. **Rama:** `<tipo>/<slug>`, por ejemplo `fix/arreglar-login`; no `orchestrator/...`.
2. **Tipo por defecto:** Automático, que adivina el mismo modelo que nombra la tarea. Si falla, Feature.
3. **Sidebar:** sin etiqueta. El tipo aparece solo en el tooltip de la fila.
4. **Cómo se adivina:** se amplía la llamada de nombrado existente, en lugar de usar palabras clave o una llamada aparte.

## Enfoques considerados

**Rama.** Se consideraron tres opciones; la persona eligió la A.

- **A. `fix/arreglar-login`.** Es la convención de la persona. Implica cambiar cómo Delegient nombra la rama y comprobar que sigue enlazando cada PR con su sesión.
- **B. `orchestrator/fix-arreglar-login/root`.** Más barata, pero no es la convención.
- **C. Rama sin cambios y tipo solo en commits y PR.** La rama no diría qué es.

**Tipo automático.** Se consideraron tres opciones; la persona eligió la 1.

1. **Ampliar la llamada de nombrado.** No cuesta tiempo ni dinero extra.
2. **Palabras clave.** Falla con frases normales.
3. **Llamada aparte.** Doble coste sin ganancia.

## Tipos y prefijos

| Tipo (UI) | Valor guardado | Prefijo de rama | Tipo de commit |
|---|---|---|---|
| Feature | `feat` | `feat/` | `feat(…)` |
| Bug | `fix` | `fix/` | `fix(…)` |
| Refactor | `refactor` | `refactor/` | `refactor(…)` |
| Docs | `docs` | `docs/` | `docs(…)` |
| Chore | `chore` | `chore/` | `chore(…)` |
| Test | `test` | `test/` | `test(…)` |

Automático no es un valor guardado: es la ausencia de tipo elegido mientras el modelo decide.

## Cómo funciona hoy

- Toda tarea pasa por el mismo arranque (`SpawnConfig` hacia `Manager.Spawn`): «Nueva tarea» vía `POST /api/v1/orchestrators/delegate`, `delegient spawn` y el orquestador.
- **Rama:** el daemon crea una rama temporal `orchestrator/<session-id>/root`. Si la tarea tiene prompt y no lleva rama explícita (`NameFromPrompt`), un modelo devuelve `{title, slug}` en segundo plano (`task_naming.go`). Después la rama se renombra a `orchestrator/<slug>/root` con `RenameTaskBranch`, que nunca fuerza, añade `-2`, `-3`… si el nombre está ocupado y se niega si la rama temporal ya se subió.
- **Enlace con la PR:** el observador une cada PR con la sesión por la rama **guardada** de la sesión, por coincidencia exacta o por el prefijo antes de `/root`.

## Diseño

### Datos

- La sesión gana el campo `TaskType` (`feat|fix|refactor|docs|chore|test`, vacío si no hay tipo).
  - Se guarda en SQLite con una migración nueva: columna nullable y `CHECK` de valores.
  - Se expone en las vistas de sesión de la API como `taskType`.
- `SpawnConfig` gana `TaskType`, que va vacío en automático.
- La petición de delegar (`DelegateTaskRequest`) y la de crear sesión ganan `taskType` opcional.
  - Un valor fuera de la lista se rechaza con 400.

### Tipo automático

- **Cuándo:** solo si no se eligió tipo y se nombra la tarea (`NameFromPrompt`). La llamada de nombrado pide además el tipo, con el añadido de abajo.
- **Respuesta válida:** se guarda el tipo con la sesión, en el mismo momento en que se aplica el título.
- **Respuesta inválida, error o tiempo agotado:** el tipo queda `feat`, el mismo respaldo que el nombre.
- **Tipo elegido a mano o con `--type`:** la llamada de nombrado no pide el tipo; usa el texto de hoy, sin cambios.

**Añadido al prompt interno de nombrado (pendiente de aprobación).** Solo se usa cuando el tipo es automático:

- El formato pasa a ser `{"title":"…","slug":"short-task","type":"feat"}`.
- Se añade al final:

```
For the type, pick exactly one of feat, fix, refactor, docs, chore, test: fix for a bug or broken behaviour, feat for new behaviour, refactor for restructuring without a behaviour change, docs for documentation only, chore for tooling, dependencies or maintenance, test for tests only. When unsure, use feat.
```

### Rama

- **Nombre generado:** con tipo conocido al nombrar, la rama pasa a `<tipo>/<slug>` en lugar de `orchestrator/<slug>/root`. Los nombres ocupados siguen teniendo sufijo `-2`, `-3`…
- **Instancia de desarrollo:** el espacio `dev/` que usa para no chocar con la instancia normal no se añade a estas ramas; el sufijo resuelve los choques. Decisión del constructor, marcada como mía.
- **Sin nombre del modelo:** el nombre de respaldo que ya existe se usa igual, con el prefijo del tipo.
- **Rama escrita a mano** (en «Nueva tarea» o con `--branch`): se respeta tal cual. El tipo se guarda y se muestra, pero no toca la rama.
- **Proyectos sin git** (Scratch): no hay rama; el tipo se guarda y se muestra.
- **Proyectos de varios repos** (Workspace): la misma rama `<tipo>/<slug>` en cada repo, como hoy con el nombre.
- **Enlace con la PR:** la rama guardada de la sesión es `fix/arreglar-login`, así que la coincidencia exacta sigue funcionando. Hay que comprobar con tests que el observador enlaza la PR de esa rama.
  - **Pérdida aceptada:** una segunda PR desde otra rama (`fix/arreglar-login-2`, `otra/rama`) ya no se enlaza sola, porque no puede colgar de `fix/arreglar-login/…`: Git no permite una rama y otra debajo de ella.
- **Comprobaciones obligatorias del constructor:** todo lo que hoy depende del prefijo `orchestrator/` para reconocer ramas propias debe seguir funcionando con las ramas tipadas, o justificar por qué no aplica:
  - limpieza de ramas al terminar;
  - recuperación de worktrees;
  - `requireUnusedTaskBranch`;
  - el observador;
  - la ruta `workspaceHyphenBranch`.

### Prompt del worker (pendiente de aprobación)

- **Dónde:** sección añadida al prompt de sistema de los workers de proyecto (no Scratch).
- **Tipo conocido al arrancar** (elegido a mano o `--type`), con `<type>` sustituido:

```
## Task type

- This is a `<type>` task. Use `<type>` as the conventional commit type (`<type>(scope): …`) and start the pull request title the same way.
```

- **Tipo automático:**

```
## Task type

- This task's type is the first segment of your branch name (`feat`, `fix`, `refactor`, `docs`, `chore` or `test`). Delegient may rename your branch shortly after you start, so check it with `git branch --show-current` before your first commit, then use that type as the conventional commit type (`fix(scope): …`) and start the pull request title the same way.
```

- **Sin sección:** cuando el tipo es automático pero la tarea no se nombra (rama escrita a mano, o sin prompt).

### Cambiar el tipo después

- **Desde la app:** la tarjeta del tablero gana «Cambiar tipo» en su menú, un submenú con los 6 tipos. Lo sirve `PATCH /api/v1/sessions/{id}/task-type` con `{taskType}`.
- **Rama sin subir y generada por Delegient:** se renombra a `<nuevo-tipo>/<slug>` con el mismo `RenameTaskBranch`.
- **Rama ya subida, o escrita a mano:** solo cambia el tipo guardado. La respuesta lo indica y la app muestra el aviso: «El tipo cambió; la rama se queda como está porque ya está subida».
- **Antes de que el modelo haya nombrado la tarea:** se guarda el tipo nuevo y el renombrado usa ese tipo cuando llegue.
- **El worker en marcha** no recibe aviso en su conversación. Su sección del prompt ya le dice que mire la rama; con rama subida, su commit seguirá el tipo viejo. Pérdida aceptada.

### CLI

- `delegient spawn --type <feat|fix|refactor|docs|chore|test>`. Un valor fuera de la lista da error con la lista válida.
- **Documentación (agentes; pendiente de aprobación):** se añade a `backend/internal/skillassets/using-delegient/commands/spawn.md` una fila en la tabla de flags:

| `--type string` | Task type: feat, fix, refactor, docs, chore or test. Names the generated branch (`fix/<name>`) and the commit type. Omit to let Delegient pick it from the prompt | - |

- El prompt del orquestador no cambia: si no pasa `--type`, el tipo automático lo decide.

### App

Antes de tocar la UI se lee `DESIGN.md`, y se usan los primitivos de `components/ui/*` y el menú compartido de «Nueva tarea».

- **«Nueva tarea»:** selector de tipo con el mismo primitivo que los selectores de modelo y agente: Automático, Feature, Bug, Refactor, Docs, Chore y Test. No aparece en tareas sin proyecto.
- **Tarjeta del tablero:** el tipo en texto discreto en la línea de arriba, junto al estado y el tiempo, sin color propio. La rama ya empieza por el tipo.
  - Mientras el modelo decide, no se muestra tipo.
  - Las sesiones antiguas sin tipo no muestran nada.

```
● En desarrollo · Bug · hace 3 min
Arreglar el login
fix/arreglar-login
```

- **Fila del sidebar:** sin cambios visibles. El tooltip de la fila añade el tipo.
- **Filtro del tablero:** un menú junto a los filtros actuales, con Todos (por defecto) y los 6 tipos. Las sesiones sin tipo solo aparecen en Todos. El filtro se combina con «Tu turno» y vale igual para Kanban y Lista.

## Restricciones

- Nada de atribución de IA en commits, PRs ni mensajes.
- Código, ramas y commits en inglés; todo texto visible, por i18n en los 10 idiomas.
- Ningún texto de prompt (worker, nombrado, `spawn.md`) se cambia más allá de lo aprobado aquí.
- La migración nueva se añade a `shippedMigrations`.
- golangci-lint (GOOS=linux) con 0 avisos; typecheck limpio; vitest completo en verde.

## Tests clave

- **Arranque:**
  - con tipo elegido, la rama final es `<tipo>/<slug>`;
  - en automático, el tipo del modelo se guarda y la rama lo usa;
  - con respuesta inválida queda `feat`;
  - una rama escrita a mano no cambia.
- **Observador:** enlaza la PR de `fix/arreglar-login` con su sesión.
- **Cambio de tipo:**
  - rama sin subir: se renombra;
  - rama subida: solo cambia el tipo y la respuesta lo dice;
  - antes de nombrar: el renombrado usa el tipo nuevo.
- **Prompt del worker:** las dos variantes, y ninguna sección cuando no aplica.
- **API y CLI:** un valor inválido se rechaza.
- **App:**
  - el selector manda el tipo y Automático no manda nada;
  - la tarjeta muestra el tipo;
  - el filtro filtra;
  - el tooltip del sidebar incluye el tipo.

## Decisiones mías tras la revisión del constructor

1. **`RenameTaskBranch` sí cambia.** Hoy da por hecho el sufijo `/root`. Debe aceptar un destino sin `/root` (`fix/slug`), tanto en proyectos de un repo como de varios, y comprobar los choques con el nombre completo. Entra en el alcance.
2. **«Cambiar tipo» no pierde PRs.** Solo renombra una rama que no está subida, así que no puede haber PR abierta desde ella. Los commits se mueven con la rama.
3. **Nombres únicos.** Un `fix/login` choca más que `orchestrator/<slug>/root`. La unicidad se comprueba, como hoy, contra las ramas locales y las remotas conocidas (`refs/heads` y `refs/remotes`), con sufijo `-2`, `-3`… El constructor añade un test con una rama remota conocida del mismo nombre.
4. **Comprobaciones del prefijo.** La limpieza, la recuperación y `requireUnusedTaskBranch` no dependen hoy del prefijo `orchestrator/`; el constructor lo confirma y lo deja dicho en el PR.
   - `workspaceHyphenBranch` (ramas hermanas `orchestrator/<id>-2` en proyectos de varios repos) deja de aplicar a las ramas tipadas. Es pérdida aceptada, igual que la segunda PR.
5. **Nombrado que no llega a ejecutarse** (sin hueco libre, sin runner, tiempo agotado): el tipo queda `feat` y la rama `feat/<nombre de respaldo>`.
6. **Sesiones antiguas:** quedan sin tipo (NULL).
   - «Cambiar tipo» funciona también en ellas.
   - Su rama solo se renombra si la generó Delegient y no está subida; si no, solo cambia la etiqueta.

## Lo que queda al constructor

- Nombres internos, el orden de las tareas y dónde vive cada pieza siguiendo el código existente.
- Cómo propagar `TaskType` desde la petición hasta el registro de la sesión.
- La forma exacta del aviso de rama subida, que debe usar el sistema de toasts existente.
