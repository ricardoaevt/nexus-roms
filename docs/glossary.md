---
title: Glosario
owner: TBD
sources:
  - app.go
  - internal/**/*.go
  - openspec/specs/**
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Glosario

Los términos que usa el código y la interfaz. Cada entrada apunta al lugar donde el
término se define o se aplica; los documentos no vuelven a definirlos.

| Término | Significado | No confundir con | En el código |
|---|---|---|---|
| ROM | Fichero de juego con extensión reconocida (.nes, .sfc, .md, …) | Un archivo comprimido que contiene ROMs | `internal/files/scanner.go:16-20` (lista de extensiones) |
| Contenedor | Archivo comprimido (.zip, .rar, .7z) que se renombra como una unidad | El miembro: cada ROM dentro del contenedor | `internal/files/scanner.go:22-24` |
| Miembro | ROM contenida dentro de un contenedor; conserva su nombre interno al renombrar el contenedor | El contenedor, que es lo que se renombra en disco | `internal/renamer/renamer.go:186-212` |
| Romset | Colección de ROMs sin relación entre sí dentro de un contenedor; se descarta durante el escaneo cuando sus miembros tienen nombres base distintos | Un juego con varios discos o DLCs, que sí se procesa: con más de diez miembros se conserva si todos comparten el nombre base normalizado | `internal/files/scanner.go:98-134` (`isValidArchiveCollection`), `:136-155` (`shareSingleBaseName`) |
| Hash | Huella de un fichero calculada en streaming: MD5, SHA1 y CRC32 en una sola lectura | El nombre nuevo del fichero | `internal/files/hashing.go:36-52` |
| Plantilla de nombres | Patrón con tokens que produce el nombre nuevo de un fichero | El nombre original del fichero | `internal/renamer/renamer.go:93-97` |
| Token de plantilla | Marcador `{Name}`, `{Region}`, … que se sustituye por un dato de los metadatos | Una variable de entorno | `internal/renamer/renamer.go:103-113` |
| Duplicado | Fichero cuyo nombre destino ya existe; se mueve a `duplicados/` en lugar de sobrescribirse, con un sufijo `_sep_<hex>` único si el nombre también está ocupado ahí | Un fichero con el mismo contenido en otra carpeta | `internal/renamer/renamer.go:301-332`, `:182-235` |
| Sesión | Ejecución de escaneo sobre un directorio raíz, con su estado y sus ficheros | La aplicación o el proceso | `internal/db/sessions.go` |
| Fichero de sesión | Fila que representa un ROM dentro de una sesión, con su estado y sus metadatos | El fichero del disco | `internal/db/migrations/001_initial_schema.sql:18-35` |
| Identificación | Búsqueda de los metadatos de un ROM en los proveedores activos, por hash o por nombre | El renombrado, que es una fase posterior | `internal/orchestrator/orchestrator.go:471-539` |
| Proveedor | Servicio externo de metadatos: ScreenScraper o TheGamesDB | Un proveedor de claves o un reseller | `internal/scraper/scraper.go:148-151` |
| Cuota mensual | Tope de peticiones por proveedor y mes natural; al alcanzarlo el proveedor deja de llamarse | El limitador de tasa, que regula los toques por segundo | `internal/scraper/scraper.go:202-215` |
| Contador de uso | Peticiones acumuladas del proveedor en el mes actual, persistido en `config` | La cuota, que es el límite | `internal/scraper/scraper.go:176-198` |
| Limitador de tasa | Depósito de tokens compartido por los workers que regula las peticiones por segundo a los proveedores | El número de workers en paralelo | `internal/orchestrator/orchestrator.go:66-126` |
| Estado de un fichero | `pending`, `hashing`, `scraping`, `found`, `not_found`, `renamed` o `error` | El estado de la sesión | `internal/db/migrations/001_initial_schema.sql:33` |
| Error de renombrado | Resultado con `file_id`, `filename` y `reason` que describe por qué un fichero no se renombró | Un error de Go sin contexto de fichero | `app.go:335-339` |
| Enlace de Wails | Método exportado de `App` que el frontend invoca a través del puente web | Una ruta HTTP | `app.go` (métodos `func (a *App)`) |
| Evento `progress` | Único evento que el backend emite hacia el frontend durante un escaneo | Una llamada de vuelta del frontend | `app.go:227` |
