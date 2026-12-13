---
title: Autenticación y autorización
owner: TBD
sources:
  - app.go
  - internal/db/credentials.go
  - internal/crypto/crypto.go
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Autenticación y autorización

Nexus ROMs **no tiene usuarios, ni registro, ni sesiones de usuario**. Es una aplicación
de escritorio que se ejecuta con los permisos de la cuenta del sistema operativo que la
lanza: ese es el único principal, y esa es la frontera de confianza real.

```mermaid
sequenceDiagram
    actor U as Usuario del sistema operativo
    participant App as Aplicación de escritorio
    participant DB as Base de datos local
    participant P as Proveedor de metadatos
    U->>App: introduce credenciales en Ajustes
    App->>App: cifra la contraseña y la clave (AES-GCM)
    App->>DB: guarda api_credentials (texto cifrado)
    App->>P: GET con devid + devpassword + ssid
    P-->>App: metadatos o 404
    U->>App: pausa, reanuda o detiene el escaneo
    App->>App: sin comprobación de permisos: el proceso ya tiene los del SO
```

## No hay matriz de roles

No existe el concepto de rol o permiso dentro de la aplicación: cualquier proceso que
consiga ejecutarse con el binario obtiene exactamente los mismos derechos sobre la
colección y sobre la base de datos local. Las decisiones que suelen atribuirse a un
"administrador" (qué carpeta escanear, qué credenciales usar, qué ficheros renombrar) las
toma la persona que tiene abierta la ventana.

| Operación | Requiere credenciales de proveedor | Comprobación |
|---|---|---|
| Elegir la carpeta de origen | No | Diálogo nativo del sistema (`app.go:276-280`) |
| Consultar la configuración | No | Lectura de la tabla `config` (`app.go:313-323`) |
| Guardar la configuración | No | Inserción o actualización en `config` (`app.go:306-311`) |
| Guardar credenciales | No | Cifrado y `UPSERT` en `api_credentials` (`app.go:282-297`) |
| Iniciar un escaneo | Sí, al menos un proveedor activo | Si no hay ninguno: `"no hay ningun proveedor de scraping activo…"` (`app.go:208`) |
| Pausar, reanudar o detener | No | Delegación al orquestador (`app.go:249-274`) |
| Renombrar los ficheros seleccionados | No | `ApplyRenaming` (`app.go:341-475`) |

## Credenciales de los proveedores

Son el único secreto del sistema. Se guardan cifradas y solo se descifran en el momento
de construir la petición.

| Proveedor | Campos que usa | Dónde se comprueba | En la petición |
|---|---|---|---|
| ScreenScraper | `username` (id de desarrollador), `password`, `api_key` (opcional, `ssid`) | `internal/db/credentials.go:26-42` (cifrado), `internal/scraper/screenscraper.go:206-213` | `devid`, `devpassword`, `ssid`, `softname`, `output=json` |
| TheGamesDB | `api_key` | `internal/db/credentials.go:26-42` (cifrado), `internal/scraper/thegamesdb.go:49` | `apikey` |

- La escritura cifra la contraseña y la clave con AES-256-GCM
  (`internal/crypto/crypto.go:13-32`); un valor vacío conserva el almacenado
  (`internal/db/credentials.go:48-49`), y la URL base también se conserva cuando llega
  vacía (`internal/db/credentials.go:50`).
- La lectura descifra ambos campos (`internal/db/credentials.go:79-95`) y el enlace
  `GetAPICredentials` los entrega al frontend, que los muestra en el formulario de
  Ajustes (`app.go:299`, `frontend/src/App.svelte:81-92`): el secreto en claro llega a la
  interfaz.
- En los registros y en los errores, los valores sensibles de la URL se sustituyen por
  `***` (`internal/scraper/retry.go:14-16,20-50`).

## Debilidades conocidas

- La clave de cifrado está **en el código fuente**, dentro del binario distribuido
  (`internal/crypto/crypto.go:66-70`): quien tenga el binario puede derivar la clave y
  descifrar la base de datos local. La decisión y su consecuencia están en
  [ADR 0001](../adr/0001-clave-de-cifrado-en-el-codigo.md).
- La URL base de cada proveedor es configurable (`internal/scraper/screenscraper.go:197-199`,
  `internal/scraper/thegamesdb.go:45-47`) y decide a qué host se envían las credenciales. Ver [Modelo de amenazas](../security/threat-model.md).

## Open questions

- ¿Debe la aplicación pedir confirmación del sistema operativo cuando se cambian las
  credenciales o la URL base? `TBD (owner: mantenedor del repositorio)`.
- ¿Se acepta que la aplicación no tenga control de acceso propio, delegando todo en la
  cuenta del sistema operativo? `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Clasificación de datos](data-classification.md)
- [Modelo de amenazas](threat-model.md)
- [ADR 0001](../adr/0001-clave-de-cifrado-en-el-codigo.md)
