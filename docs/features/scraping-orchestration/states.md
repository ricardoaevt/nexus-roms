---
title: Estados de la orquestación del escaneo
owner: TBD
sources:
  - internal/orchestrator/orchestrator.go
  - internal/db/sessions.go
  - internal/db/migrations/001_initial_schema.sql
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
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
    running --> paused : Pause persiste "paused"
    paused --> running : Resume persiste "running"
    running --> completed : termina el último worker
    running --> stopped : Stop persiste "stopped"
    paused --> stopped : Stop persiste "stopped"
    running --> error : falla la carga de los pendientes
    stopped --> running : Start reanuda la sesión
    completed --> [*]
    stopped --> [*]

    note right of stopped
        "stopped" es terminal para la ejecución:
        una llamada de control posterior ya no
        cambia el estado persistido.
    end note
```

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | `running` | `Start` crea la sesión | No hay una sesión más reciente de la misma ruta, o su estado no es `running`, `paused` ni `stopped` | `internal/orchestrator/orchestrator.go:305-321` (`CreateSession`, `internal/db/sessions.go:50-57`) |
| `running` | `running` | `Start` reanuda la sesión | `latest.RootPath == rootPath` y `latest.Status` ∈ {`running`, `paused`, `stopped`} | `internal/orchestrator/orchestrator.go:311-315` |
| `running` | `paused` | El usuario pulsa **Pausar** | `isPaused` pasa de 0 a 1 (comparación atómica); el estado se persiste en la sesión de la ejecución | `internal/orchestrator/orchestrator.go:765-775` (`Pause`, `setRunStatus` en `:770`) |
| `paused` | `running` | El usuario pulsa **Reanudar** | `isPaused` pasa de 1 a 0 (comparación atómica); el estado se persiste en la sesión de la ejecución | `internal/orchestrator/orchestrator.go:777-794` (`Resume`, `setRunStatus` en `:789`) |
| `running` | `completed` | Termina el último worker | `ctx.Err() == nil`: la ejecución no fue cancelada | `internal/orchestrator/orchestrator.go:462-473` |
| `running` | `stopped` | El usuario pulsa **Detener** | `ctx.Err() != nil`: el contexto de la ejecución fue cancelado | `internal/orchestrator/orchestrator.go:796-808` (`Stop`, `setRunStatus` en `:805`), `internal/orchestrator/orchestrator.go:463-469` |
| `paused` | `stopped` | El usuario pulsa **Detener** | `ctx.Err() != nil`; `Stop` reanuda primero a los workers en pausa | `internal/orchestrator/orchestrator.go:796-808` |
| `running` | `error` | Falla la carga de los ficheros pendientes | `GetPendingFiles` devuelve error | `internal/orchestrator/orchestrator.go:419-435` |
| `running` | `completed` | El usuario elige **empezar de cero** | `forceRestart == true` y la sesión más reciente es de la misma ruta | `app.go:175-183` |
| `stopped` | `running` | El usuario reanuda el escaneo | La fila más reciente de `sessions` es de la misma ruta y su estado es `running`, `paused` o `stopped` | `internal/orchestrator/orchestrator.go:311-315` |

## Estado del fichero

```mermaid
stateDiagram-v2
    [*] --> pending : AddFile
    pending --> hashing : processFile
    hashing --> error : la huella falla
    hashing --> scraping : huellas calculadas
    scraping --> found : un proveedor responde
    scraping --> not_found : ningún proveedor conoce el juego
    scraping --> error : un proveedor falla
    found --> renamed : ApplyRenaming
    found --> error : el renombrado falla
    not_found --> hashing : la sesión se reanuda
    error --> hashing : la sesión se reanuda
    renamed --> [*]
