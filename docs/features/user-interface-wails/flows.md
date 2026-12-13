---
title: "Feature user-interface-wails: flujos de usuario"
owner: TBD
sources:
  - frontend/src/App.svelte
  - frontend/src/style.css
  - app.go
  - internal/orchestrator/orchestrator.go
  - internal/renamer/renamer.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Flujos de usuario

Los cinco flujos que recorren la interfaz de extremo a extremo. En todos ellos la
interfaz **no** habla con la base de datos ni con el sistema de archivos: todo pasa por el
puente de Wails (`frontend/wailsjs/`), y el contrato de los métodos está en el
[contrato de la API](../../api/wails-bindings.md).

Los estados que aparecen en cada flujo están en [states.md](states.md) y los datos que se
cruzan, en [data.md](data.md).

## Flujo 1 — Elegir carpeta y arrancar el escaneo

El usuario elige la carpeta de ROMs y arranca el motor. Si esa carpeta ya tuvo un escaneo,
la interfaz pregunta si se continúa o si se empieza de cero.

```mermaid
sequenceDiagram
    actor U as Usuario
    participant UI as App.svelte
    participant W as Puente de Wails
    participant A as App (Go)
    participant DB as SQLite
    participant O as Orquestador
    participant R as Runtime de Wails

    U->>UI: Pulsa el botón de carpeta
    UI->>W: SelectDirectory()
    W->>A: SelectDirectory()
    A->>A: runtime.OpenDirectoryDialog "Seleccionar Carpeta de ROMs"
    A-->>W: ruta elegida o cadena vacía
    W-->>UI: string
    alt la ruta no está vacía
        UI->>UI: rootPath = resultado
        UI->>UI: addLog "Directorio seleccionado"
    end

    U->>UI: Pulsa START ENGINE
    alt rootPath está vacía
        UI->>UI: addLog "Error: Selecciona un directorio primero"
    else rootPath no está vacía
        UI->>W: CheckPreviousSession(rootPath)
        W->>A: CheckPreviousSession(rootPath)
        A->>DB: GetLatestSession()
        DB-->>A: sesión más reciente
        A->>DB: GetSessionProgress(sessionID)
        DB-->>A: total, done y failed
        A-->>W: SessionInfo
        W-->>UI: SessionInfo
        alt SessionInfo.found es true
            UI->>UI: sessionInfo = prev y showSessionModal = true
            U->>UI: Elige Reanudar, Reiniciar, Nuevo escaneo o Cancelar
            UI->>UI: launchScraping(forceRestart) si no cancela
        else SessionInfo.found es false
            UI->>UI: launchScraping(false)
        end
        UI->>W: StartScraping(rootPath, forceRestart)
        W->>A: StartScraping(rootPath, forceRestart)
        A->>DB: UpdateSessionStatus "completed" si forceRestart
        A->>A: Monta los scrapers activos y el orquestador
        A->>O: orch.Start(rootPath) con la callback que emite progress
        O-->>A: Progress
        A->>R: runtime.EventsEmit "progress"
        R-->>UI: Progress
    end
```

Puntos clave:

- El botón de carpeta está **deshabilitado mientras hay un escaneo en curso**
  (`frontend/src/App.svelte:336`).
- `CheckPreviousSession` solo encuentra sesión previa si la **última sesión de la base de
  datos** tiene la misma ruta que la elegida (`app.go:124-128`).
- `launchScraping` limpia siempre la tabla de coincidencias antes de empezar
  (`frontend/src/App.svelte:159`) y se niega a arrancar dos veces (`frontend/src/App.svelte:156`).
- Los tres estados finales (`completed`, `stopped` y `error`) liberan la interfaz por el
  mismo camino: `isScraping` vuelve a `false` y el botón `START ENGINE` aparece otra vez
  (`frontend/src/App.svelte:84-86`, `:343`).
- Con `forceRestart = true` el backend marca la sesión anterior como `completed`
  (`app.go:178-181`) y el orquestador crea una sesión nueva.
