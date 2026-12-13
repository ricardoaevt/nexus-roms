---
title: "Gestión de APIs de metadatos: ciclo de vida del proveedor"
owner: TBD
sources:
  - internal/scraper/scraper.go
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
  - internal/orchestrator/orchestrator.go
  - internal/db/credentials.go
  - internal/db/config.go
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Ciclo de vida del proveedor

## Qué está materializado y qué no

**El código no tiene un tipo "proveedor" con estados.** No hay ninguna máquina de
estados en `internal/scraper`: el estado de un proveedor está repartido en tres sitios,
y conviene saber cuál es cuál antes de leer el diagrama:

| Pieza | Dónde vive | ¿Sobrevive a la aplicación? | Qué significa |
|---|---|---|---|
| Bandera de activación | `api_credentials.is_active` (`internal/db/migrations/001_initial_schema.sql:44`) | Sí | Si el proveedor entra en la lista de proveedores del escaneo |
| Contador y límite mensual | `config`, claves `api_tracker_<proveedor>` y `quota_limit_<proveedor>` (`internal/scraper/scraper.go:160-168`) | Sí | Cuánto se ha gastado este mes y hasta cuánto se puede gastar |
| Conjunto de proveedores saturados | `cappedProviders`, en memoria (`internal/orchestrator/orchestrator.go:135-189`) | No: se reconstruye en cada ejecución (`internal/orchestrator/orchestrator.go:352`) | Qué proveedores se omiten durante la ejecución en curso |

El ciclo que se describe a continuación es el real: configurado e inactivo, activo,
saturado por la cuota local y de nuevo activo al cambiar de mes.

## Diagrama

```mermaid
stateDiagram-v2
    state "No configurado" as NoConfigurado
    state "Inactivo (is_active = 0)" as Inactivo
    state "Activo (is_active = 1)" as Activo
    state "Saturado por cuota local" as Saturado

    [*] --> NoConfigurado
    NoConfigurado --> Inactivo : el usuario guarda con is_active = 0
    Inactivo --> Activo : el usuario activa y arranca un escaneo
    Activo --> Saturado : consumeQuota alcanza el limite mensual
    Saturado --> Activo : mes nuevo o limite subido, en la siguiente ejecucion
    Activo --> Inactivo : el usuario desactiva el proveedor
    Saturado --> Inactivo : el usuario desactiva el proveedor
    Activo --> Activo : peticion aceptada, contador + 1

    note right of Saturado
        Solo el limite local marca al proveedor como saturado.
        Un 429 del proveedor produce ErrQuotaExceeded: es
        permanente y no se reintenta, pero el orquestador no
        omite el proveedor, porque solo reacciona a
        ErrQuotaLimitReached.
    end note
```

## Transiciones

| De | A | Disparador | Guarda | Código |
|---|---|---|---|---|
| No configurado | Inactivo | El usuario guarda las credenciales del proveedor con `is_active = 0` | Se inserta la fila en `api_credentials`; no hay fila previa que actualizar | `app.go:282-297` → `internal/db/credentials.go:19-66` |
| No configurado | Activo | El usuario guarda las credenciales con `is_active = 1` y arranca un escaneo | La fila existe con `is_active = 1`; el backend construye el cliente con ella | `app.go:190-196`, `app.go:199-205` |
| Inactivo | Activo | El usuario activa el proveedor en **Ajustes** y arranca un escaneo | `is_active = 1` en la fila guardada | `internal/db/credentials.go:51`, `app.go:192-205` |
| Activo | Saturado por cuota local | Una petición al proveedor agota el límite mensual configurado | `limit > 0 && used >= limit` dentro de `consumeQuota` | `internal/scraper/scraper.go:240-243`, `internal/scraper/screenscraper.go:220-222`, `internal/scraper/thegamesdb.go:54-56` |
| Saturado por cuota local | Activo | Empieza un mes natural nuevo, o el usuario sube el límite; la primera petición de la siguiente ejecución vuelve a pasar | El `Period` guardado no coincide con el mes actual, así que el contador se lee como 0; o `used < limit` | `internal/scraper/scraper.go:266-268`, `internal/scraper/scraper.go:188-190` |
| Activo | Activo | Petición aceptada: se incrementa el contador del mes y se persiste | `limit == 0` (sin límite) o `used < limit` | `internal/scraper/scraper.go:244`, `internal/scraper/scraper.go:253-281` |
| Activo | Inactivo | El usuario desactiva el proveedor en **Ajustes** | `is_active = 0` | `internal/db/credentials.go:51`, `frontend/src/App.svelte:192-193` |
| Saturado por cuota local | Inactivo | El usuario desactiva el proveedor en **Ajustes** | `is_active = 0` | `internal/db/credentials.go:51`, `frontend/src/App.svelte:192-193` |

## Detalles de cada estado

### No configurado

No hay fila en `api_credentials` para ese proveedor. `providerCredentials` devuelve
`(nil, nil)` sin error (`app.go:144-153`), así que el backend no construye ningún
cliente y el proveedor no aparece en la lista del escaneo. Si **ningún** proveedor está
activo, el escaneo no arranca: `"no hay ningun proveedor de scraping activo. Configura
al menos uno en Settings"` (`app.go:207-209`).

### Inactivo

