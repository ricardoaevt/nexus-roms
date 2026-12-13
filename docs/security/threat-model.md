---
title: Modelo de amenazas (STRIDE)
owner: TBD
sources:
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
  - internal/scraper/retry.go
  - internal/scraper/scraper.go
  - internal/renamer/renamer.go
  - internal/crypto/crypto.go
  - internal/db/credentials.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Modelo de amenazas (STRIDE)

Las fronteras de confianza salen de [Contenedores](../architecture/c4-containers.md):
(1) Internet → aplicación, (2) aplicación → sistema de archivos, (3) aplicación → fichero
SQLite, (4) usuario → interfaz.

S Spoofing · T Tampering · R Repudiation · I Information disclosure · D Denial of service ·
E Elevation of privilege.

| Frontera | Amenaza (STRIDE) | Ejemplo | Mitigación en el código | Hueco / acción |
|---|---|---|---|---|
| Internet → aplicación | Spoofing | Un intermediario devuelve una respuesta falsa en nombre del proveedor | Se rechaza el cuerpo HTML y se exige JSON (`internal/scraper/screenscraper.go:249-251`); timeout de 30 s por petición | El certificado TLS no se ancla a una CA propia; se usa la de sistema |
| Internet → aplicación | Tampering | Metadatos manipulados: nombre o región falsos que acaban en el nombre del fichero | Solo se usan los campos del JSON parseado (`internal/scraper/screenscraper.go:249-283`) | No hay verificación de integridad ni firma de la respuesta |
| Internet → aplicación | Information disclosure | Las credenciales viajan en la URL (query string) | HTTPS a los proveedores; enmascarado de `devpassword`, `devid`, `ssid`, `apikey`, `api_key` y `password` en registros y errores (`internal/scraper/retry.go:14-16,20-50`) | La URL completa puede acabar en los registros intermedios del sistema o del proxy |
| Internet → aplicación | Denial of service | El proveedor responde 429 o se ralentiza | 429, 401 y 403 son errores permanentes: no se reintenta (`internal/scraper/scraper.go:60-70,88-104`); timeout de 30 s | Un proveedor lento ralentiza el escaneo hasta 30 s por fichero |
| Internet → aplicación | Elevation of privilege | `base_url` configurable: la configuración decide a qué host se envían las credenciales | Ninguna: la URL base se toma de la credencial guardada (`internal/scraper/screenscraper.go:197-199`, `internal/scraper/thegamesdb.go:45-47`) y se conserva al guardar los ajustes (`internal/db/credentials.go:50`) | Validar el host o exigir confirmación al cambiar `base_url` |
| Aplicación → sistema de archivos | Tampering | Sobrescribir un fichero existente al renombrar | La colisión no sobrescribe: el fichero va a `duplicados/` con su jerarquía original (`internal/renamer/renamer.go:311-317`) y el destino se comprueba antes de renombrar (`internal/renamer/renamer.go:201-213`, `:306-309`) | Queda una ventana entre la comprobación y `os.Rename`; el nombre del fichero destino se compone con metadatos externos: revisar que no permita salir del directorio raíz |
| Aplicación → sistema de archivos | Denial of service | Un fichero bloqueado por el sistema operativo | El error se registra, el fichero queda en estado `error` y el lote continúa (`app.go:414-424`) | Ninguno relevante |
| Aplicación → SQLite | Tampering | Modificar la base de datos local para alterar metadatos o estados | No hay firma ni MAC sobre la base de datos | Solo la aplicación debería escribir en el fichero; el permiso del sistema de ficheros es la única barrera |
| Aplicación → SQLite | Information disclosure | Leer el fichero `roms_renamer.db` para obtener rutas y metadatos | Solo las credenciales están cifradas (`internal/db/credentials.go:26-42`) | El resto del contenido (rutas personales, metadatos) es texto plano |
| Aplicación → SQLite | Elevation of privilege | Descifrar las credenciales con la clave del binario | Clave derivada de `crypto.GetKey()` (`internal/crypto/crypto.go:66-70`) | La clave está dentro del binario distribuido: ver [ADR 0001](../adr/0001-clave-de-cifrado-en-el-codigo.md) |
| Aplicación → SQLite | Repudiation | Alterar el estado de un fichero sin dejar rastro | `session_files.status` y `error_message` se actualizan en la misma operación que el renombrado (`app.go:460-469`) | El registro no incluye actor ni marca de tiempo propia |
| Usuario → interfaz | Repudiation | No queda rastro de qué ficheros se renombraron | El estado y la ruta nueva se guardan en `session_files` (`app.go:441-447`) y el renombrado se registra en el log (`app.go:472`) | No hay registro de auditoría con usuario y fecha fuera de la base de datos local |
| Proceso local | Elevation of privilege | Otro proceso del mismo usuario lee las credenciales en memoria o desofusca el binario | No hay nada: es un proceso sin aislamiento | Fuera del modelo de amenazas de la aplicación |

## Open questions

- ¿Se valida que el directorio de destino del renombrado permanezca dentro del directorio
  raíz de la sesión? El código compone el destino con la ruta relativa del fichero
  (`internal/renamer/renamer.go:234-248`); no se ha verificado el saneamiento de esa ruta.
  `TBD (owner: mantenedor del repositorio)`.
- ¿Se acepta que la clave de cifrado viaje en el binario o se planifica moverla al
  keyring del sistema? `TBD (owner: mantenedor del repositorio)`.
- ¿Se exige confirmación del usuario antes de enviar credenciales a una `base_url`
  distinta de la del proveedor? `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Autenticación y autorización](auth.md)
- [Clasificación de datos](data-classification.md)
- [ADR 0001](../adr/0001-clave-de-cifrado-en-el-codigo.md)
