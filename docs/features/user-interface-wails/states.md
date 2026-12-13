---
title: "Feature user-interface-wails: estados de la interfaz"
owner: TBD
sources:
  - frontend/src/App.svelte
  - frontend/src/style.css
  - app.go
  - internal/orchestrator/orchestrator.go
verified: 3d3136e
status: current
---

# Estados de la interfaz

Este documento describe el **ciclo de vida de la interfaz**: los estados que la propia
interfaz usa para decidir qué muestra y qué habilita.

No se duplica aquí el estado de una [sesión](../../glossary.md) ni el de un
[fichero de sesión](../../glossary.md): esos los mantiene el backend y pertenecen a las
features [scraping-orchestration](../scraping-orchestration/README.md) y
[filesystem-operations](../filesystem-operations/README.md). La interfaz solo los **lee**:
`CheckPreviousSession` devuelve el estado de la sesión anterior
(`frontend/src/App.svelte:134`) y el evento `progress` devuelve el estado de la ejecución en
curso.

## De dónde sale el estado

La interfaz tiene **dos** fuentes de estado, y no siempre coinciden:

| Variable | Qué representa | Se actualiza en |
|---|---|---|
| `progress.status` | El estado de la ejecución, tal como lo publica el orquestador | El evento `progress` (`frontend/src/App.svelte:54`) |
| `isScraping` | La bandera propia de la interfaz: "hay un escaneo en curso" | `launchScraping` la pone a `true` (`frontend/src/App.svelte:146`); los eventos `completed` y `stopped` la ponen a `false` (`frontend/src/App.svelte:72`, `:76`) |

Los valores de `progress.status` que la interfaz reconoce son `idle` (solo el valor
inicial, `frontend/src/App.svelte:19`), `running`, `paused`, `completed`, `stopped` y
`error`. El modelo completo está en [data.md](data.md).

## Ciclo de vida del escaneo en la interfaz

```mermaid
stateDiagram-v2
    state "idle" as idle
    state "modal de sesión previa" as modal_sesion
    state "escaneando" as escaneando
    state "pausado" as pausado
    state "finalizado" as finalizado
    state "fallido" as fallido

    [*] --> idle
    idle --> modal_sesion : start() [CheckPreviousSession(rootPath).found == true]
    modal_sesion --> escaneando : launchScraping(false) - Reanudar
    modal_sesion --> escaneando : launchScraping(true) - Reiniciar o Nuevo escaneo
    modal_sesion --> idle : Cancelar [showSessionModal = false]
    idle --> escaneando : launchScraping(false) [rootPath != "" && isScraping == false]
    escaneando --> pausado : evento progress [status == "paused"]
    pausado --> escaneando : evento progress [status == "running"]
    escaneando --> finalizado : evento progress [status == "completed" o "stopped"]
    escaneando --> fallido : evento progress [status == "error"]
    finalizado --> escaneando : start() [rootPath != ""]
    fallido --> escaneando : start() [isScraping == false]

    note right of fallido
        Sin salida desde la interfaz:
        con status "error" no se renderiza
        el botón START ENGINE y isScraping
        sigue a true.
    end note
```

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | `idle` | Montaje del componente: `progress` nace con `status: 'idle'` | — | `frontend/src/App.svelte:19` |
| `idle` | `modal_sesion` | El usuario pulsa `START ENGINE` y hay una sesión anterior **para esa ruta** | `CheckPreviousSession(rootPath).found == true` | `frontend/src/App.svelte:134-139` |
| `modal_sesion` | `escaneando` | El usuario pulsa `Reanudar` | `sessionInfo.status != "completed"` | `frontend/src/App.svelte:663`, `frontend/src/App.svelte:144-158` |
| `modal_sesion` | `escaneando` | El usuario pulsa `Reiniciar` (sesión incompleta) o `Nuevo escaneo` (sesión completa) | `forceRestart == true` | `frontend/src/App.svelte:647`, `:659`, `frontend/src/App.svelte:144-158` |
| `modal_sesion` | `idle` | El usuario pulsa `Cancelar`, pulsa `Escape` o hace clic fuera del modal | `showSessionModal = false` | `frontend/src/App.svelte:643`, `:655`, `:596` |
| `idle` | `escaneando` | El usuario pulsa `START ENGINE` sin sesión previa | `rootPath != ""` y `isScraping == false` | `frontend/src/App.svelte:128-131`, `:144-147` |
| `escaneando` | `pausado` | El usuario pulsa `Pause`; el orquestador emite `progress` con `status: "paused"` | — | `frontend/src/App.svelte:230`, `app.go:249-256`, `internal/orchestrator/orchestrator.go:640-646` |
| `pausado` | `escaneando` | El usuario pulsa `Resume`; el orquestador emite `progress` con `status: "running"` | — | `frontend/src/App.svelte:231`, `app.go:258-265`, `internal/orchestrator/orchestrator.go:648-662` |
| `escaneando` | `finalizado` | Evento `progress` con `status: "completed"` | — | `frontend/src/App.svelte:70-73`, `internal/orchestrator/orchestrator.go:359-368` |
| `escaneando` | `finalizado` | Evento `progress` con `status: "stopped"` | — | `frontend/src/App.svelte:74-77`, `internal/orchestrator/orchestrator.go:359-368` |
| `escaneando` | `fallido` | Evento `progress` con `status: "error"` | — | `frontend/src/App.svelte:67-69`, `internal/orchestrator/orchestrator.go:325-329` |
| `finalizado` | `escaneando` | El usuario pulsa `START ENGINE` otra vez | `rootPath != ""` | `frontend/src/App.svelte:334-338`, `:144-147` |
| `fallido` | `escaneando` | `START ENGINE` — **inalcanzable**: el botón no se renderiza con `status: "error"` y `isScraping` sigue a `true` | `isScraping == false` (nunca se cumple) | `frontend/src/App.svelte:334`, `:67-77`, `:145` |

