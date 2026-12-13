---
title: Gestión de APIs de metadatos
owner: TBD
sources:
  - internal/scraper/scraper.go
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
  - internal/scraper/retry.go
  - internal/crypto/crypto.go
  - internal/db/credentials.go
  - internal/db/config.go
  - internal/db/migrations/001_initial_schema.sql
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Gestión de APIs de metadatos

## Qué hace

Esta feature es la frontera de la aplicación con los **proveedores de metadatos**: los
dos servicios externos que devuelven el nombre, la región, el año y la compañía de un
juego a partir de la huella o del nombre del fichero
([Proveedor](../../glossary.md)).

Concretamente:

1. **Guarda las credenciales cifradas en reposo.** La contraseña y la clave de API de
   cada proveedor se cifran con AES-256-GCM antes de escribirse en `api_credentials`
   (`internal/crypto/crypto.go:13-32`, `internal/db/credentials.go:19-66`); una URL base
   vacía conserva la que ya estaba guardada (`internal/db/credentials.go:50`).
2. **Decide qué proveedores participan en una ejecución.** Al arrancar un escaneo se leen
   las credenciales de `screenscraper` y de `thegamesdb`, y solo se construye el cliente
   de los que tienen `is_active = 1` (`app.go:187-206`).
3. **Consulta a los proveedores por hash y por nombre.** ScreenScraper acepta MD5 y
   nombre (`internal/scraper/screenscraper.go:263-311`); TheGamesDB acepta **SHA1** y
   nombre (`internal/scraper/thegamesdb.go:83-168`).
4. **Clasifica el resultado de cada petición.** Un 404 no es un error en los dos
   proveedores (el juego no está en el proveedor y se cae a la búsqueda por nombre); un
   401, un 403 y un 429 son errores permanentes; un 408 y un 5xx son transitorios
   (`internal/scraper/scraper.go:37-104`, `internal/scraper/screenscraper.go:240-251`,
   `internal/scraper/thegamesdb.go:74-87`).
5. **Reintenta solo lo transitorio.** El envoltorio `RetryScraper` repite la llamada con
   retardo exponencial y no reintenta un rechazo de autenticación, permiso o cuota
   (`internal/scraper/retry.go:112-159`).
6. **Aplica la cuota mensual local y lleva el contador persistido.** Antes de cada
   llamada se compara el consumo del mes con el límite configurado; si el límite está
   alcanzado la petición **no sale** (`internal/scraper/scraper.go:156-281`).
7. **Enmascara los secretos.** Los valores de `devpassword`, `devid`, `ssid`, `apikey`,
   `api_key` y `password` se sustituyen por `***` en el registro y en los errores
   (`internal/scraper/retry.go:12-48`).

## Para quién

| Interesado | Qué necesita de esta feature |
|---|---|
| El coleccionista (único usuario de la aplicación) | Guardar sus credenciales, activar o desactivar cada proveedor, elegir si busca por hash o por nombre y limitar el consumo mensual. Todo ello desde la pestaña **Ajustes** (`frontend/src/App.svelte:203-204`) |
| El mantenedor del repositorio | Cambiar la política de cifrado, de reintentos, de clasificación de errores y de cuota sin tocar el resto de la aplicación |
| El orquestador (`internal/orchestrator/orchestrator.go`) | Consumir la feature como un proveedor de metadatos con una interfaz estable (`Scraper`) |

## Casos de uso

