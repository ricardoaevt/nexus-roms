---
title: Estados de la orquestación del escaneo
owner: TBD
sources:
  - internal/orchestrator/orchestrator.go
  - internal/db/sessions.go
  - internal/db/migrations/001_initial_schema.sql
  - app.go
verified: 3d3136e
status: current
---

# Estados

Esta feature es la dueña de las dos máquinas de estado del escaneo: la de la
[sesión](../../glossary.md) y la del [fichero de sesión](../../glossary.md). Los valores que
se guardan en `sessions.status` y `session_files.status` son los de estos diagramas; el
diccionario de las columnas está en [Datos](data.md).

## Estado de la sesión

```mermaid
stateDiagram-v2
    [*] --> running : Start crea la sesión
    running --> paused : Pause
    paused --> running : Resume
    running --> completed : termina el último worker
    running --> stopped : Stop cancela el contexto
    paused --> stopped : Stop cancela el contexto
    running --> error : falla la carga de los pendientes
    stopped --> running : Start reanuda la sesión
    completed --> [*]
    stopped --> [*]
```

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | `running` | `Start` crea la sesión | No hay una sesión más reciente de la misma ruta, o su estado no es `running`, `paused` ni `stopped` | `internal/orchestrator/orchestrator.go:267-278` (`CreateSession`, `internal/db/sessions.go:50-57`) |
| `running` | `running` | `Start` reanuda la sesión | `latest.RootPath == rootPath` y `latest.Status` ∈ {`running`, `paused`, `stopped`} | `internal/orchestrator/orchestrator.go:267-272` |
| `running` | `paused` | El usuario pulsa **Pausar** | `isPaused` pasa de 0 a 1 (comparación atómica) | `internal/orchestrator/orchestrator.go:640-645` |
| `paused` | `running` | El usuario pulsa **Reanudar** | `isPaused` pasa de 1 a 0 (comparación atómica) | `internal/orchestrator/orchestrator.go:648-661` |
| `running` | `completed` | Termina el último worker | `ctx.Err() == nil`: la ejecución no fue cancelada | `internal/orchestrator/orchestrator.go:358-365` |
| `running` | `stopped` | El usuario pulsa **Detener** | `ctx.Err() != nil`: el contexto de la ejecución fue cancelado | `internal/orchestrator/orchestrator.go:664-671`, `internal/orchestrator/orchestrator.go:359-362` |
| `paused` | `stopped` | El usuario pulsa **Detener** | `ctx.Err() != nil`; `Stop` reanuda primero a los workers en pausa | `internal/orchestrator/orchestrator.go:664-671` |
| `running` | `error` | Falla la carga de los ficheros pendientes | `GetPendingFiles` devuelve error | `internal/orchestrator/orchestrator.go:316-330` |
| `running` | `completed` | El usuario elige **empezar de cero** | `forceRestart == true` y la sesión más reciente es de la misma ruta | `app.go:175-183` |
| `stopped` | `running` | El usuario reanuda el escaneo | La fila más reciente de `sessions` es de la misma ruta y su estado es `running`, `paused` o `stopped` | `internal/orchestrator/orchestrator.go:267-272` |

## Estado del fichero

```mermaid
stateDiagram-v2
    [*] --> pending : AddFile
    pending --> hashing : processFile
    hashing --> error : la huella falla
    hashing --> scraping : huellas calculadas
    scraping --> found : un proveedor responde
    scraping --> not_found : ningún proveedor responde
    found --> renamed : ApplyRenaming
    found --> error : el renombrado falla
    not_found --> hashing : la sesión se reanuda
    error --> hashing : la sesión se reanuda
    renamed --> [*]
```

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | `pending` | `AddFile` al escanear el directorio | El fichero tiene extensión de ROM y no es un romset descartado | `internal/db/sessions.go:93-108`, `internal/orchestrator/orchestrator.go:291-298` |
| `pending` | `hashing` | El worker toma el fichero de la cola | El fichero está en la selección de pendientes | `internal/orchestrator/orchestrator.go:424-425` |
| `hashing` | `error` | El cálculo de la huella falla | Error de `HashFile` o de `HashCompressedFile` | `internal/orchestrator/orchestrator.go:447-451` |
| `hashing` | `scraping` | Las tres huellas están calculadas | Sin error en el cálculo | `internal/orchestrator/orchestrator.go:454-458` |
| `scraping` | `found` | Un proveedor devuelve metadatos | `err == nil && meta != nil` en la búsqueda por hash o por nombre | `internal/orchestrator/orchestrator.go:500-504`, `internal/orchestrator/orchestrator.go:534-538` |
| `scraping` | `not_found` | Ningún proveedor devuelve metadatos | Se agotaron los proveedores: todos fallaron, estaban saturados o devolvieron `(nil, nil)` | `internal/orchestrator/orchestrator.go:541-552` |
| `found` | `renamed` | El usuario renombra el fichero | El renombrado en disco tuvo éxito | `app.go:460-470` (`storeRenamedFile`) |
| `found` | `error` | El usuario renombra el fichero | El sistema operativo rechazó el renombrado | `app.go:419-422` |
| `not_found` | `hashing` | La sesión se reanuda | `status NOT IN ('found', 'renamed')` y `attempts < max_attempts` | `internal/db/sessions.go:203-207`, `internal/orchestrator/orchestrator.go:267-272` |
| `error` | `hashing` | La sesión se reanuda | La misma guarda que en la fila anterior | `internal/db/sessions.go:203-207` |
| `hashing`, `scraping` | *(sin cambio)* | La ejecución se para con el fichero a medias | `limiter.Wait` devuelve el error del contexto cancelado y `processFile` vuelve sin escribir otro estado | `internal/orchestrator/orchestrator.go:483-486`, `internal/orchestrator/orchestrator.go:519-522` |