La fila existe con `is_active = 0`. El backend lee las credenciales
(`app.go:190-204`) pero no construye el cliente, de modo que el proveedor no recibe
ninguna petición aunque tenga credenciales válidas.

> Inferred: `is_active` es la única conmutación del proveedor; el nombre "activo"
> significa "entra en el escaneo", no "dispone de credenciales completas".

### Activo

El proveedor recibe peticiones. Dos condiciones pueden impedirlo sin cambiar de estado:

- **Falta el identificador de desarrollador.** El cliente de ScreenScraper devuelve
  `"screenscraper: devid (Username) no configurado en Settings"` y no llama a nadie
  (`internal/scraper/screenscraper.go:203-205`). El error es permanente: no se reintenta
  (`internal/scraper/scraper.go:90-104`).
- **Búsqueda por hash o por nombre desactivada.** `CanSearchByHash` y `CanSearchByName`
  devuelven las banderas de la credencial (`internal/scraper/screenscraper.go:38-44`),
  y el orquestador se salta al proveedor en la ronda correspondiente
  (`internal/orchestrator/orchestrator.go:472-475`, `internal/orchestrator/orchestrator.go:509-512`).

### Saturado por cuota local

La transición ocurre **antes** de la llamada HTTP: `consumeQuota` compara el consumo del
mes con el límite y devuelve `ErrQuotaLimitReached` sin enviar nada
(`internal/scraper/scraper.go:240-243`). El error envuelve al sentinel, de modo que
`errors.Is` lo reconoce (`internal/scraper/scraper.go:30`, `internal/scraper/scraper.go:241-242`).

El orquestador reacciona a ese sentinel concreto: marca el proveedor como saturado para
el resto de la ejecución (`internal/orchestrator/orchestrator.go:489-496`), lo omite en
las rondas siguientes (`internal/orchestrator/orchestrator.go:476-479`,
`internal/orchestrator/orchestrator.go:512-515`) y avisa al usuario por el progreso
(`internal/orchestrator/orchestrator.go:567-586`).

Dos consecuencias que conviene tener presentes:

- **El omisión es por ejecución, no por instalación.** `cappedProviders` vive en
  memoria (`internal/orchestrator/orchestrator.go:135-189`). Al reiniciar la aplicación,
  el conjunto se reconstruye vacío (`internal/orchestrator/orchestrator.go:352`), pero el
  contador persistido sigue en el límite: la primera petición de la ejecución nueva
  vuelve a fallar con `ErrQuotaLimitReached` y el proveedor se vuelve a marcar.
- **Un rechazo del proveedor no es lo mismo que el límite local.** Un 429 produce
  `ErrQuotaExceeded` (`internal/scraper/scraper.go:26`, `internal/scraper/scraper.go:75-88`),
  que es permanente y no se reintenta, pero el orquestador solo marca al proveedor cuando
  el error es `ErrQuotaLimitReached` (`internal/orchestrator/orchestrator.go:489`): tras
  un 429 el proveedor **sigue recibiendo peticiones** en la misma ejecución.

### De nuevo activo al cambiar de mes

El reinicio es automático y no necesita ninguna acción del usuario: al escribir el
contador, si el `Period` guardado no coincide con el mes natural actual, se guarda el
mes nuevo y el contador vuelve a 1 (`internal/scraper/scraper.go:266-268`). La lectura
del consumo también devuelve 0 mientras el `Period` guardado no sea el mes actual
(`internal/scraper/scraper.go:188-190`).

> Inferred: el cambio de mes solo se detecta cuando hay una petición; una aplicación
> que no se usa no actualiza el contador, y el reinicio ocurre en la primera petición
> del mes nuevo.

## Qué no está materializado

- **No hay un estado persistido de "saturado".** La base de datos solo guarda el
  contador y el límite; el estado de la ejecución vive en memoria. La interfaz no puede
  mostrar "este proveedor está saturado" salvo comparando el contador con el límite.
- **No hay un estado para el rechazo del proveedor.** Un 401, un 403 o un 429 no
  cambian el estado del proveedor: son fallos por petición.
- **No hay un estado para un proveedor mal configurado.** La falta de `username` en
  ScreenScraper produce un error permanente en cada petición, pero el proveedor sigue
  "activo".

## Open questions

- ¿Debe un 429 del proveedor marcar al proveedor como saturado para el resto de la
  ejecución, como hace el límite local? `TBD (owner: mantenedor del repositorio)`.
- ¿Debe persistirse el estado de saturación para que sobreviva al reinicio de la
  aplicación y sea visible en la interfaz?
  `TBD (owner: mantenedor del repositorio)`.
- ¿Debe poder activarse un proveedor sin credenciales completas (por ejemplo,
  ScreenScraper sin `username`), o la interfaz debe impedirlo?
  `TBD (owner: mantenedor del repositorio)`.
- ¿Deben el límite mensual y el contador distinguir las peticiones por hash de las
  peticiones por nombre, que consumen una cada una?
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Gestión de APIs de metadatos](README.md)
- [Modelo de datos](data.md)
- [Configuración](../../operations/config.md)
- [Guía de operación: cuota de proveedor agotada](../../operations/runbooks/cuota-de-proveedor-agotada.md)
- [Orquestación de scraping](../scraping-orchestration/README.md)