| Caso | Qué ocurre | Código |
|---|---|---|
| Configurar ScreenScraper por primera vez | El usuario escribe su identificador de desarrollador y su contraseña en **Ajustes**; la contraseña se cifra y la fila se inserta en `api_credentials` | `frontend/src/App.svelte:192`, `app.go:282-297`, `internal/db/credentials.go:19-66` |
| Editar solo el identificador sin volver a escribir la contraseña | Un campo vacío conserva el valor cifrado ya guardado | `internal/db/credentials.go:48-50` |
| Guardar el resto de los ajustes sin tocar la URL base | Una URL base vacía conserva la almacenada, y la interfaz envía la que leyó con las credenciales | `internal/db/credentials.go:50`, `frontend/src/App.svelte:94`, `:103`, `:203-204` |
| Identificar una ROM por su MD5 | Se consulta `jeuInfos.php` con el parámetro `md5` y se interpretan nombre, región, año, compañía, desarrollador, géneros, jugadores, nota y tipo de ROM | `internal/scraper/screenscraper.go:263-286`, `internal/scraper/screenscraper.go:87-193` |
| Identificar una ROM por su SHA1 en TheGamesDB | Se consulta `Games/ByHash` con el parámetro `hash`; sin SHA1 no se envía ninguna petición | `internal/scraper/thegamesdb.go:83-126` |
| Caer a la búsqueda por nombre cuando el hash no coincide | El orquestador recorre los proveedores por nombre después de la ronda por hash | `internal/orchestrator/orchestrator.go:507-538` |
| Evitar que una ejecución agote la cuota del proveedor | El usuario fija `quota_limit_<proveedor>`; al alcanzarlo el proveedor se rechaza antes de la llamada HTTP | `internal/scraper/scraper.go:201-245` |
| Recuperarse de un corte de red sin repetir contra un 403 | Los fallos transitorios se reintentan con retardo creciente; los permanentes, no | `internal/scraper/retry.go:112-159`, `internal/scraper/scraper.go:63-73` |
| Saber cuánto se ha gastado este mes | Los contadores `api_tracker_<proveedor>` se leen desde la interfaz y se incrementan en cada petición | `internal/scraper/scraper.go:175-191`, `internal/orchestrator/orchestrator.go:225-245` |

## Componentes (C4 nivel 3)

```mermaid
flowchart TB
    subgraph app["Interfaz y backend"]
        bind["App (enlaces de Wails)<br/>SaveAPICredentials / GetAPICredentials"]
        orch["Orquestador<br/>workers y limitador de tasa"]
    end
    subgraph feat["Gestión de APIs de metadatos"]
        persist["Persistencia de credenciales<br/>SaveCredentials / GetCredentials"]
        cipher["Cifrado en reposo<br/>Encrypt / Decrypt"]
        retry["Envoltorio de reintentos<br/>RetryScraper"]
        contract["Contrato de proveedor<br/>Scraper / Metadata / SearchQuery"]
        clientSS["Cliente ScreenScraper<br/>ScreenScraperClient"]
        clientTG["Cliente TheGamesDB<br/>TheGamesDBClient"]
        quota["Control de cuota<br/>consumeQuota / quotaMu"]
        cfg["Configuración<br/>GetConfig / SaveConfig"]
    end
    sqlite[("SQLite local<br/>api_credentials y config")]
    ss["ScreenScraper (externo)"]
    tgdb["TheGamesDB (externo)"]

    bind --> persist
    persist --> cipher
    persist --> sqlite
    orch --> retry
    retry --> clientSS
    retry --> clientTG
    clientSS -.-> contract
    clientTG -.-> contract
    clientSS --> quota
    clientTG --> quota
    quota --> cfg
    cfg --> sqlite
    clientSS --> ss
    clientTG --> tgdb
```

| Componente | Responsabilidad | Código |
|---|---|---|
| Contrato de proveedor | Define `Scraper`, `Metadata` y `SearchQuery`, y la clasificación de fallos: `HTTPError`, `ErrUnauthorized`, `ErrQuotaExceeded`, `ErrQuotaLimitReached` e `IsTransient` | `internal/scraper/scraper.go:20-146` |
| Cliente de ScreenScraper | Construye la URL con `devid`, `devpassword`, `ssid`, `softname` y `output=json`, decide si acepta la respuesta, parsea el JSON y extrae los metadatos | `internal/scraper/screenscraper.go` |
| Cliente de TheGamesDB | Construye la URL con `apikey` sobre `Games/ByHash` o `Games/ByGameName`, y devuelve nombre y año | `internal/scraper/thegamesdb.go` |
| Envoltorio de reintentos | Repite la llamada cuando el fallo es transitorio, duplica el retardo en cada intento, corta la espera si se cancela el contexto y enmascara los secretos de la URL | `internal/scraper/retry.go` |
| Control de cuota y contadores | Lee el límite y el contador del mes, decide si la petición puede salir, incrementa el contador y serializa la lectura-escritura con `quotaMu` | `internal/scraper/scraper.go:156-281` |
| Cifrado en reposo | Cifra y descifra la contraseña y la clave de API con AES-256-GCM y un nonce aleatorio por operación | `internal/crypto/crypto.go:13-63` |
| Persistencia de credenciales | Inserta o actualiza la fila de `api_credentials` con un `UPSERT` y la lee descifrándola | `internal/db/credentials.go:19-99` |
| Configuración | Lee y escribe las claves de la tabla `config`, incluidas las de cuota y contador | `internal/db/config.go:15-48` |

