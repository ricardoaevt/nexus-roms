---
title: "Gestión de APIs de metadatos: flujos críticos"
owner: TBD
sources:
  - internal/scraper/scraper.go
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
  - internal/scraper/retry.go
  - internal/crypto/crypto.go
  - internal/db/credentials.go
  - internal/db/config.go
  - internal/orchestrator/orchestrator.go
  - app.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Flujos críticos

Los seis flujos que ordenan el comportamiento de la feature: guardar credenciales,
leerlas y descifrarlas, consultar por hash, consultar por nombre, el rechazo por cuota
local antes de la llamada HTTP y el reintento según el tipo de fallo.

## 1. Guardar credenciales

El usuario escribe el identificador de desarrollador y la contraseña en **Ajustes** y
pulsa guardar. El frontend llama al enlace `SaveAPICredentials`
(`frontend/src/App.svelte:192`), que arma un `db.APICredentials` y lo delega en
`db.SaveCredentials` (`app.go:282-297`).

```mermaid
sequenceDiagram
    actor U as Usuario
    participant UI as Interfaz de Ajustes
    participant App as App.SaveAPICredentials
    participant DB as db.SaveCredentials
    participant C as crypto
    participant SQ as SQLite (api_credentials)
    U->>UI: identificador y contraseña
    UI->>App: SaveAPICredentials(screenscraper, user, pass, ...)
    App->>DB: SaveCredentials(APICredentials)
    DB->>C: GetKey()
    C-->>DB: clave de 32 bytes
    DB->>C: Encrypt(password, key)
    C-->>DB: base64(nonce y texto cifrado)
    DB->>SQ: INSERT con ON CONFLICT(provider) DO UPDATE
    SQ-->>DB: fila guardada
    DB-->>App: sin error
    App-->>UI: sin error
```

- Solo se cifra lo que llega relleno: una contraseña o una clave de API vacías se
  guardan como la cadena vacía (`internal/db/credentials.go:25-41`).
- El `UPSERT` conserva el valor cifrado anterior cuando el campo llega vacío, y
  sobrescribe siempre el resto (`internal/db/credentials.go:43-54`).
- El cifrado es AES-256-GCM con un nonce aleatorio por operación
  (`internal/crypto/crypto.go:13-32`); el resultado es base64.

## 2. Leer y descifrar credenciales

Al abrir los ajustes, el frontend pide las credenciales de cada proveedor
(`frontend/src/App.svelte:81`, `frontend/src/App.svelte:90`) y rellena el formulario con
ellos (`frontend/src/App.svelte:84`, `frontend/src/App.svelte:92`).

```mermaid
sequenceDiagram
    actor U as Usuario
    participant UI as Interfaz de Ajustes
    participant App as App.GetAPICredentials
    participant DB as db.GetCredentials
    participant C as crypto
    participant SQ as SQLite (api_credentials)
    U->>UI: abrir los ajustes
    UI->>App: GetAPICredentials(screenscraper)
    App->>DB: GetCredentials(screenscraper)
    DB->>SQ: SELECT ... WHERE provider = ?
    SQ-->>DB: fila con la contraseña cifrada
    DB->>C: GetKey() y Decrypt(password, key)
    C-->>DB: contraseña en claro
    DB-->>App: APICredentials con el secreto en claro
    App-->>UI: APICredentials
    UI->>UI: el campo de contraseña recibe el valor
```

- La lectura descifra la contraseña y la clave de API si no están vacías
  (`internal/db/credentials.go:83-96`).
- Si la fila no existe, `Scan` devuelve `sql.ErrNoRows` y el error sube al llamador;
  el enlace `GetAPICredentials` lo devuelve tal cual (`internal/db/credentials.go:73-76`,
  `app.go:299-304`), y el backend lo distingue con `errors.Is`
  (`app.go:145-153`).
- **El secreto descifrado cruza el enlace de Wails y queda en el estado del
  frontend** (`frontend/src/App.svelte:84`). La clasificación del dato dice que solo
  lo lee el proceso al descifrar: ver
  [Clasificación de datos](../../security/data-classification.md).

