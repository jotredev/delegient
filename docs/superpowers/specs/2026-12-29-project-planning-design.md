# Planeación por proyecto

Diseño para aprobar. 29 de diciembre de 2026.

Lo marcado con **(IA)** lo decidí yo y se puede cambiar. Lo demás lo pidió o lo aprobó la persona.

## Qué es y por qué

Hoy, cuando surge una idea, hay que abrir un orquestador normal para pensarla. Planeación es el lugar para eso: se platica, se decide y queda guardado. Cuando algo está listo, de ahí mismo sale el issue o el orquestador, sin volver a explicar nada.

**Funciona si** se puede dejar una idea a medias, volver días después, saber en qué quedó y lanzarla sin repetir el contexto.

**Falla si** llena la barra lateral, si un chat de planeación cambia código o si una idea se pierde al cerrar su chat.

## Cómo se usa

### Entrar

![Menú del proyecto](2026-12-29-project-planning/1-entrar.png)

- En los tres puntos del proyecto, **Planeación** va debajo de «Abrir el Tablero». También está en la paleta de comandos **(IA)**.
- Debajo del proyecto siguen solo los orquestadores.
- Un «?» junto a Planeación avisa si algún chat espera respuesta. También llega la notificación habitual **(IA)**.

### El panel

![Panel de ideas](2026-12-29-project-planning/2-panel.png)

A la izquierda, una columna fija:

- **Nuevo chat**.
- **Todas las ideas**.
- **Tus chats**, con su estado y cuántas ideas tienen. Lo más reciente va arriba.
- **Cerrados**, que se pueden retomar.

A la derecha, las ideas de todos los chats. Cada tarjeta muestra estado, título, resumen y chat de origen. Si falta una respuesta, se contesta desde la tarjeta, aunque la pregunta sea de hace días. Los filtros son Todas, Por decidir, Listas y En marcha. Las hechas se ven con un botón discreto al final **(IA)**.

### Chat nuevo

![Chat nuevo](2026-12-29-project-planning/3-chat-nuevo.png)

- Al pulsar **Nuevo chat**, aparece primero en la lista y ya seleccionado. Los demás siguen abiertos.
- Toma su nombre con el primer mensaje y se puede renombrar.
- Un chat sin mensajes no se guarda **(IA)**.
- Se puede empezar desde cero, partir de un issue o adjuntar archivos.
- Donde la captura muestra el permiso del agente, dirá «Solo lectura» y no se podrá cambiar **(IA)**.

### Un chat, varias ideas

![Chat con sus ideas](2026-12-29-project-planning/4-chat.png)

- El agente separa las ideas y las guarda mientras se platica. A la derecha se ven las de ese chat.
- Pregunta de una en una lo que falta decidir.
- Se eligen una o varias ideas para lanzarlas.

### El documento

![Documento de una idea](2026-12-29-project-planning/5-documento.png)

- Cada idea es un archivo Markdown: qué es, por qué, decidido, falta decidir y cómo se sabrá que está bien.
- Se lee o se edita dentro de Delegient y conserva sus versiones.
- «Falta decidir» se arma con las preguntas pendientes de la idea. Se cambia contestándolas, quitándolas o agregando otra, no como texto **(IA)**.
- Se puede descargar, abrir en otra app, copiar o mostrar en Finder.

### Lanzar

![Orquestador con la idea](2026-12-29-project-planning/7-lanzar.png)

- **Abrir orquestador** crea uno nuevo que empieza leyendo el documento. Toma el nombre de la idea y aparece bajo el proyecto.
- **Crear issue** publica el documento como issue, sin empezar a trabajar. Antes enseña el título y el repositorio para confirmar **(IA)**.

## Reglas

### Estados de una idea

El estado se calcula a partir de lo que pasó. Si coinciden varios, gana el primero de esta lista **(IA)**:

| Estado | Cuándo |
|---|---|
| Hecha | Su trabajo ya se integró en la rama principal, su issue se cerró como completado o la persona la marcó como hecha |
| En marcha | Un orquestador la está trabajando |
| Te necesita | Tiene una pregunta hecha y sin contestar |
| Lista | Ya no falta nada por decidir y el agente la dio por completa |
| En pausa | Falta algo y no hay actividad desde hace 3 días |
| Idea | Todo lo demás |

**Cómo se sabe que el trabajo se integró (IA):**

