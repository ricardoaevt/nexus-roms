---
title: Ejecución local
owner: TBD
sources:
  - go.mod
  - wails.json
  - frontend/package.json
  - Makefile
  - .github/workflows/ci.yml
  - .github/workflows/release.yml
verified: 3d3136e
status: current
---

# Ejecución local

Objetivo: desde un clon recién bajado hasta la aplicación en marcha.

## Requisitos previos

| Requisito | Versión | De dónde sale |
|---|---|---|
| Go | 1.24 o superior | `go.mod:3` |
| Node.js | 20 | `frontend/package.json` (Vite 6) y `.github/workflows/ci.yml` (`node-version: 20`) |
| Wails CLI v2 | última versión | `go install github.com/wailsapp/wails/v2/cmd/wails@latest` (README) |
| Dependencias de GTK/WebKit (solo Linux) | libgtk-3, libwebkit2gtk-4.1, libayatana-appindicator3, pkg-config | `.github/workflows/release.yml` (job *Linux dependencies*) |

> Nota sobre el compilador C: el README pide un "C Compiler" para SQLite, pero el driver
> del repositorio es `modernc.org/sqlite` (`go.mod:10`), que es Go puro y no necesita cgo.
> El paquete `build-essential` que instala el flujo de publicación corresponde a las
> dependencias del sistema del webview, no al driver de la base de datos.

## Pasos

```bash
# 1. Clonar y entrar al repositorio
git clone https://github.com/ricardoaevt/nexus-roms.git
cd nexus-roms

# 2. Instalar la CLI de Wails
go install github.com/wailsapp/wails/v2/cmd/wails@latest
export PATH=$PATH:$(go env GOPATH)/bin

# 3. Comprobar el entorno
wails doctor

# 4. Dependencias del frontend
cd frontend && npm install && cd ..

# 5. Arrancar en modo desarrollo (con recarga en caliente)
wails dev
```

Sin interfaz, basta con la suite de pruebas:

```bash
make test          # go test ./... -v
make race          # go test ./... -race -v
make coverage      # genera coverage.out
```

## Verificar

| Comprobación | Resultado esperado |
|---|---|
| `go build ./...` | Compila; el `//go:embed all:frontend/dist` de `main.go:15-16` exige que `frontend/dist` exista (el CI crea un `index.html` de marcador de posición) |
| `go test ./...` | Todos los paquetes en verde |
| `wails dev` | Abre la ventana "Nexus Roms Premium" (`main.go:46`) |
| En la ventana | Al arrancar aparece el fichero `roms_renamer.db` en el directorio de trabajo (`app.go:74-78`) |
| En **Ajustes** | Se pueden guardar credenciales y claves de configuración, y recuperarlas al reabrir la aplicación |

## Problemas frecuentes

| Síntoma | Causa | Solución |
|---|---|---|
| `pattern all:frontend/dist: no matching files found` | `main.go` embebe `frontend/dist` y esa carpeta no está versionada | `cd frontend && npm run build`, o crear `frontend/dist/index.html` como hace el CI |
| `wails: command not found` | El binario de Wails no está en el `PATH` | `export PATH=$PATH:$(go env GOPATH)/bin` |
| `pkg-config` no encuentra `webkit2gtk-4.0` | El sistema tiene la 4.1 | Copiar el `.pc` de la 4.1 al nombre de la 4.0, como hace el workflow de publicación |
| `SQLITE_BUSY` al escanear con muchos workers | Escrituras concurrentes sobre el mismo fichero | El DSN ya fija `busy_timeout(5000)` (`internal/db/db.go:37`); bajar `worker_count` si persiste |
| La aplicación arranca sin base de datos | Falló `db.InitDB` | El motivo está en el registro: `could not initialize the database` (`app.go:80`) |

## Ver también

- [Configuración](config.md)
- [Despliegue y reversión](deploy-and-rollback.md)
- [Contenedores](../architecture/c4-containers.md)
