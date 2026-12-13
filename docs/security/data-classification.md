---
title: Clasificación de datos
owner: TBD
sources:
  - internal/db/migrations/001_initial_schema.sql
  - internal/db/credentials.go
  - internal/crypto/crypto.go
  - internal/scraper/scraper.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Clasificación de datos

Clases usadas: **público** · **interno** · **personal (PII)** · **restringido**
(credenciales, claves).

| Dato | Clase | Dónde vive | Quién lo lee | Cifrado en reposo / en tránsito | Retención |
|---|---|---|---|---|---|
| Contraseña de ScreenScraper | restringido | `api_credentials.password` | El proceso; también llega descifrada a la interfaz, que la vuelve a mostrar en el formulario | En reposo: AES-256-GCM (`internal/crypto/crypto.go:13-32`). En tránsito: HTTPS al proveedor | Hasta que el usuario la sustituya |
| Clave de API (`ssid` de ScreenScraper, `apikey` de TheGamesDB) | restringido | `api_credentials.api_key` | El proceso; también llega descifrada a la interfaz por el mismo camino | Igual que la contraseña | Igual que la contraseña |
| Clave de cifrado AES de la aplicación | restringido | Literal de 32 bytes en el binario (`internal/crypto/crypto.go:66-70`) | Cualquiera que tenga el binario | No aplica: está en claro en el código | Por siempre, mientras exista el binario |
| Identificador de desarrollador de ScreenScraper (`username`) | personal | `api_credentials.username` | El proceso y el proveedor | En reposo: texto plano; en tránsito: HTTPS | Con la credencial |
| Rutas absolutas y relativas de los ficheros de la colección | personal | `sessions.root_path`, `session_files.relative_path`, `session_files.container_path` | El proceso y el usuario | En reposo: texto plano en el fichero SQLite; en tránsito: nunca sale de la máquina | Sin política de borrado: `TBD (owner: mantenedor del repositorio)` |
| Metadatos del juego (nombre, región, año, compañía, comentario) | interno | `session_files.name_metadata`, `region_metadata`, `year_metadata`, `company_metadata`, `new_name` | El proceso y el usuario | Texto plano | Sin política de borrado: `TBD (owner: mantenedor del repositorio)` |
| Huellas MD5, SHA1 y CRC32 | interno | `session_files.hash_md5`, `hash_sha1`, `hash_crc32` | El proceso y los proveedores (el hash se envía al proveedor) | Texto plano; el hash viaja por HTTPS | Sin política de borrado: `TBD (owner: mantenedor del repositorio)` |
| Contadores de uso de la API | interno | `config` con las claves `api_tracker_<proveedor>` | El proceso y el usuario | Texto plano | Se reinician cada mes natural (`internal/scraper/scraper.go:190-198`) |
| Registros de la aplicación | interno | Salida de error estándar (`log/slog`) | El usuario y quien lea la consola | Texto plano; los parámetros sensibles se enmascaran (`internal/scraper/retry.go:14-16,20-50`) | Hasta que el terminal se cierre |
| Contenido de los ROMs | personal | Los ficheros del usuario, en disco | El usuario y el proceso | Fuera del alcance de la aplicación: no se cifran ni se transmiten | La que el usuario aplique |

## Reglas

1. Ningún dato sale de la máquina salvo las peticiones a los proveedores de metadatos
   (hash, nombre de fichero y credenciales) y el nombre del fichero renombrado.
2. Las credenciales son las únicas columnas cifradas; el resto del contenido de la base
   de datos local es texto plano, porque el fichero SQLite no está cifrado.
3. El enlace `GetAPICredentials` descifra la contraseña y la clave de API y las devuelve
   al frontend (`app.go:299` → `internal/db/credentials.go:68-95`), que las muestra en el
   formulario de Ajustes (`frontend/src/App.svelte:81-92`). El secreto sale del
   almacenamiento cifrado y cruza el puente de Wails hacia la interfaz: el cifrado protege
   el fichero de la base de datos, no el proceso.
4. El nivel de clasificación delata el hecho de que la clave de cifrado viaja dentro del
   binario: la protección real de las credenciales es el permiso de lectura del fichero
   `roms_renamer.db` en el sistema de ficheros.
5. La URL base de un proveedor se conserva cuando el valor recibido está vacío
   (`internal/db/credentials.go:50`): guardar los ajustes no borra la URL configurada a
   mano, que es la que decide a qué host se envían las credenciales.

## Open questions

- ¿El fichero `roms_renamer.db` debería cifrarse entero (SQLCipher) en lugar de cifrar
  solo dos columnas? `TBD (owner: mantenedor del repositorio)`.
- ¿Qué política de retención se aplica a las sesiones antiguas y a sus ficheros? El
  código marca la sesión anterior como `completed` pero no borra sus filas
  (`app.go:176-183`). `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Autenticación y autorización](auth.md)
- [Modelo de amenazas](threat-model.md)
- [Glosario](../glossary.md)