- Si el orquestador siguió un plan, cuando se integra el PR final.
- Si no hubo plan, cuando se integraron todos los PR del orquestador y de sus workers. Un PR cerrado sin integrar no cuenta como hecho.
- Si solo hay issue, se consulta su estado al abrir Planeación y cada pocos minutos mientras esté a la vista. GitLab no distingue por qué se cerró un issue, así que cerrado cuenta como hecho.
- Se sigue comprobando aunque el orquestador ya se haya eliminado.
- «Marcar como hecha», en el menú de la tarjeta, cubre el trabajo que no dejó PR ni issue.

Una idea con issue pero sin orquestador conserva su estado y muestra el número del issue. Si el orquestador se elimina sin terminar, la idea vuelve al estado que le toque.

### Preguntas pendientes **(IA)**

- Cada pregunta se guarda con su idea, con sus opciones. Por eso sigue ahí al reiniciar o al cerrar el chat.
- Es la misma pregunta en el chat y en la tarjeta: se contesta una vez, en cualquiera de los dos.
- Al contestar desde la tarjeta, la respuesta llega al chat como mensaje. Si estaba cerrado, se retoma.
- Si aparece una pregunta nueva en una idea Lista, deja de estar Lista. Editar el texto no cambia su estado.

### Qué puede hacer el chat de planeación

- Leer el proyecto, buscar en la web, leer issues y preguntar.
- Guardar y actualizar ideas, solo por medio de Delegient.
- Con las herramientas propias del agente **no puede** cambiar archivos del proyecto ni crear ramas, lanzar workers ni crear issues, y no recibe las de controlar la computadora que da Delegient.
- El bloqueo es real, no una instrucción **(IA)**: no tiene terminal con salida a la red ni herramientas propias que escriban, y unos permisos amplios de la persona no lo abren. Delegient también rechaza esas acciones si vienen de un chat de planeación.
- **Lo que la persona tiene conectado se carga y se usa como en cualquier chat**: MCP, plugins, conectores, hooks, skills e instrucciones, con sus permisos de siempre. No se bloquean ni se filtran; si una de esas herramientas escribe o publica algo, es la herramienta de la persona y está aceptado (decidido el 30 de diciembre de 2026).
- Para las herramientas de la persona usa el permiso de sus otros chats del proyecto (`auto` si no hay uno configurado): pregunta con la tarjeta de siempre cuando ellos preguntarían.
- En Codex, un proyecto con `.codex/rules` se abre como no confiado, solo en ese caso: sus reglas sacarían comandos del sandbox. Entonces no carga su `.codex/config.toml` ni sus hooks de proyecto.
- En Codex, un inicio de sesión guardado solo en el llavero no se puede usar en Planeación, y el chat lo dice.
- La primera versión funciona con **Claude Code y Codex**, los únicos chats que hoy admiten solo lectura **(IA)**.
- No aparece en el Tablero ni en la barra lateral, y no ocupa lugar en el límite de 5 workers.

### Guardado

- Las ideas pertenecen al proyecto, no al chat. Cerrar o borrar un chat no las borra.
- Los documentos se guardan con los datos de Delegient, fuera del repositorio **(IA)**.
- Si la persona edita un documento mientras el agente escribe, no se pierde ninguna versión: el agente recibe el cambio y parte de él **(IA)**.
- Borrar una idea pide confirmación. No toca su issue ni su orquestador.

### Lanzar una o varias ideas **(IA)**

- **Varias ideas y un orquestador:** recibe todos los documentos y las trabaja como un solo issue, que crea él como siempre. Toma el nombre de la primera idea y cuántas más lleva. Ese issue queda ligado a todas.
- Si las ideas elegidas ya tienen issues distintos, pide lanzarlas por separado.
- **Varias ideas y «Crear issue»:** se crea un issue por idea.
- Si una idea ya tiene issue, el orquestador usa ese y no crea otro.
- Si la idea ya está en marcha, el botón pasa a ser «Ver orquestador».
- Una idea hecha o cuyo orquestador se eliminó se puede volver a lanzar. Guarda todos sus lanzamientos y su estado sigue al último.
- Lanzar una idea con decisiones pendientes se permite, pero avisa cuáles faltan.
- Si GitHub no confirma que creó el issue, Delegient lo dice y no lo repite solo, para no duplicarlo.

## Primera versión

**Entra:** proyectos locales, con issues de GitHub y GitLab, y textos en los diez idiomas de la app.

**Queda fuera (IA):** proyectos en la nube, compartidos o de otra computadora; el teléfono; planear por voz; etiquetas de prioridad y fechas; y un panel con las ideas de todos los proyectos.