## Qué muestra la interfaz en cada estado

| Estado | `progress.status` | `isScraping` | Botones de la tarjeta "Session control" | Capa `ENGINE ACTIVE` |
|---|---|---|---|---|
| `idle` | `idle` | `false` | `START ENGINE` | No |
| `escaneando` | `running` | `true` | `Pause` y `Stop` | Sí |
| `pausado` | `paused` | `true` | `Resume` y `Stop` | Sí |
| `finalizado` | `completed` o `stopped` | `false` | `START ENGINE` | No |
| `fallido` | `error` | `true` | `Pause` y `Stop` | Sí |

Los botones se eligen con `progress.status` (`frontend/src/App.svelte:334-355`); el
`START ENGINE` solo aparece con `idle`, `stopped` o `completed`.

El botón de elegir carpeta queda deshabilitado mientras `isScraping` es cierto
(`frontend/src/App.svelte:325`). La capa `ENGINE ACTIVE` se monta con `{#if isScraping}`
(`frontend/src/App.svelte:673`).

## Ciclo de vida del renombrado

El renombrado no tiene un estado global en la interfaz: el estado vive **en cada fila** de
la tabla de coincidencias (`match.status`), y el modal de errores es un estado aparte.

```mermaid
stateDiagram-v2
    state "fila pendiente" as pendiente
    state "renombrando" as renombrando
    state "renombrada" as renombrada
    state "fila con error" as con_error
    state "modal de errores" as modal_errores

    [*] --> pendiente : evento progress [proposed_name != ""]
    pendiente --> renombrando : RENAME SELECTED [selectedIds.length > 0]
    renombrando --> renombrada : ApplyRenaming resuelto [sin fallos]
    renombrando --> con_error : ApplyRenaming resuelto [ErrorResult con file_id > 0]
    renombrando --> con_error : ApplyRenaming resuelto [ErrorResult con file_id == 0]
    renombrando --> modal_errores : ApplyRenaming resuelto [errors.length > 0]
    con_error --> renombrando : reintento [selected == true]
    modal_errores --> renombrando : Cerrar [showRenameErrorsModal = false]
```

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| — | `fila pendiente` | Evento `progress` con `proposed_name` | — | `frontend/src/App.svelte:64-66` |
| `fila pendiente` | `renombrando` | El usuario pulsa `RENAME SELECTED` | `selectedIds.length > 0` | `frontend/src/App.svelte:241-249` |
| `renombrando` | `renombrada` | `ApplyRenaming` resuelve sin fallos | La lista de `ErrorResult` está vacía | `frontend/src/App.svelte:278` |
| `renombrando` | `fila con error` | `ApplyRenaming` devuelve un fallo de esa fila | Existe un `ErrorResult` con `file_id` igual al de la fila | `frontend/src/App.svelte:267-272` |
| `renombrando` | `fila con error` | `ApplyRenaming` devuelve un fallo de la operación | Existe un `ErrorResult` con `file_id == 0` | `frontend/src/App.svelte:273-277` |
| `renombrando` | `modal de errores` | `ApplyRenaming` devuelve al menos un fallo | `errors.length > 0` | `frontend/src/App.svelte:282-285` |
| `fila con error` | `renombrando` | El usuario vuelve a marcar la fila y pulsa `RENAME SELECTED` | `selected == true` (una fila con error sigue marcada) | `frontend/src/App.svelte:271`, `:419` |
| `modal de errores` | `renombrando` | El usuario pulsa `Cerrar` | `showRenameErrorsModal = false` | `frontend/src/App.svelte:706`, `:684` |