- Si `StartScraping` falla, el backend devuelve el error (por ejemplo, "no hay ningun
  proveedor de scraping activo"), la promesa se rechaza y la interfaz lo registra y libera
  `isScraping` (`frontend/src/App.svelte:154-158`). Los errores posibles están en el
  [catálogo de errores](../../operations/errors.md).

## Flujo 2 — Pausar, reanudar y detener

El control del escaneo en curso, disponible sin cerrar la ventana y sin bloquearse por la
capa de estado.

```mermaid
sequenceDiagram
    actor U as Usuario
    participant UI as App.svelte
    participant W as Puente de Wails
    participant A as App (Go)
    participant O as Orquestador
    participant R as Runtime de Wails

    U->>UI: Pulsa Pause
    UI->>UI: addLog "Proceso pausado"
    UI->>W: PauseScraping()
    W->>A: PauseScraping()
    A->>O: orch.Pause()
    O->>R: evento progress con status "paused"
    R-->>UI: Progress
    UI->>UI: progress = data

    U->>UI: Pulsa Resume
    UI->>UI: addLog "Proceso reanudado"
    UI->>W: ResumeScraping()
    W->>A: ResumeScraping()
    A->>O: orch.Resume()
    O->>R: evento progress con status "running"
    R-->>UI: Progress

    U->>UI: Pulsa Stop
    UI->>UI: addLog "Proceso detenido"
    UI->>W: StopScraping()
    W->>A: StopScraping()
    A->>O: orch.Stop()
    O->>O: cancela el contexto y reanuda a los workers en pausa
    O->>R: evento progress con status "running"
    O->>R: evento progress con status "stopped"
    R-->>UI: Progress
    UI->>UI: isScraping = false
```

Puntos clave:

- Los tres botones están en la tarjeta "Session control" y se eligen según
  `progress.status` (`frontend/src/App.svelte:334-355`).
- `Pause`, `Resume` y `Stop` **no se esperan**: la interfaz escribe en la consola
  antes de que el backend conteste (`frontend/src/App.svelte:230-232`).
- La capa `ENGINE ACTIVE` no bloquea estos botones: la tarjeta se eleva a `z-index: 1001`
  (`frontend/src/App.svelte:318`) por encima de la capa (`frontend/src/style.css:478`).
- `Stop` cancela el contexto del orquestador y reanuda a los workers que estaban en pausa
  para que salgan (`internal/orchestrator/orchestrator.go:664-672`); por eso se ve un
  evento `running` antes del `stopped`.
- El orquestador solo emite `paused` si estaba en ejecución, y solo `running` si estaba
  pausado (`internal/orchestrator/orchestrator.go:766`, `:778`).

## Flujo 3 — Revisar la tabla y renombrar lo seleccionado

Las coincidencias llegan en vivo por el evento `progress`; el usuario marca las que quiere
y pide el renombrado.

```mermaid
sequenceDiagram
    actor U as Usuario
    participant UI as App.svelte
    participant W as Puente de Wails
    participant A as App (Go)
    participant DB as SQLite
    participant F as Sistema de archivos
    participant R as Runtime de Wails

    R-->>UI: evento progress con proposed_name
    UI->>UI: Inserta la fila {id, original, proposed, selected: true}
    U->>UI: Marca o desmarca filas de la tabla
    U->>UI: Pulsa RENAME SELECTED
    UI->>UI: selectedIds = filas con selected
    alt no hay filas seleccionadas
        UI->>UI: addLog "No hay archivos seleccionados para renombrar"
    else hay filas seleccionadas
        UI->>W: ApplyRenaming(selectedIds)
        W->>A: ApplyRenaming(ids)
        loop por cada id solicitado
            A->>DB: GetFileByID(id)
            A->>DB: GetSessionByID(file.SessionID)
            A->>F: renamer.RenameFileWithResult(rootPath, file)
            A->>DB: UpdateFilePaths y UpdateFileMetadata
        end
        A-->>W: lista de ErrorResult
        W-->>UI: lista de ErrorResult
        UI->>UI: Marca cada fila como renamed o error
        UI->>UI: addLog "Renombrado de N archivos exitoso"
    end
```

Puntos clave:

- Cada evento con `proposed_name` **antepone** una fila y recorta la lista a 50
  (`frontend/src/App.svelte:64-66`).
- La casilla de cabecera marca o desmarca todas las filas (`frontend/src/App.svelte:409`,
  `toggleAll` en `frontend/src/App.svelte:234-236`).
- `ApplyRenaming` es **bloqueante**: el backend renombra los ficheros uno a uno y devuelve
  la lista de fallos (`app.go:341-458`). La interfaz no muestra qué fila se está
  renombrando.
- El backend se salta los ficheros ya renombrados (`app.go:367-371`) y convierte en fallo
  los que no están en estado `found` o `error` (`app.go:373-382`).
- Los contenedores ya renombrados por otro miembro del mismo archivo comprimido no se
  renombran dos veces (`app.go:403-412`).
- Tras el renombrado, las rutas y el estado `renamed` se guardan en la base de datos
  (`app.go:460-470`).

## Flujo 4 — Cambiar las credenciales en Ajustes

La pestaña `SETTINGS` edita las credenciales de los proveedores y las claves de
configuración. El catálogo completo de claves está en
[Configuración](../../operations/config.md).

```mermaid
sequenceDiagram
    actor U as Usuario
    participant UI as App.svelte
    participant W as Puente de Wails
    participant A as App (Go)
    participant DB as SQLite

    UI->>W: GetAPICredentials "screenscraper"
    W->>A: GetAPICredentials(provider)
    A->>DB: GetCredentials(provider)
    DB-->>A: fila con la contraseña cifrada
    A->>A: Descifra la contraseña y la clave de API
    A-->>W: db.APICredentials
    W-->>UI: db.APICredentials
    UI->>UI: Rellena los campos del proveedor
    Note over UI: la URL base no tiene campo visible:<br/>se guarda en una variable aparte
    UI->>W: GetConfigValue "naming_template", "{Name} ({Region})"
    W->>A: GetConfigValue(key, defaultValue)
    A->>DB: GetConfigWithError(key, defaultValue)
    DB-->>A: valor o vacío
    A-->>UI: valor o valor por defecto

    U->>UI: Edita credenciales, plantilla, workers, tasa, intentos y cuotas
    U->>UI: Pulsa SYNC CHANGES
    UI->>W: SaveAPICredentials "screenscraper", user, pass, "", baseURL, hash, name, active
    W->>A: SaveAPICredentials(...)
    A->>DB: SaveCredentials con la contraseña cifrada
    UI->>W: SaveAPICredentials "thegamesdb", "", "", key, baseURL, hash, name, active
    W->>A: SaveAPICredentials(...)
    A->>DB: SaveCredentials con la clave de API cifrada
    UI->>W: SaveConfigValue "naming_template", valor
    W->>A: SaveConfigValue(key, value)
    A->>DB: SaveConfig
    loop cada parámetro numérico
        UI->>W: SaveConfigValue(key, valor)
        W->>A: SaveConfigValue(key, value)
        A->>DB: SaveConfig
    end
    UI->>UI: addLog "Configuración sincronizada correctamente"
```

Puntos clave:

- Al arrancar, la interfaz carga las credenciales de los dos proveedores y todas las
  claves que usa (`frontend/src/App.svelte:89-107`). Si algo falla, el `catch` exterior
  deja los valores por defecto (`frontend/src/App.svelte:121-123`).
- Las contraseñas y las claves de API se cifran **antes** de guardarse
  (`internal/db/credentials.go:25-41`); la clave de cifrado es la del
  [ADR 0001](../../adr/0001-clave-de-cifrado-en-el-codigo.md).
- `SaveCredentials` conserva la contraseña, la clave de API y la URL base si llegan vacías
  (`internal/db/credentials.go:48-50`), y la interfaz envía la URL base que leyó con las
  credenciales (`frontend/src/App.svelte:94`, `:103`, `:203-204`): guardar el resto de los
  ajustes ya no borra la URL base configurada a mano.
- Los parámetros numéricos siguen una regla propia: un campo vacío guarda el valor por
  defecto de la clave y lo avisa; un valor no entero o menor que el mínimo **no se
  guarda** y se registra el error (`frontend/src/App.svelte:184-199`).
- `GetConfigValue` no puede devolver un error: si la lectura falla devuelve el valor por
  defecto del llamador y escribe el fallo en el registro (`app.go:313-324`).
- Tras guardar, la interfaz refresca los contadores de llamadas del mes
  (`frontend/src/App.svelte:221`, `refreshAPICounts` en `frontend/src/App.svelte:227-239`).

## Flujo 5 — Reporte de errores de renombrado

Qué pasa cuando el renombrado falla: cada fila conserva su motivo y el modal resume todos
los fallos.

```mermaid
sequenceDiagram
    actor U as Usuario
    participant UI as App.svelte
    participant W as Puente de Wails
    participant A as App (Go)

    UI->>W: ApplyRenaming(selectedIds)
    W->>A: ApplyRenaming(ids)
    A-->>W: ErrorResult con file_id, filename y reason
    W-->>UI: lista de ErrorResult
    UI->>UI: operationFailed = hay algún fallo con file_id igual a 0
    UI->>UI: Agrupa los fallos por file_id y toma el primero de cada fila
    alt hay un fallo con file_id igual a 0
        UI->>UI: Todas las filas seleccionadas quedan en error
    else la fila tiene su propio fallo
        UI->>UI: La fila queda en error con su motivo
    else no hay fallos
        UI->>UI: Las filas quedan renombradas y sin marcar
    end
    alt la lista de errores no está vacía
        UI->>UI: renameErrors = errors y showRenameErrorsModal = true
        UI->>UI: addLog "Hubo N errores al renombrar"
        U->>UI: Lee el modal de errores de renombrado
        U->>UI: Pulsa Cerrar
        UI->>UI: showRenameErrorsModal = false
    end
```

Puntos clave:

- El backend devuelve **un `ErrorResult` por fallo**, cada uno con el `file_id` de la fila
  a la que pertenece (`app.go:334-338`). Un `file_id` de 0 significa que el fallo es de la
  operación, no de un fichero (`app.go:344-349`).
- La interfaz agrupa los fallos por `file_id` y **muestra el primero de cada fila**: es el
  motivo por el que ese fichero no se renombró (`frontend/src/App.svelte:257-265`).
- Un fallo de operación (`file_id == 0`) deja **todas** las filas seleccionadas en error:
  ninguna se muestra como renombrada (`frontend/src/App.svelte:273-277`).
- Una fila con error **conserva la marca**, de modo que se puede reintentar
  (`frontend/src/App.svelte:271`).
- El modal se abre solo si hubo fallos (`frontend/src/App.svelte:282-285`) y muestra el
  nombre del fichero — o `Error del sistema` cuando `file_id` es 0 — junto al motivo
  (`frontend/src/App.svelte:698-699`).
- Las causas posibles de cada fallo están en el
  [catálogo de errores](../../operations/errors.md) y en la
  [guía de fallos de renombrado](../../operations/runbooks/fallos-de-renombrado.md).

## Hallazgos

- **El renombrado no es interrumpible.** `ApplyRenaming` recorre los ids uno a uno en el
  backend (`app.go:358`) y devuelve al final. La interfaz solo puede esperar: no hay
  progreso por fila ni forma de cancelar.
- **El segundo intento de renombrado puede repetir trabajo.** El backend se salta los
  ficheros ya renombrados (`app.go:367-371`), pero la interfaz no distingue ese caso:
  `toggleAll` vuelve a marcar **todas** las filas, incluidas las ya renombradas, porque su
  casilla está deshabilitada pero el estado `selected` se sobrescribe
  (`frontend/src/App.svelte:234-236`). El registro dice entonces "Renombrado de N archivos
  exitoso" (`frontend/src/App.svelte:287`) sin que se haya renombrado nada nuevo.

## Open questions

- ¿Debe el backend informar del renombrado en curso (por ejemplo, con otro evento) para
  que la interfaz muestre el progreso fila a fila? `TBD (owner: mantenedor del repositorio)`.
- ¿Debe la interfaz pedir confirmación antes de renombrar los ficheros seleccionados?
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Interfaz de escritorio (Wails)](README.md)
- [Modelos de datos](data.md)
- [Estados de la interfaz](states.md)
- [Contrato de la API](../../api/wails-bindings.md)
- [Catálogo de errores](../../operations/errors.md)
- [Guía: fallos de renombrado](../../operations/runbooks/fallos-de-renombrado.md)
- [Orquestación del escaneo](../scraping-orchestration/README.md)
- [Gestión de las API](../api-management/README.md)
- [Operaciones sobre el sistema de archivos](../filesystem-operations/README.md)