## Hallazgos

### Estados inalcanzables

- **El estado `paused` no existe en la base de datos.** `Pause()` solo emite el evento
  `progress{status: "paused"}` (`internal/orchestrator/orchestrator.go:640-645`); no llama a
  `UpdateSessionStatus`. Los únicos que escriben un estado de sesión son `workerLoop`
  (`internal/orchestrator/orchestrator.go:269`, `:321`, `:363`) y `app.go:179`. Mientras la
  ejecución está en pausa, la fila de `sessions` sigue en `running`, de modo que
  `CheckPreviousSession` (`app.go:108-141`) informa de `running` para una sesión en pausa y la
  rama que acepta `"paused"` en `Start` (`internal/orchestrator/orchestrator.go:267`) nunca se
  cumple con datos reales.
- **El comentario del esquema no lista `error`.**
  `internal/db/migrations/001_initial_schema.sql:12` documenta `'running', 'paused',
  'completed', 'stopped'`, pero el código escribe `error`
  (`internal/orchestrator/orchestrator.go:321`). El comentario está desactualizado.
- **`error` solo se alcanza por un fallo de la base de datos.** El estado `error` de la sesión
  se escribe únicamente cuando `GetPendingFiles` falla
  (`internal/orchestrator/orchestrator.go:316-330`). Un fichero que falla al calcular su
  huella (`hashing → error`) no lleva la sesión a `error`: la ejecución termina en
  `completed` (`internal/orchestrator/orchestrator.go:358-362`).

### Estados terminales que aún cambian

- **`not_found` y `error` no son terminales.** `GetPendingFiles` solo deja fuera `found` y
  `renamed` (`internal/db/sessions.go:205`), así que un fichero `not_found` o `error` vuelve a
  encolarse al reanudar la sesión, hasta `max_attempts` (`internal/db/sessions.go:203-207`).
  El mismo fichero puede recorrer `not_found → hashing → found` dentro de la misma colección.
- **`found` tampoco es terminal para el orquestador.** El renombrado fallido devuelve el
  fichero a `error` (`app.go:419-422`), y desde ahí el fichero vuelve a encolarse.
- **Los estados transitorios quedan persistidos.** `hashing` y `scraping` se escriben en la
  base de datos (`internal/orchestrator/orchestrator.go:424`, `:457`) y se quedan ahí si la
  ejecución se para en ese punto. En `GetSessionProgress`
  (`internal/db/sessions.go:259-271`) esos ficheros no cuentan ni como hechos ni como
  fallidos: el total de la sesión no cuadra con `done + failed`.

### Transiciones que el código permite y no deberían

- **El reinicio forzado compite con el fin de la ejecución anterior.**
  `StartScraping(forceRestart=true)` marca la sesión anterior como `completed`
  (`app.go:175-183`) y a la vez detiene la ejecución en curso (`app.go:162-168`), cuyo
  `workerLoop` escribe `stopped` al terminar (`internal/orchestrator/orchestrator.go:358-363`).
  Las dos escrituras compiten por la misma fila y el estado final es impredecible.
- **`Stop()` anuncia `running` antes que `stopped`.** `Stop` llama a `Resume()`
  (`internal/orchestrator/orchestrator.go:670`) y `Resume` emite
  `progress{status: "running"}` (`internal/orchestrator/orchestrator.go:658-660`). El
  frontend asigna el evento tal cual (`frontend/src/App.svelte:53-54`), así que el estado
  visible pasa por "running" entre la parada y el evento final
  (`internal/orchestrator/orchestrator.go:367-369`).
- **`Start` no levanta la bandera de pausa.** `Start`
  (`internal/orchestrator/orchestrator.go:251-313`) no pone `isPaused` a 0. Con la interfaz
  no se nota, porque cada `StartScraping` crea un orquestador nuevo (`app.go:226`), pero si
  se reutiliza la misma instancia tras una pausa, los workers nuevos se quedan esperando un
  `Resume` que no llega (`internal/orchestrator/orchestrator.go:379-400`).
