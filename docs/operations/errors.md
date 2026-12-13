---
title: Catálogo de errores
owner: TBD
sources:
  - app.go
  - internal/db/db.go
  - internal/renamer/renamer.go
  - internal/scraper/scraper.go
  - internal/scraper/retry.go
  - main.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Catálogo de errores

Los fallos que la aplicación hace visibles. Todo lo que no puede devolverse al
frontend se escribe en el registro (`log/slog`), nunca se descarta en silencio.

| Mensaje o sentinel | Causa | Qué ve el usuario | ¿Reintentable? | Se lanza en |
|---|---|---|---|---|
| `database unavailable: <causa>` | La base de datos no se pudo inicializar al arrancar | Error devuelto por el método invocado; en la interfaz, el fallo de la acción | No, hay que corregir el arranque | `app.go:34-39` (`dbUnavailableError`) |
| `database unavailable: not initialized` | La base de datos nunca llegó a inicializarse (por ejemplo, `startup` no corrió) | Igual que el anterior | No | `app.go:38` |
| `base de datos no inicializada` | `ApplyRenaming` se invoca sin base de datos | Fila de error con `file_id` 0 y `filename` `System` | No | `app.go:347` |
| `could not initialize the database` | Falla la apertura o la migración del fichero SQLite | El registro de error; la aplicación arranca sin base de datos | No | `app.go:85` |
| `no hay ningun proveedor de scraping activo. Configura al menos uno en Settings` | Ningún proveedor tiene `is_active` a `true` | Error al pulsar "Iniciar" | No | `app.go:208` |
| `read naming template: <causa>` | Fallo de la base de datos al leer `naming_template` | Error al iniciar el escaneo | No | `app.go:213` |
| `read worker count: <causa>` | Fallo de la base de datos al leer `worker_count` | Error al iniciar el escaneo | No | `app.go:217` |
| `invalid worker count` | `worker_count` no es un entero | Solo el registro; se usa 4 | No | `app.go:221` |
| `scraper: unauthorized` | El proveedor rechazó las credenciales (401 o 403) | El fichero queda en `error` con el motivo en `error_message` | No, es permanente | `internal/scraper/scraper.go:23,60-70` |
| `scraper: quota exceeded` | El proveedor rechazó la petición por cuota o límite de peticiones (429) | El fichero queda en `error` con el motivo en `error_message`; en la siguiente ejecución vuelve a la cola | No, es permanente | `internal/scraper/scraper.go:26,60-70` |
| `scraper: monthly quota limit reached` | Se alcanzó el límite mensual configurado para el proveedor | Los ficheros quedan pendientes y el proveedor se marca como saturado; los que no se pudieron buscar quedan en `not_found` con el motivo en `error_message` | No, hasta el mes siguiente | `internal/scraper/scraper.go:30,242` |
| `el archivo no está listo para renombrarse (estado: <estado>)` | La fila no está en `found` ni en `error` | Fila de error de la tabla de resultados | No | `app.go:376-380` |
| `el archivo no tiene un nuevo nombre validado` | La fila no tiene `new_name` calculado | Fila de error de la tabla de resultados | No | `internal/renamer/renamer.go:247` |
| `error al renombrar (posible bloqueo u origen faltante): <causa>` | El sistema operativo rechazó el cambio de nombre | Fila de error con la causa; el lote continúa | Depende de la causa | `internal/renamer/renamer.go:335` |
| `error al crear directorio de duplicados: <causa>` | No se pudo crear `duplicados/` | Fila de error de la tabla de resultados | No | `internal/renamer/renamer.go:313` |
| `no se pudo comprobar el destino %q: %w` | `os.Stat` devolvió un error distinto de "no existe" al comprobar el destino (por ejemplo, un permiso denegado) | Fila de error de la tabla de resultados; el renombrado se aborta y el fichero conserva su nombre | No | `internal/renamer/renamer.go:210` (`destinoExiste`) |
| `no se pudo encontrar un nombre libre para el duplicado %q tras %d intentos` | En los 100 intentos no se encontró ningún nombre libre dentro de `duplicados/` | Fila de error de la tabla de resultados; el fichero conserva su nombre original | No | `internal/renamer/renamer.go:233-234` (`rutaDuplicadaLibre`) |
| `error al calcular la ruta relativa del archivo renombrado: <causa>` | No se pudo resolver la ruta nueva | Fila de error de la tabla de resultados | No | `internal/renamer/renamer.go:340` |
| `error al calcular la ruta relativa del contenedor renombrado: <causa>` | No se pudo resolver la ruta nueva del contenedor | Fila de error de la tabla de resultados | No | `internal/renamer/renamer.go:291` |
| `no se encontró la sesión de la fila: <causa>` | La sesión propietaria de la fila no existe | Fila de error de la tabla de resultados | No | `app.go:396` |
| `could not persist the new paths: <causa>` | No se pudieron guardar las rutas nuevas | Fila de error; el fichero sí quedó renombrado en disco | No | `app.go:465` |
| `could not persist the rename result: <causa>` | No se pudo guardar el estado `renamed` | Fila de error | No | `app.go:468` |
| `could not read the latest session` | Fallo de lectura de `sessions` | Solo el registro | No | `app.go:116` |
| `could not read the progress of the session` | Fallo al calcular el avance de una sesión | Solo el registro; los contadores devuelven 0 | No | `app.go:129` |
| `could not update the status of the session` | Fallo al marcar la sesión anterior como `completed` | Solo el registro | No | `app.go:180` |
| `invalid NEXUS_LOG_LEVEL "<valor>", the level of the log stays INFO` | La variable de entorno del nivel de registro no es válida | Aviso en la salida de error; el nivel sigue siendo `info` | No | `main.go:29-32` |
| `the application could not start` | Wails no pudo arrancar la ventana | La aplicación termina con código de error | No | `main.go:61` |

