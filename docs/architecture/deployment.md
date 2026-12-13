---
title: Despliegue
owner: TBD
sources:
  - .github/workflows/release.yml
  - .github/workflows/ci.yml
  - wails.json
  - main.go
verified: 3d3136e
status: current
---

# Despliegue

Nexus ROMs se entrega como binario de escritorio: no hay nada que desplegar en un
entorno de servidor. "Desplegar" significa publicar una versión compilada para los tres
sistemas operativos de destino.

```mermaid
flowchart TB
    dev["Desarrollador<br/>wails dev / wails build"] -->|"push a main"| ci["CI<br/>(gofmt, vet, test, -race, build del frontend)"]
    dev -->|"git tag v*"| rel["Build and Release<br/>(GitHub Actions)"]
    rel --> linux["nexus-roms-linux<br/>.zip / .tar.gz"]
    rel --> win["nexus-roms-windows<br/>.zip"]
    rel --> mac["nexus-roms-macos<br/>.zip (universal)"]
    linux --> user(("Usuario final"))
    win --> user
    mac --> user
```

| Entorno | Dónde se ejecuta | Lo despliega | Datos |
|---|---|---|---|
| Desarrollo | La máquina del desarrollador | `wails dev` (`wails.json`, `frontend:dev:watcher`) | Base de datos local de trabajo, `roms_renamer.db` |
| CI | GitHub Actions, `ubuntu-latest` | `.github/workflows/ci.yml` | Ninguno: el job de Go crea un `frontend/dist/index.html` de marcador de posición porque `main.go` embebe ese directorio |
| Publicación | GitHub Actions, `ubuntu-24.04`, `windows-latest`, `macos-latest` | `.github/workflows/release.yml` | Ninguno: el binario se distribuye sin datos |

## Flujo de publicación

1. Actualizar `version` en `wails.json` (actualmente `1.1.0`).
2. Crear y subir una etiqueta con prefijo `v` (`git tag v1.2.0 && git push origin v1.2.0`).
   El workflow `Build and Release` se dispara con `on: push: tags: - 'v*'`
   (`.github/workflows/release.yml`).
3. Cada matriz compila con `wails build -platform <linux/amd64|windows/amd64|darwin/universal>
   -clean -tags webkit2gtk_41` y publica un archivo comprimido por sistema
   (`.zip` y `.tar.gz` en Linux, `.zip` en Windows y macOS).
4. El CI de `pull_request` y de `push` a `main` es la puerta de calidad: `gofmt -l .`,
   `go vet ./...`, `go test ./...`, `go test -race ./...` y `npm run build` del frontend.

## Datos en la máquina del usuario

- La base de datos `roms_renamer.db` se crea en el directorio de trabajo del proceso
  (`app.go:74-78`); no se versiona ni se distribuye.
- Las credenciales de los proveedores se cifran con AES-GCM antes de guardarse
  (`internal/db/credentials.go:26-42`); ver [Clasificación de
  datos](../security/data-classification.md).

## Open questions

- ¿Se publica también una firma de los binarios o un checksum por artefacto? El workflow
  no lo hace hoy. `TBD (owner: mantenedor del repositorio)`.
- ¿Existe un canal de distribución estable además de las etiquetas? `TBD (owner: mantenedor
  del repositorio)`.
- ¿Se publica una versión firmada para macOS (notarización)? `TBD (owner: mantenedor del
  repositorio)`.

## Ver también

- [Despliegue y reversión](../operations/deploy-and-rollback.md)
- [Configuración](../operations/config.md)
- [Contenedores](c4-containers.md)