- **El `WaitGroup` se reutiliza entre ejecuciones.** `o.wg` es un campo de la instancia
  (`internal/orchestrator/orchestrator.go:61`); `workerLoop` hace `wg.Add(numWorkers)`
  (`:344`) y `wg.Wait()` (`:358`). `Start` cancela la ejecución anterior sin esperarla
  (`:253-258`), así que dos ejecuciones sobre la misma instancia pueden solaparse: llamar a
  `Add` mientras hay un `Wait` en curso es un uso incorrecto de `WaitGroup` y el runtime
  puede abortar el proceso.

### Divergencias entre el progreso y los datos

- **`processed` no cuenta los ficheros que fallan al calcular la huella.** El contador se
  incrementa al identificar (`internal/orchestrator/orchestrator.go:625`) y al no encontrar el
  fichero (`:554`), pero la ruta de error de la huella (`:447-451`) vuelve sin incrementarlo.
  El porcentaje de la interfaz (`frontend/src/App.svelte:362`) queda por debajo del 100 %
  aunque la ejecución termine, y `Progress.Processed` no coincide con los contadores de
  `GetSessionProgress`.
- **Un fallo permanente del proveedor se presenta como "no encontrado".** Si un proveedor
  responde con un error permanente (401, 403 o 429), el orquestador lo escribe en el registro y
  sigue (`internal/orchestrator/orchestrator.go:496-498`), y el fichero acaba en `not_found`
  sin `error_message` (`:541-552`: el mensaje solo se escribe cuando algún proveedor estaba
  saturado). El usuario no puede distinguir "no está en el proveedor" de "las credenciales
  son incorrectas".
- **`UpdateFileMetadata` borra las columnas que quien llama no ha cargado.** La sentencia
  escribe todas las columnas de datos del fichero (`internal/db/sessions.go:110-131`), pero
  ni `GetPendingFiles` (`internal/db/sessions.go:203-204`) ni `GetFileByID`
  (`internal/db/sessions.go:237-241`) leen las huellas ni los metadatos, así que las
  columnas no cargadas se guardan como `NULL`:
  - Un fichero re-encolado pierde `name_metadata`, `region_metadata`, `year_metadata`,
    `company_metadata` y `new_name` (`internal/orchestrator/orchestrator.go:424-425`): el
    renombrado posterior falla con `el archivo no tiene un nuevo nombre validado`
    (`internal/renamer/renamer.go:180`).
  - Un renombrado, correcto o fallido, borra las huellas y los metadatos del fichero, porque
    `ApplyRenaming` carga la fila con `GetFileByID` (`app.go:359`) y la guarda con
    `UpdateFileMetadata` (`app.go:421`, `app.go:467`). Solo sobreviven `new_name`, el estado
    y el mensaje de error.
- **`Progress.Total` no es el total de la sesión.** Es el número de ficheros **pendientes**
  (`internal/orchestrator/orchestrator.go:304`, `:310`), no el número de ficheros de la
  sesión. En una sesión reanudada, el porcentaje de la barra de avance es relativo a lo que
  queda, no a la colección.
- **La lista de proveedores de `getAPICounts` es fija.** Lee los contadores de
  `screenscraper` y `thegamesdb` con una lista literal
  (`internal/orchestrator/orchestrator.go:227-229`), aunque los proveedores los decide la
  lista de `scrapers` (`internal/orchestrator/orchestrator.go:215`). Un proveedor que no
  esté en esa lista no aparece en el evento `progress`.
- **El contador de cuota puede quedar desfasado.** `getAPICounts` lee el JSON guardado
  (`internal/orchestrator/orchestrator.go:225-243`) sin comprobar su periodo: el valor del
  mes anterior se muestra como si fuera el actual hasta que una petición reinicia el
  contador (`internal/scraper/scraper.go:267-272`).

### Open questions

- ¿Debe la pausa reflejarse en `sessions.status`? Hoy la fila sigue en `running` y la
  interfaz no puede distinguir una ejecución en pausa de una en marcha.
  `TBD (owner: mantenedor del repositorio)`.
- ¿Debe el fichero que falla al calcular su huella contar en `Progress.Processed` y llevar
  `error_message` siempre, también cuando el fallo es del proveedor y no de la cuota?
  `TBD (owner: mantenedor del repositorio)`.
- ¿Debe `GetPendingFiles` leer las columnas de metadatos para no perder el nombre propuesto
  de los ficheros con `error`? `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Datos](data.md)
- [Flujos](flows.md)
- [Orquestación del escaneo](README.md)
- [Catálogo de errores](../../operations/errors.md)
- [Guía de operación: cuota de proveedor agotada](../../operations/runbooks/cuota-de-proveedor-agotada.md)