**Añadido el 2026-12-30, a petición de la persona (#168):** las ideas se ordenan por prioridad arrastrando sus tarjetas, o con el teclado. El orden es del proyecto, lo guarda el daemon, una idea nueva entra al final y editarla o cambiar su estado no la mueve. El agente de planeación no puede cambiarlo.

## Cómo se construye

| Forma | Ventaja | Costo |
|---|---|---|
| **A. Tipo de chat propio e ideas guardadas aparte (elegida por la IA)** | Separado de orquestadores y workers; las ideas sobreviven al chat | Más trabajo inicial |
| B. Orquestador en modo planeación | Más rápido | Saldría en la barra lateral y podría lanzar workers |
| C. Artefactos del chat como ideas | Casi todo existe | La idea queda atada a su chat y sin estado |

### Lo que ya existe y se reutiliza

- El chat, su tarjeta de preguntas, el menú del proyecto y las tarjetas del Tablero.
- El lector, el editor y las versiones de Markdown de los Artefactos.
- El modo de solo lectura de los revisores, como punto de partida. Tal cual no sirve: en Claude Code impide preguntar y en Codex deja la red abierta.
- El servidor de herramientas que Delegient ya da a cada chat.
- El plan del Flujo de trabajo, para saber si una idea está en marcha o hecha.

### Lo que es nuevo

- El tipo de chat de planeación y sus instrucciones.
- El registro de ideas: título, resumen, preguntas, documento, chat de origen, issue y lanzamientos.
- Herramientas para que el agente guarde ideas, haga preguntas y lea issues. Van en el servidor de herramientas de Delegient porque así no necesita terminal ni red. Este chat no recibe las de controlar la computadora.
- Una política de solo lectura propia para planeación, en Claude Code y en Codex.
- El seguimiento de issues y PR de una idea. Hoy no se vigila si un issue se cerró, y se deja de mirar un PR cuando su sesión se elimina.
- Un contexto inicial al crear un orquestador. Hoy solo acepta el nombre.
- Crear issues desde la app. Hoy solo se puede añadir un documento a uno existente.

### Riesgos principales

La base de datos solo admite sesiones «worker» y «orquestador», y unos 20 paquetes distinguen entre las dos. Añadir el tercer tipo es la parte delicada: va primero, y sus pruebas deben confirmar que no aparece donde no debe.

El segundo es el bloqueo de escritura. La parte 2 empieza por comprobarlo con Claude Code y Codex reales. Si alguno no se puede cerrar del todo, no se ofrece y se avisa a la persona.

### Queda a criterio de quien lo construya

- La forma exacta de las tablas, las rutas y las herramientas.
- Cómo añadir el tipo de sesión sin dañar los datos existentes.
- Los detalles visuales que la maqueta no muestre, siguiendo `DESIGN.md`.

## Partes del trabajo

1. **Base:** el tipo de chat, el registro de ideas, sus preguntas y sus documentos.
2. **Agente:** instrucciones, bloqueo de escritura y herramientas.
3. **Lanzar:** orquestador con contexto, creación de issues y seguimiento hasta Hecha.
4. **Panel:** menú, columna de chats e ideas.
5. **Chat y documento:** ideas del chat, lectura, edición y descarga.
6. **Prueba completa:** de la idea al orquestador, en la app.

La 1 va primero. Las partes 2, 3, 4 y 5 dependen de ella y pueden ir a la vez. La 6 cierra. Cada parte lleva sus propias pruebas.

## Cómo se sabrá que está bien

- Se entra desde los tres puntos, y la barra lateral no muestra chats de planeación.
- Con tres chats abiertos, un cuarto aparece primero y seleccionado, sin cerrar los otros.
- De un chat salen tres ideas, cada una con su documento.
- Al reiniciar Delegient, siguen los chats, las ideas y sus estados.
- Borrar un chat conserva sus ideas.
- Si se le pide al agente cambiar un archivo, lanzar un worker o crear un issue, no puede. Se prueba con Claude Code y con Codex, también cuando la persona tiene permisos amplios en su configuración.
- Una pregunta hecha antes de reiniciar se contesta desde la tarjeta y la respuesta llega al chat.
- El archivo descargado es igual al documento que se ve.
- El orquestador lanzado conoce las decisiones sin que se le repitan.
- Lanzar una idea que ya tiene issue no crea otro.
- Al integrarse el trabajo, la idea pasa a Hecha sin que nadie la mueva, aunque su orquestador ya no exista.
