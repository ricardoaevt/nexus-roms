---
title: Configuración
owner: TBD
sources:
  - internal/db/config.go
  - internal/db/sessions.go
  - internal/orchestrator/orchestrator.go
  - internal/scraper/scraper.go
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
  - app.go
  - main.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Configuración

La configuración de la aplicación vive en dos sitios: la tabla `config` de la base de datos
local y una variable de entorno del proceso. Todo lo de la tabla `config` se cambia desde
la pestaña **Ajustes** de la interfaz.

## Claves de la tabla `config`

| Clave | Valor por defecto | Efecto | Quién la cambia | Se lee en |
|---|---|---|---|---|
| `naming_template` | `{Name} ({Region})` | Plantilla con la que se propone el nombre nuevo de cada fichero | El usuario (Ajustes) | `app.go:211`, `internal/orchestrator/orchestrator.go:194`, `internal/renamer/renamer.go:93-97` |
| `worker_count` | `4` | Número de workers en paralelo. Si el valor no es un entero o es menor o igual que 0, se usa 4 | El usuario (Ajustes) | `app.go:215-223`, `internal/orchestrator/orchestrator.go:344-347` |
| `requests_per_second` | `4` | Cadencia máxima de peticiones a los proveedores, compartida por todos los workers. `0` o negativo significa sin límite | El usuario (Ajustes) | `internal/orchestrator/orchestrator.go:25,202,348`, `internal/orchestrator/orchestrator.go:78-80` |
| `max_attempts` | `3` | Intentos de procesado por fichero. `0` significa sin límite; los ficheros que lo alcanzan quedan fuera de la selección de pendientes | El usuario (Ajustes) | `internal/db/sessions.go:14,203-210` |
| `quota_limit_screenscraper` | `0` | Tope mensual de peticiones a ScreenScraper. `0` significa sin límite | El usuario (Ajustes) | `internal/scraper/scraper.go:202-215`, `internal/scraper/screenscraper.go:222-225` |
| `quota_limit_thegamesdb` | `0` | Tope mensual de peticiones a TheGamesDB. `0` significa sin límite | El usuario (Ajustes) | `internal/scraper/scraper.go:202-215`, `internal/scraper/thegamesdb.go:56-59` |
| `api_tracker_screenscraper` | `{"Period":"","Count":0}` | Contador de peticiones del mes en curso a ScreenScraper. Lo escribe la aplicación, no el usuario | La aplicación | `internal/scraper/scraper.go:160-162,176-198,249-270` |
| `api_tracker_thegamesdb` | `{"Period":"","Count":0}` | Contador de peticiones del mes en curso a TheGamesDB. Lo escribe la aplicación, no el usuario | La aplicación | `internal/scraper/scraper.go:160-162,176-198,249-270` |

> Nota: el contador se incrementa **antes** de la llamada al proveedor
> (`internal/scraper/scraper.go:244`), así que también consumen cuota los intentos que
> fallan por red o por un error del servidor.

### Cómo se aplica la cuota

1. Antes de cada llamada, `consumeQuota` incrementa el contador del proveedor y compara
   con su límite (`internal/scraper/scraper.go:228-245`).
2. Si el límite está alcanzado, la llamada se rechaza con `ErrQuotaLimitReached` **sin
   enviar nada** (`internal/scraper/scraper.go:30,242`).
3. El orquestador marca el proveedor como saturado para el resto de la ejecución
   (`internal/orchestrator/orchestrator.go:489,525,572-588`). Los ficheros que no llegaron
   a identificarse quedan en `not_found` con el motivo en `error_message`
   (`internal/orchestrator/orchestrator.go:541-552`): en la siguiente ejecución vuelven a
   la cola, porque la selección de pendientes solo excluye `found` y `renamed`
   (`internal/db/sessions.go:197-210`). Un fallo del proveedor que no sea la cuota local
   deja el fichero en `error` con su motivo (`internal/orchestrator/orchestrator.go:655-676`),
   y también vuelve a la cola en la siguiente ejecución.
4. El contador se reinicia solo cuando cambia el mes natural: el periodo se guarda como
   `YYYY-MM` (`internal/scraper/scraper.go:182-198,260-270`).

## Variables de entorno

| Variable | Valor por defecto | Efecto | Secreto | Se lee en |
|---|---|---|---|---|
| `NEXUS_LOG_LEVEL` | `info` | Nivel del registro de la aplicación: `debug`, `info`, `warn` o `error`. Un valor desconocido se avisa por la salida de error y se conserva `info` | No | `main.go:20,33-42` |

## Credenciales de los proveedores

No son claves de `config` sino filas de `api_credentials`, con su propia clave primaria
`provider`. Sus campos (`username`, `password`, `api_key`, `base_url`, `is_active`,
`search_by_hash`, `search_by_name`) se editan en **Ajustes**; la contraseña y la clave de
API se cifran antes de guardarse (`internal/db/credentials.go:26-42`). Ver
[Autenticación y autorización](../security/auth.md).

## Hallazgo: claves que el frontend lee y el backend no

El frontend consulta `search_by_hash` y `search_by_name` como claves de `config`
(`frontend/src/App.svelte:104-105`), pero ningún punto del backend las lee: la decisión de
buscar por hash o por nombre sale de las banderas por proveedor de la credencial
(`internal/orchestrator/orchestrator.go:473,509` →
`internal/scraper/screenscraper.go:38-44`). Ajustar esas claves en la tabla `config` no
cambia el comportamiento del escaneo.

## Open questions

- ¿Deben `search_by_hash` y `search_by_name` pasar a leerse de `config` (y dejar de
  duplicarse en la credencial), o debe el frontend dejar de leerlas de `config`?
  `TBD (owner: mantenedor del repositorio)`.
- ¿Se valida el rango de `worker_count` y `requests_per_second` al guardarlas, en lugar de
  corregirlos en el momento de leerlos? `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Requisitos no funcionales](../architecture/nfr.md)
- [Catálogo de errores](errors.md)
- [Guía: cuota de proveedor agotada](runbooks/cuota-de-proveedor-agotada.md)