## Dependencias

| Dependencia | Tipo | Para qué la usa esta feature | Dónde está |
|---|---|---|---|
| `internal/db` (SQLite) | Interna | Guardar las credenciales cifradas, el contador mensual y el límite mensual | `internal/db/credentials.go`, `internal/db/config.go` |
| `internal/crypto` | Interna | Cifrar y descifrar la contraseña y la clave de API | `internal/crypto/crypto.go` |
| `log/slog` | Biblioteca estándar | Registrar la petición (con la URL enmascarada), los reintentos y los fallos permanentes | `internal/scraper/screenscraper.go:225`, `internal/scraper/retry.go:140-146` |
| `net/http` | Biblioteca estándar | Enviar el `GET` a cada proveedor, con un timeout de 30 s | `internal/scraper/screenscraper.go:24-32`, `internal/scraper/thegamesdb.go:21-29` |
| ScreenScraper | Externa | Metadatos del juego por MD5 y por nombre | `internal/scraper/screenscraper.go:196` |
| TheGamesDB | Externa | Metadatos del juego por SHA1 y por nombre | `internal/scraper/thegamesdb.go:44` |
| `app.go` (enlaces de Wails) | Interna, hacia arriba | Entrada desde la interfaz: `SaveAPICredentials` y `GetAPICredentials`; y construcción de los proveedores al iniciar un escaneo | `app.go:187-206`, `app.go:282-304` |
| `internal/orchestrator` | Interna, hacia arriba | Consume la interfaz `Scraper`, aplica el limitador de tasa y decide qué proveedores se omiten cuando se agota la cuota | `internal/orchestrator/orchestrator.go:352`, `internal/orchestrator/orchestrator.go:471-538` |

## Documentos de esta feature

- [Modelo de datos](data.md): la tabla `api_credentials` y las claves de configuración de
  cuota y contador.
- [Ciclo de vida del proveedor](states.md): de configurado e inactivo a activo y saturado
  por cuota.
- [Flujos críticos](flows.md): guardar credenciales, leerlas y descifrarlas, consultar por
  hash y por nombre, el rechazo por cuota local y el reintento.

## Open questions

- Los parámetros del reintento (3 intentos, 2 s de retardo inicial) están fijados en el
  código que construye el proveedor, no en `config`: ¿deben pasar a ser configurables?
  `TBD (owner: mantenedor del repositorio)`.
- `quota_limit_<proveedor>` lo escribe el usuario a mano; el código nunca consulta la
  cuota real del proveedor: ¿debe la aplicación leerla de la respuesta del proveedor?
  `TBD (owner: mantenedor del repositorio)`.
- El timeout de 30 s de cada cliente HTTP está en el código: ¿debe ser configurable?
  `TBD (owner: mantenedor del repositorio)`.
- La base de datos local no guarda ningún estado por proveedor más allá de `is_active`:
  ¿debe el estado de saturación persistirse entre ejecuciones? Ver
  [Ciclo de vida del proveedor](states.md).
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Glosario](../../glossary.md)
- [Contenedores (C4 nivel 2)](../../architecture/c4-containers.md)
- [Autenticación y autorización](../../security/auth.md)
- [Clasificación de datos](../../security/data-classification.md)
- [Configuración](../../operations/config.md)
- [Catálogo de errores](../../operations/errors.md)
- [Contrato de la API](../../api/wails-bindings.md)
- [ADR 0001: la clave de cifrado vive en el código](../../adr/0001-clave-de-cifrado-en-el-codigo.md)
- [Orquestación de scraping](../scraping-orchestration/README.md)
- [Interfaz de Wails](../user-interface-wails/README.md)
