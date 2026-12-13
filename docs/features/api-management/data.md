---
title: "Gestión de APIs de metadatos: modelo de datos"
owner: TBD
sources:
  - internal/db/migrations/001_initial_schema.sql
  - internal/db/credentials.go
  - internal/db/config.go
  - internal/db/db.go
  - internal/crypto/crypto.go
  - internal/scraper/scraper.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Modelo de datos

## Fuente de verdad

El esquema de la base de datos local está en la migración
`internal/db/migrations/001_initial_schema.sql`, embebida en el binario y ejecutada al
abrir la base de datos (`internal/db/db.go:14-16`, `internal/db/db.go:50-61`). Los
diagramas y las tablas de este documento se derivan de ese fichero y del código que
escribe en él; no hay un generador que los produzca.

De las dos tablas que usa esta feature, `api_credentials` está definida en la migración
inicial y las claves de cuota y contador son filas de la tabla `config`, también de la
migración inicial (`internal/db/migrations/001_initial_schema.sql:2-6`,
`internal/db/migrations/001_initial_schema.sql:38-47`).

## Diagrama

```mermaid
erDiagram
    API_CREDENTIALS {
        TEXT provider PK "screenscraper o thegamesdb"
        TEXT username "id de desarrollador, en claro"
        TEXT password "cifrado AES-256-GCM, en base64"
        TEXT api_key "cifrado AES-256-GCM, en base64"
        TEXT base_url "URL base alternativa"
        INTEGER is_active "0 inactivo, 1 activo"
        INTEGER search_by_hash "0 no, 1 si"
        INTEGER search_by_name "0 no, 1 si"
    }
    CONFIG {
        TEXT key PK "api_tracker_proveedor o quota_limit_proveedor"
        TEXT value "JSON del contador o entero del limite"
        DATETIME updated_at "CURRENT_TIMESTAMP"
    }
```

`API_TRACKER` y `QUOTA_LIMIT` no son tablas: son las **filas** de `CONFIG` que se
escriben en dos momentos distintos. La tabla completa de claves de `config` está en
[Configuración](../../operations/config.md); aquí solo se detallan las dos que pertenecen
a esta feature.

## Diccionario: `api_credentials`

Una fila por proveedor; la clave primaria es `provider`
(`internal/db/migrations/001_initial_schema.sql:38-47`).

| Campo | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `provider` | `TEXT` (clave primaria) | Identificador del proveedor al que pertenece la fila | `screenscraper` o `thegamesdb`: los dos que el backend construye al iniciar un escaneo (`app.go:190`, `app.go:199`). El esquema no restringe el texto (`internal/db/migrations/001_initial_schema.sql:39`) | El usuario, a través de `SaveAPICredentials` (`app.go:282-297`) |
| `username` | `TEXT` | Identificador de desarrollador de ScreenScraper; viaja como `devid` en la petición. **En claro** | Texto libre. Si está vacío, el cliente devuelve el error `screenscraper: devid (Username) no configurado en Settings` y no llama a nadie (`internal/scraper/screenscraper.go:203-205`) | El usuario (`app.go:282-297`) |
| `password` | `TEXT` | Contraseña del desarrollador de ScreenScraper; viaja como `devpassword`. **Cifrada** | Texto cifrado en base64: `base64(nonce || GCM(nonce, texto))` (`internal/crypto/crypto.go:13-32`). Una cadena vacía significa "no hay credencial almacenada" | La aplicación, que la cifra antes de insertar (`internal/db/credentials.go:25-32`) |
| `api_key` | `TEXT` | Clave de API: `ssid` en ScreenScraper y `apikey` en TheGamesDB. **Cifrada** | Texto cifrado en base64, con el mismo formato que `password` (`internal/crypto/crypto.go:13-32`) | La aplicación, que la cifra antes de insertar (`internal/db/credentials.go:34-41`) |
| `base_url` | `TEXT` | URL base que sustituye a la del proveedor cuando no está vacía | URL absoluta. Vacío significa que se usa la del código: `https://www.screenscraper.fr/api2/jeuInfos.php` (`internal/scraper/screenscraper.go:196`) o `https://api.thegamesdb.net/v1` (`internal/scraper/thegamesdb.go:44`) | El usuario (`app.go:282-297`). La interfaz envía la URL que leyó con las credenciales (`frontend/src/App.svelte:94`, `:103`, `:203-204`) |
| `is_active` | `INTEGER` | Si el proveedor entra en la ejecución | `0` (inactivo) o `1` (activo). El esquema declara `1` como valor por defecto (`internal/db/migrations/001_initial_schema.sql:44`) | El usuario (`app.go:282-297`) |
| `search_by_hash` | `INTEGER` | Si el proveedor participa en la búsqueda por hash | `0` o `1`; valor por defecto `1` en el esquema (`internal/db/migrations/001_initial_schema.sql:45`) | El usuario (`app.go:282-297`) |
| `search_by_name` | `INTEGER` | Si el proveedor participa en la búsqueda por nombre | `0` o `1`; valor por defecto `1` en el esquema (`internal/db/migrations/001_initial_schema.sql:46`) | El usuario (`app.go:282-297`) |

### Semántica del `UPSERT`

`SaveCredentials` inserta la fila y, si el proveedor ya existe, la actualiza
(`internal/db/credentials.go:43-54`):

