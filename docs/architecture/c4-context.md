---
title: Contexto del sistema (C4 nivel 1)
owner: TBD
sources:
  - app.go
  - main.go
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
  - internal/files/scanner.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Contexto del sistema

Nexus ROMs es una aplicación de escritorio para coleccionistas de ROMs: recorre un
directorio local, identifica cada ROM contra servicios de metadatos externos, propone un
nombre nuevo a partir de una plantilla y renombra los ficheros que el usuario selecciona.
Todo ocurre en la máquina del usuario; la aplicación no publica ningún servicio y no
gestiona cuentas propias.

```mermaid
flowchart LR
    user(["Coleccionista de ROMs<br/>Usa la aplicación de escritorio"])
    system["<b>Nexus ROMs</b><br/>Identifica y renombra una colección de ROMs"]
    ss["ScreenScraper<br/>(externo)"]
    tgdb["TheGamesDB<br/>(externo)"]
    disk[("Colección de ROMs<br/>(disco local)")]

    user -->|"Selecciona una carpeta y aprueba el renombrado"| system
    system -->|"Consulta metadatos por hash o por nombre (HTTPS)"| ss
    system -->|"Consulta metadatos por hash o por nombre (HTTPS)"| tgdb
    system -->|"Lee y renombra ficheros"| disk
```

| Actor o sistema | Rol | Integración | Proprietario |
|---|---|---|---|
| Coleccionista de ROMs | Usuario único de la aplicación: elige la carpeta de origen, configura credenciales y decide qué ficheros se renombran | Aplicación de escritorio (Wails) | — |
| ScreenScraper | Proveedor de metadatos; responde a consultas por MD5 y por nombre | HTTPS, autenticación por `devid` + `devpassword` (+ `ssid`) | Externo |
| TheGamesDB | Proveedor de metadatos; responde a consultas por SHA1 y por nombre | HTTPS, autenticación por `apikey` | Externo |
| Colección de ROMs | Ficheros que el usuario quiere identificar y renombrar | Sistema de archivos local, escritura de ficheros | El usuario |

## Límites

- La aplicación no tiene usuarios, ni registro, ni sesión de usuario: el único principal
  es la cuenta del sistema operativo que la ejecuta (ver [Autenticación y
  autorización](../security/auth.md)).
- La aplicación nunca escribe fuera del directorio de la colección ni del directorio de
  trabajo donde se crea la base de datos local (`app.go:74-78`).
- Las llamadas salientes son únicamente a los dos proveedores de metadatos
  (`internal/scraper/screenscraper.go:196`, `internal/scraper/thegamesdb.go:44`), y la URL
  base de cada proveedor puede sobrescribirse desde la configuración de credenciales
  (`internal/scraper/screenscraper.go:197-199`, `internal/scraper/thegamesdb.go:45-47`).

## Ver también

- [Contenedores (C4 nivel 2)](c4-containers.md)
- [Glosario](../glossary.md)
- [Clasificación de datos](../security/data-classification.md)