> Inferred: el estado `renombrando` no existe como bandera en el código: `handleRenameSelected`
> espera a `ApplyRenaming` sin marcar nada (`frontend/src/App.svelte:249`). Se modela aquí
> porque es el intervalo en el que la interfaz no puede saber qué fila se está renombrando.

## Hallazgos

- **El estado `error` no tiene salida desde la interfaz.** El manejador del evento
  registra el error pero **no** pone `isScraping = false` (`frontend/src/App.svelte:67-69`),
  a diferencia de `completed` y `stopped` (`frontend/src/App.svelte:70-77`). El backend sí
  libera su bandera con `error` (`app.go:229-233`). Consecuencias: la capa `ENGINE ACTIVE`
  no se retira, el botón de elegir carpeta sigue deshabilitado
  (`frontend/src/App.svelte:325`), el botón `START ENGINE` no se renderiza porque `error`
  no está en la lista de `frontend/src/App.svelte:334`, y `launchScraping` aborta en su
  guarda `if (isScraping) return;` (`frontend/src/App.svelte:145`). El usuario tiene que
  cerrar y abrir la aplicación.
- **Los eventos sin contadores borran el progreso mostrado.** El manejador hace
  `progress = data` (`frontend/src/App.svelte:54`): sustituye el objeto entero. Los eventos
  de pausa (`internal/orchestrator/orchestrator.go:643`), de reanudación (`:659`) y el
  final (`:368`) llegan **sin** `total`, `processed` ni `current_file`, así que la barra de
  progreso vuelve a 0 % y la línea `Live Stream` vuelve a "Awaiting transmission..."
  (`frontend/src/App.svelte:362`, `:365`, `:382`).
- **El evento `error` produce dos líneas de registro.** El manejador escribe primero
  `current_file: message` (`frontend/src/App.svelte:62`) y después `Error: current_file`
  (`frontend/src/App.svelte:68`); como el evento de error no lleva `current_file`, la
  segunda línea sale como `Error: ` a secas.
- **La fila con error sigue marcada**, y su casilla sigue activa: es lo que permite
  reintentar el renombrado de esa fila (`frontend/src/App.svelte:271`, `:419`).

## Open questions

- ¿Debe el estado `error` liberar `isScraping` y devolver el botón `START ENGINE`, igual que
  hacen `completed` y `stopped`? `TBD (owner: mantenedor del repositorio)`.
- ¿Debe la interfaz conservar `total`, `processed` y `current_file` cuando el evento
  `progress` no los trae, en lugar de sustituirlos? `TBD (owner: mantenedor del repositorio)`.
- ¿Debe la interfaz mostrar qué fila se está renombrando, aunque `ApplyRenaming` es una
  operación bloqueante? `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Interfaz de escritorio (Wails)](README.md)
- [Modelos de datos](data.md)
- [Flujos de usuario](flows.md)
- [Orquestación del escaneo](../scraping-orchestration/README.md)
- [Catálogo de errores](../../operations/errors.md)
- [Glosario](../../glossary.md)
