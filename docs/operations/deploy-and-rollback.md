---
title: Despliegue y reversión
owner: TBD
sources:
  - .github/workflows/release.yml
  - .github/workflows/ci.yml
  - wails.json
  - internal/db/db.go
  - internal/db/migrations/001_initial_schema.sql
  - internal/db/migrations/002_attempts.sql
verified: 3d3136e
status: current
---

# Despliegue y reversión

## Publicar una versión

1. Actualizar `version` en `wails.json` (valor actual: `1.1.0`).
2. Fusionar el cambio en `main`: el workflow `CI` corre `gofmt -l .`, `go vet ./...`,
   `go test ./...`, `go test -race ./...` y `npm run build`.
3. Crear la etiqueta y subirla:

   ```bash
   git tag v1.2.0
   git push origin v1.2.0
   ```

4. `Build and Release` (`.github/workflows/release.yml`) compila para `linux/amd64`,
   `windows/amd64` y `darwin/universal`, y publica `nexus-roms-linux.zip`,
   `nexus-roms-linux.tar.gz`, `nexus-roms-windows.zip` y `nexus-roms-macos.zip` en la
   página de releases.

## Verificar la publicación

| Comprobación | Cómo |
|---|---|
| El workflow terminó en verde | La pestaña *Actions* del repositorio |
| Los artefactos existen | La página de releases contiene los cuatro ficheros |
| El binario arranca | Ejecutarlo en la máquina destino; debe abrir la ventana y crear `roms_renamer.db` en el directorio de trabajo (`app.go:74-78`) |
| La base de datos del usuario sobrevive | Arrancar con la base de datos anterior y comprobar que las sesiones siguen ahí (`internal/db/db.go:53-57` ejecuta la migración inicial en cada arranque) |

## Revertir

No hay nada desplegado en un servidor: la reversión es elegir otra versión.

1. **Volver a una versión anterior**: descargar el artefacto de una release previa e
   instalarlo. Es la vía más rápida y segura; no toca los datos del usuario.
2. **Revertir una release publicada**: volver al commit anterior y volver a publicar con
   una etiqueta nueva (`v1.1.1`), porque las etiquetas ya publicadas no se mueven.
3. **Revertir el esquema**: no hay migraciones de bajada. El arranque ejecuta siempre
   `migrations/001_initial_schema.sql` (`internal/db/db.go:53-57`) y aplica
   `migrations/002_attempts.sql` solo si falta la columna `attempts`
   (`internal/db/db.go:69-84`). Una versión anterior de la aplicación que no conozca esa
   columna sigue funcionando: la ignora. Para volver al estado anterior de los datos hay
   que restaurar una copia del fichero `roms_renamer.db`, que el usuario no tiene
   automatizada. `TBD (owner: mantenedor del repositorio)`.
4. **Situación extrema**: borrar `roms_renamer.db` reinicia el estado (sesiones,
   ficheros, contadores) y las credenciales cifradas quedan ilegibles para esa base de
   datos; hay que volver a introducirlas. Solo con el consentimiento del usuario.

## Riesgos de la reversión

- Los datos del usuario (sesiones, ficheros identificados, contadores de cuota) viven
  fuera del repositorio: una reversión del binario no los restaura.
- La clave de cifrado de las credenciales está en el binario: una versión con otra clave
  no leería las credenciales cifradas por la anterior. Hoy es la misma clave en todas las
  versiones (`internal/crypto/crypto.go:66-70`), pero el cambio sería incompatible.
  Ver [ADR 0001](../adr/0001-clave-de-cifrado-en-el-codigo.md).

## Ver también

- [Despliegue](../architecture/deployment.md)
- [Ejecución local](local-setup.md)
- [Requisitos no funcionales](../architecture/nfr.md)