```

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | `pending` | `AddFile` al escanear el directorio | El fichero tiene extensión de ROM y no es un romset descartado | `internal/db/sessions.go:93-108`, `internal/orchestrator/orchestrator.go:334-344` |
| `pending` | `hashing` | El worker toma el fichero de la cola | El fichero está en la selección de pendientes | `internal/orchestrator/orchestrator.go:528-529` |
| `hashing` | `error` | El cálculo de la huella falla | Error de `HashFile` o de `HashCompressedFile` | `internal/orchestrator/orchestrator.go:551-556` |
| `hashing` | `scraping` | Las tres huellas están calculadas | Sin error en el cálculo | `internal/orchestrator/orchestrator.go:558-562` |
| `scraping` | `found` | Un proveedor devuelve metadatos | `err == nil && meta != nil` en la búsqueda por hash o por nombre | `internal/orchestrator/orchestrator.go:611-614`, `internal/orchestrator/orchestrator.go:649-652` |
| `scraping` | `not_found` | Ningún proveedor conoce el juego | Se agotaron los proveedores sin fallos: todos devolvieron `(nil, nil)` | `internal/orchestrator/orchestrator.go:664-676` |
| `scraping` | `error` | Un proveedor falló y ningún otro identificó el juego | Se registró al menos un fallo permanente (401, 403, 429) y no hay metadatos | `internal/orchestrator/orchestrator.go:655-663` |
| `found` | `renamed` | El usuario renombra el fichero | El renombrado en disco tuvo éxito | `app.go:460-470` (`storeRenamedFile`) |
| `found` | `error` | El usuario renombra el fichero | El sistema operativo rechazó el renombrado | `app.go:419-422` |
| `not_found` | `hashing` | La sesión se reanuda | `status NOT IN ('found', 'renamed')` y `attempts < max_attempts` | `internal/db/sessions.go:236`, `:240-243`, `internal/orchestrator/orchestrator.go:311-315` |
| `error` | `hashing` | La sesión se reanuda | La misma guarda que en la fila anterior | `internal/db/sessions.go:236`, `:240-243` |
| `hashing`, `scraping` | *(sin cambio)* | La ejecución se para con el fichero a medias | `limiter.Wait` devuelve el error del contexto cancelado y `processFile` vuelve sin escribir otro estado | `internal/orchestrator/orchestrator.go:591-593`, `:629-631` |

## Hallazgos

### Estados inalcanzables

- **El estado `paused` ya se persiste.** *Corregido en `f2b07d4`.* Antes, `Pause()` solo
  emitía el evento `progress{status: "paused"}` y no llamaba a `UpdateSessionStatus`, así que
  la fila de `sessions` seguía en `running` y `CheckPreviousSession` informaba de `running`
  durante la pausa. Ahora la pausa persiste `paused` y la reanudación `running` en la sesión
  de la ejecución en curso (`internal/orchestrator/orchestrator.go:765-794`), y `stopped` es
  terminal: una llamada de control posterior ya no cambia el estado persistido
  (`internal/orchestrator/orchestrator.go:386-388`).
- **El comentario del esquema no lista `error`.**
  `internal/db/migrations/001_initial_schema.sql:12` documenta `'running', 'paused',
  'completed', 'stopped'`, pero el código escribe `error`
  (`internal/orchestrator/orchestrator.go:427`). El comentario está desactualizado.
- **`error` solo se alcanza por un fallo de la base de datos.** El estado `error` de la sesión
  se escribe únicamente cuando `GetPendingFiles` falla
  (`internal/orchestrator/orchestrator.go:419-435`). Un fichero que falla al calcular su
  huella (`hashing → error`) no lleva la sesión a `error`: la ejecución termina en
  `completed` (`internal/orchestrator/orchestrator.go:462-469`).

### Estados terminales que aún cambian

- **`not_found` y `error` no son terminales.** `GetPendingFiles` solo deja fuera `found` y
  `renamed` (`internal/db/sessions.go:236`), así que un fichero `not_found` o `error` vuelve a
  encolarse al reanudar la sesión, hasta `max_attempts` (`internal/db/sessions.go:240-243`).
  El mismo fichero puede recorrer `not_found → hashing → found` dentro de la misma colección.
- **`found` tampoco es terminal para el orquestador.** El renombrado fallido devuelve el
  fichero a `error` (`app.go:419-422`), y desde ahí el fichero vuelve a encolarse.
- **Los estados transitorios quedan persistidos.** `hashing` y `scraping` se escriben en la
  base de datos (`internal/orchestrator/orchestrator.go:528`, `:561`) y se quedan ahí si la
  ejecución se para en ese punto. En `GetSessionProgress`
  (`internal/db/sessions.go:294-306`) esos ficheros no cuentan ni como hechos ni como
  fallidos: el total de la sesión no cuadra con `done + failed`.

### Transiciones que el código permite y no deberían

- **El reinicio forzado compite con el fin de la ejecución anterior.**
  `StartScraping(forceRestart=true)` marca la sesión anterior como `completed`
  (`app.go:175-183`) y a la vez detiene la ejecución en curso (`app.go:162-168`), cuyo
  `workerLoop` escribe `stopped` al terminar (`internal/orchestrator/orchestrator.go:463-469`).
  Las dos escrituras compiten por la misma fila y el estado final es impredecible.
- **`Stop()` anuncia `running` antes que `stopped`.** `Stop` llama a `Resume()`
  (`internal/orchestrator/orchestrator.go:806`) y `Resume` emite
  `progress{status: "running"}` (`internal/orchestrator/orchestrator.go:790-792`). El
  frontend asigna el evento tal cual (`frontend/src/App.svelte:57-58`), así que el estado
  visible pasa por "running" entre la parada y el evento final
  (`internal/orchestrator/orchestrator.go:471-473`).
- **`Start` no levanta la bandera de pausa.** `Start`
  (`internal/orchestrator/orchestrator.go:295-361`) no pone `isPaused` a 0. Con la interfaz
  no se nota, porque cada `StartScraping` crea un orquestador nuevo (`app.go:226`), pero si
  se reutiliza la misma instancia tras una pausa, los workers nuevos se quedan esperando un
  `Resume` que no llega (`internal/orchestrator/orchestrator.go:479-511`).
- **El `WaitGroup` se reutiliza entre ejecuciones.** `o.wg` es un campo de la instancia
  (`internal/orchestrator/orchestrator.go:67`); `workerLoop` hace `wg.Add(numWorkers)`
  (`:448`) y `wg.Wait()` (`:462`). `Start` cancela la ejecución anterior sin esperarla
  (`:297-302`), así que dos ejecuciones sobre la misma instancia pueden solaparse: llamar a
  `Add` mientras hay un `Wait` en curso es un uso incorrecto de `WaitGroup` y el runtime
  puede abortar el proceso.

### Divergencias entre el progreso y los datos

- **`processed` no cuenta los ficheros que fallan al calcular la huella.** El contador se
  incrementa al identificar (`internal/orchestrator/orchestrator.go:750`) y al no encontrar el
  fichero (`:679`), pero la ruta de error de la huella (`:551-556`) vuelve sin incrementarlo.
  El porcentaje de la interfaz (`frontend/src/App.svelte:373`) queda por debajo del 100 %
  aunque la ejecución termine, y `Progress.Processed` no coincide con los contadores de
  `GetSessionProgress`.
- **Un fallo permanente del proveedor ya no se presenta como "no encontrado".** *Corregido en
  `f2b07d4`.* Antes, un 401, un 403 o un 429 se escribían solo en el registro y el fichero
  acababa en `not_found` sin `error_message`, de modo que el usuario no podía distinguir "no
  está en el proveedor" de "las credenciales son incorrectas". Ahora los fallos de los
  proveedores se recogen y, si ninguno identificó el fichero y alguno falló, el fichero
  queda en `error` con el motivo en `error_message`
  (`internal/orchestrator/orchestrator.go:605-609`, `:643-647`, `:655-663`). `not_found`
  queda para el juego que ningún proveedor conoce y para el límite mensual local
  (`internal/orchestrator/orchestrator.go:664-676`).
- **`UpdateFileMetadata` ya no borra las columnas que quien llama no ha cargado.**
  *Corregido en `e4eeb1f`.* Antes, la sentencia escribía todas las columnas de datos del
  fichero (`internal/db/sessions.go:110-131`) mientras que `GetPendingFiles` y `GetFileByID`
  solo leían unas pocas, así que un fichero re-encolado perdía sus metadatos y su nombre
  propuesto, y un renombrado, correcto o fallido, borraba las huellas y los metadatos.
  Ahora las dos consultas cargan la misma lista de columnas que `UpdateFileMetadata` escribe,
  compartida con el lector (`internal/db/sessions.go:190-217`, `:229-265`, `:272-281`), así
  que releer un fichero conserva sus huellas, sus metadatos, el nombre propuesto y el
  mensaje de error.
- **`Progress.Total` no es el total de la sesión.** Es el número de ficheros **pendientes**
  (`internal/orchestrator/orchestrator.go:348`, `:354`), no el número de ficheros de la
  sesión. En una sesión reanudada, el porcentaje de la barra de avance es relativo a lo que
  queda, no a la colección.
- **La lista de proveedores de `getAPICounts` es fija.** Lee los contadores de
  `screenscraper` y `thegamesdb` con una lista literal
  (`internal/orchestrator/orchestrator.go:269-284`), aunque los proveedores los decide la
  lista de `scrapers` (`internal/orchestrator/orchestrator.go:235`). Un proveedor que no
  esté en esa lista no aparece en el evento `progress`.
- **El contador de cuota puede quedar desfasado.** `getAPICounts` lee el JSON guardado
  (`internal/orchestrator/orchestrator.go:269-284`) sin comprobar su periodo: el valor del
  mes anterior se muestra como si fuera el actual hasta que una petición reinicia el
  contador (`internal/scraper/scraper.go:267-272`).

### Open questions

- ¿Debe el fichero que falla al calcular su huella contar en `Progress.Processed`? El fallo
  del proveedor ya lleva su motivo en `error_message`
  (`internal/orchestrator/orchestrator.go:655-663`), pero el fallo de la huella sigue sin
  incrementar el contador ni escribir el mensaje
  (`internal/orchestrator/orchestrator.go:551-556`).
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Datos](data.md)
- [Flujos](flows.md)
- [Orquestación del escaneo](README.md)
- [Catálogo de errores](../../operations/errors.md)
- [Guía de operación: cuota de proveedor agotada](../../operations/runbooks/cuota-de-proveedor-agotada.md)