## 3. Consulta por hash

El orquestador recorre los proveedores que pueden buscar por hash, pide un token al
limitador de tasa y lanza la consulta
(`internal/orchestrator/orchestrator.go:472-487`).

```mermaid
sequenceDiagram
    participant O as Orquestador
    participant L as Limitador de tasa
    participant R as RetryScraper
    participant C as ScreenScraperClient
    participant Q as consumeQuota
    participant SQ as SQLite (config)
    participant P as ScreenScraper
    O->>L: Wait(ctx)
    L-->>O: token
    O->>R: SearchByHash(query)
    R->>C: SearchByHash(query)
    C->>C: comprueba SearchByHash y el MD5
    C->>Q: consumeQuota(db, screenscraper)
    Q->>SQ: lee quota_limit y api_tracker
    SQ-->>Q: limite y contador del mes
    Q->>SQ: guarda api_tracker con Count + 1
    C->>P: GET jeuInfos.php con md5 y las credenciales
    P-->>C: 200 con el JSON del juego
    C->>C: parseSSMetadata
    C-->>R: Metadata
    R-->>O: Metadata
```

- Si el MD5 no viene o la búsqueda por hash está desactivada, no se envía nada
  (`internal/scraper/screenscraper.go:264-266`).
- El contador se incrementa **antes** de la llamada (`internal/scraper/scraper.go:244`),
  así que una petición que luego falla por red sigue consumiendo cuota.
- Un 404 no es un error en los dos proveedores: el cliente devuelve `(nil, nil)` y el orquestador pasa a la
  búsqueda por nombre (`internal/scraper/screenscraper.go:243-246`).
- Un cuerpo que empieza por `<` se rechaza como HTML en lugar de JSON
  (`internal/scraper/screenscraper.go:257-259`).
- TheGamesDB sigue el mismo flujo, pero solo con SHA1: sin SHA1 no se envía ninguna
  petición y no se consume cuota (`internal/scraper/thegamesdb.go:87-92`).

## 4. Consulta por nombre

Cuando la ronda por hash no encuentra el juego, el orquestador recorre los proveedores
que pueden buscar por nombre (`internal/orchestrator/orchestrator.go:507-538`).

```mermaid
sequenceDiagram
    participant O as Orquestador
    participant R as RetryScraper
    participant C as ScreenScraperClient
    participant P as ScreenScraper
    O->>R: SearchByName(query)
    R->>C: SearchByName(query)
    C->>C: comprueba SearchByName y el nombre del fichero
    C->>P: GET jeuInfos.php con romnom y las credenciales
    P-->>C: 200 con el JSON del juego
    C->>C: parseSSMetadata
    C-->>R: Metadata
    R-->>O: Metadata
    O->>O: guarda los metadatos y marca el fichero como found
```

- El parámetro enviado es `romnom`, con el nombre del fichero
  (`internal/scraper/screenscraper.go:289-294`).
- TheGamesDB usa `Games/ByGameName` con el parámetro `name`
  (`internal/scraper/thegamesdb.go:129-136`).
- Un proveedor que devuelve `(nil, nil)` no interrumpe la ronda: el orquestador prueba
  con el siguiente (`internal/orchestrator/orchestrator.go:531-538`).

## 5. Rechazo por cuota local antes de la llamada HTTP

El límite mensual se comprueba **antes de enviar la petición**: si está alcanzado, no
sale ninguna petición al proveedor.

```mermaid
sequenceDiagram
    participant O as Orquestador
    participant R as RetryScraper
    participant C as ScreenScraperClient
    participant Q as consumeQuota
    participant SQ as SQLite (config)
    participant P as ScreenScraper
    O->>R: SearchByHash(query)
    R->>C: SearchByHash(query)
    C->>Q: consumeQuota(db, screenscraper)
    Q->>SQ: lee quota_limit_screenscraper y api_tracker_screenscraper
    SQ-->>Q: limite 2, contador 2
    Q-->>C: ErrQuotaLimitReached
    C-->>R: ScreenScraper quota: scraper: monthly quota limit reached
    R->>R: IsTransient es falso, no se reintenta
    R-->>O: error permanente
    O->>O: marca el proveedor como saturado y avisa al usuario
    Note over O,P: no sale ninguna peticion HTTP
```