## Notas

- Un **404 del proveedor no es un error** en los dos proveedores: la búsqueda por hash o por
  nombre devuelve `(nil, nil)` y el fichero pasa a `not_found`
  (`internal/scraper/screenscraper.go:243-246`, `internal/scraper/thegamesdb.go:77-82`).
- **Un fallo del proveedor y un juego desconocido son cosas distintas.** Si ningún
  proveedor identifica el fichero y alguno falló, el fichero queda en `error` con el
  motivo en `error_message` (`no se pudo buscar en <proveedor>: <motivo>`); `not_found`
  queda para el juego que ningún proveedor conoce y para el límite mensual local
  (`internal/orchestrator/orchestrator.go:655-676`).
- **El destino del renombrado se comprueba antes de renombrar.** Solo "no existe" significa
  destino libre: cualquier otro error aborta el renombrado en vez de sobrescribir el
  fichero que ya está ahí (`internal/renamer/renamer.go:201-213`).
- **El sufijo `_sep_<hex>` de los duplicados es único**: usa los nanosecondos completos y
  nunca se repite, y el destino se vuelve a comprobar antes de cada intento
  (`internal/renamer/renamer.go:182-235`).
- Los errores transitorios (red caída, tiempo de espera agotado) sí se reintentan: hasta 3
  veces con retardo exponencial desde 2 s (`internal/scraper/retry.go:112-159`).
- Los errores permanentes (401, 403, 429) no se reintentan
  (`internal/scraper/scraper.go:60-70,90-104`).
- `GetConfigValue` no puede devolver un error: si la lectura falla, devuelve el valor por
  defecto del llamador y escribe el fallo en el registro (`app.go:313-323`).

## Ver también

- [Guía: cuota de proveedor agotada](runbooks/cuota-de-proveedor-agotada.md)
- [Guía: fallos de renombrado](runbooks/fallos-de-renombrado.md)
- [Configuración](config.md)