- `username`, `is_active`, `search_by_hash` y `search_by_name` se sobrescriben siempre con
  el valor recibido.
- `password`, `api_key` y `base_url` **se conservan** cuando el valor recibido es la
  cadena vacía (`internal/db/credentials.go:48-50`): así la interfaz puede guardar el resto
  de los ajustes sin volver a escribir el secreto ni borrar la URL base configurada a mano
  (`frontend/src/App.svelte:203-204`).

> Inferred: la interfaz carga la contraseña **descifrada** en el formulario
> (`frontend/src/App.svelte:93`) y la vuelve a enviar al guardar
> (`frontend/src/App.svelte:203`), de modo que el valor guardado se re-cifra en cada
> guardado. La rama que conserva el valor cifrado anterior (campo vacío) no la ejecuta
> la interfaz actual: el caso de uso real es el de una API o un script que guarde solo
> una parte de la credencial.

## Diccionario: claves de configuración de esta feature

`<proveedor>` es `screenscraper` o `thegamesdb` (`internal/scraper/scraper.go:148-151`).
Ambas claves se leen y escriben con `GetConfigWithError` y `SaveConfig`
(`internal/db/config.go:15-48`).

| Clave | Tipo | Significado | Valores válidos | Quién lo escribe |
|---|---|---|---|---|
| `api_tracker_<proveedor>` | `TEXT` | Contador de peticiones del mes en curso al proveedor | JSON `{"Period":"YYYY-MM","Count":N}`. `Period` es el mes natural (`internal/scraper/scraper.go:254`); `Count` es el número de peticiones enviadas | Solo la aplicación: `incrementAPIUsage` lo escribe tras cada petición aceptada (`internal/scraper/scraper.go:253-281`). Nunca el usuario |
| `quota_limit_<proveedor>` | `TEXT` | Tope mensual de peticiones al proveedor | Entero no negativo escrito como texto. `0` significa sin límite: la comprobación es `limit > 0` (`internal/scraper/scraper.go:240`). Un valor que no es un entero, o que es negativo, se avisa en el registro y se ignora, de modo que el proveedor queda sin límite (`internal/scraper/scraper.go:207-215`) | El usuario, en **Ajustes** (`frontend/src/App.svelte:201-202`) |

### Detalles del contador

- El contador **no se crea hasta la primera petición**: `monthlyUsage` pide la clave con
  el valor por defecto `"{}"`, y un `Period` vacío no coincide con el mes actual, así que
  el consumo se lee como 0 (`internal/scraper/scraper.go:175-191`).
- El contador **se reinicia solo** cuando el mes natural guardado no coincide con el
  actual: en ese caso `Period` pasa al mes actual y `Count` vuelve a 1
  (`internal/scraper/scraper.go:266-268`).
- La lectura y la escritura del contador son una operación única, protegida por
  `quotaMu`, para que dos workers no pierdan incrementos ni gasten la última petición
  del mes a la vez (`internal/scraper/scraper.go:156`, `internal/scraper/scraper.go:225-245`).
- Un valor que no sea JSON válido hace fallar la lectura del contador y, con ella, la
  petición: el error se propaga al llamador (`internal/scraper/scraper.go:185-187`).

> Inferred: el formato JSON del contador (`Period` y `Count`) se conserva por
> compatibilidad con lo ya escrito en la base de datos; el comentario del código lo
> declara explícitamente (`internal/scraper/scraper.go:250-252`).

## Clasificación de los datos de esta feature

| Dato | Clase | Cifrado en reposo | Referencia |
|---|---|---|---|
| `api_credentials.password` | restringido | Sí, AES-256-GCM | [Clasificación de datos](../../security/data-classification.md) |
| `api_credentials.api_key` | restringido | Sí, AES-256-GCM | [Clasificación de datos](../../security/data-classification.md) |
| `api_credentials.username` | personal | No, texto plano | [Clasificación de datos](../../security/data-classification.md) |
| `api_tracker_<proveedor>` | interno | No, texto plano | [Clasificación de datos](../../security/data-classification.md) |

## Open questions

- `api_credentials` no tiene marca de tiempo de modificación, a diferencia de `config`
  (`updated_at`): ¿debe añadirse una columna `updated_at` para saber cuándo se
  cambiaron las credenciales? `TBD (owner: mantenedor del repositorio)`.
- `base_url` se guarda tal cual y decide a qué host se envían las credenciales
  (`internal/scraper/screenscraper.go:196-199`): ¿debe validarse contra una lista de
  hosts conocidos? `TBD (owner: mantenedor del repositorio)`.
- El límite mensual se compara con un contador que solo cuenta las peticiones de esta
  aplicación: ¿debe el contador distinguir las peticiones por hash de las peticiones por
  nombre? `TBD (owner: mantenedor del repositorio)`.
- El valor por defecto del esquema (`is_active`, `search_by_hash` y `search_by_name` en
  `1`) no se usa nunca, porque `SaveCredentials` escribe siempre las tres columnas de
  forma explícita (`internal/db/credentials.go:55-64`): ¿se conserva el valor por defecto
  del esquema? `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Gestión de APIs de metadatos](README.md)
- [Configuración](../../operations/config.md)
- [Clasificación de datos](../../security/data-classification.md)
- [ADR 0001: la clave de cifrado vive en el código](../../adr/0001-clave-de-cifrado-en-el-codigo.md)