- El rechazo lo produce `consumeQuota` cuando `limit > 0 && used >= limit`
  (`internal/scraper/scraper.go:240-243`); el contador no se incrementa.
- El error envuelve al sentinel `ErrQuotaLimitReached`, así que `errors.Is` lo reconoce
  (`internal/scraper/scraper.go:30`, `internal/scraper/scraper.go:241-242`).
- `IsTransient` lo declara no reintentable (`internal/scraper/scraper.go:94-98`), y el
  envoltorio de reintentos lo devuelve tal cual (`internal/scraper/retry.go:139-143`).
- El orquestador es el que marca al proveedor como saturado para el resto de la
  ejecución y avisa por el progreso
  (`internal/orchestrator/orchestrator.go:489-496`,
  `internal/orchestrator/orchestrator.go:567-586`).

## 6. Reintento ante error transitorio frente a error permanente

El envoltorio decide con `IsTransient`: un 5xx o un 408 se repiten con retardo
creciente; un 401, un 403, un 429 o el rechazo por cuota local, no.

```mermaid
sequenceDiagram
    participant R as RetryScraper
    participant C as Cliente del proveedor
    participant P as Proveedor
    R->>C: intento 1
    C->>P: GET
    P-->>C: 500 Internal Server Error
    C-->>R: HTTPError con Status 500
    R->>R: IsTransient es verdadero
    R->>R: espera el retardo inicial y lo duplica
    R->>C: intento 2
    C->>P: GET
    P-->>C: 403 Forbidden
    C-->>R: HTTPError con Status 403
    R->>R: IsTransient es falso
    R-->>R: error permanente, sin mas reintentos
```

- La clasificación por estado está en `HTTPError.Temporary`: 408 y 5xx son transitorios;
  401, 403 y 429 no (`internal/scraper/scraper.go:63-73`).
- El retardo inicial es el que fija el backend al construir el proveedor: 2 s, con 3
  reintentos (`app.go:195`, `app.go:204`); el retardo se duplica en cada intento
  (`internal/scraper/retry.go:148-155`).
- Los errores permanentes se registran y se devuelven sin reintentar
  (`internal/scraper/retry.go:139-143`); los transitorios se registran con el retardo que
  se va a esperar (`internal/scraper/retry.go:145-146`).
- Si se agotan los intentos con un fallo transitorio, el error final es
  `"máximos reintentos alcanzados: <causa>"` (`internal/scraper/retry.go:158`).
- Antes de devolver o registrar cualquier error, se enmascaran los valores de los
  parámetros de credencial (`internal/scraper/retry.go:130`, `internal/scraper/retry.go:62-72`).
- Un fallo de red o un tiempo de espera agotado no llevan clasificación propia: se
  tratan como transitorios (`internal/scraper/scraper.go:99-103`).

## Open questions

- El contador de cuota se incrementa antes de la llamada, así que una petición que
  falla por red consume cuota: ¿debe el contador moverse al recibir la respuesta?
  `TBD (owner: mantenedor del repositorio)`.
- Un 404 del proveedor también consume cuota, porque el contador se incrementa antes de
  la llamada: ¿debe un 404 liberar la cuota consumida?
  `TBD (owner: mantenedor del repositorio)`.
- La lectura de credenciales devuelve el secreto descifrado al frontend: ¿debe el
  enlace devolver un marcador en lugar del valor?
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Gestión de APIs de metadatos](README.md)
- [Modelo de datos](data.md)
- [Ciclo de vida del proveedor](states.md)
- [Catálogo de errores](../../operations/errors.md)
- [Guía de operación: cuota de proveedor agotada](../../operations/runbooks/cuota-de-proveedor-agotada.md)
- [Orquestación de scraping](../scraping-orchestration/README.md)
