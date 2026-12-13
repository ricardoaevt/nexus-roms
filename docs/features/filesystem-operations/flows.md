---
title: Flujos — Operaciones sobre el sistema de archivos
owner: TBD
sources:
  - internal/files/scanner.go
  - internal/files/hashing.go
  - internal/renamer/renamer.go
  - internal/orchestrator/orchestrator.go
  - app.go
verified: 3d3136e
status: current
---

# Flujos

Los flujos críticos de la feature. Cada diagrama describe un solo camino y sus ramas de
fallo.

## 1. Escaneo de un directorio con contenedores

El orquestador pide el escaneo una sola vez, al crear la sesión
(`internal/orchestrator/orchestrator.go:280`).

```mermaid
sequenceDiagram
    participant Orq as Orquestador
    participant Esc as Escáner
    participant Cont as Contenedor
    participant DB as session_files

    Orq->>Esc: ScanDirectory(rootPath)
    Esc->>Esc: Walk(rootPath) y salta los directorios llamados duplicados
    alt fichero con extensión de ROM
        Esc->>Esc: añade ScannedFile con su ruta relativa
    else contenedor .zip, .rar o .7z
        Esc->>Cont: listArchiveContents(path, relPath)
        alt el contenedor no se puede listar
            Cont-->>Esc: error
            Esc->>Esc: acumula el error
        else el contenedor se lista
            Cont-->>Esc: miembros con extensión de ROM
            Esc->>Esc: isValidArchiveCollection(miembros)
        end
    end
    Esc-->>Orq: ficheros escaneados y error acumulado
    alt hubo error y no se encontró ningún fichero
        Orq->>Orq: aborta la sesión con scan directory
    else sin error, o con ficheros encontrados
        Orq->>DB: AddFile por cada fichero escaneado
    end
```

**Rutas de fallo.**

- Un contenedor corrupto o de un formato no soportado no detiene el escaneo: su error se
  acumula y se devuelve junto con los ficheros encontrados
  (`internal/files/scanner.go:72`, `:86`). El orquestador lo escribe en el registro y
  solo aborta si no se encontró ningún fichero
  (`internal/orchestrator/orchestrator.go:281-288`).
- Un contenedor con un formato no soportado devuelve `formato no soportado: <ext>`
  (`internal/files/scanner.go:151`).

## 2. Descarte de un romset

El filtro decide si los miembros de un contenedor forman un juego o una recopilación
(`internal/files/scanner.go:92`). Solo se aplica a los contenedores: un ROM suelto nunca
se descarta.

```mermaid
sequenceDiagram
    participant Esc as Escáner
    participant Cont as Contenedor

    Esc->>Cont: listArchiveContents(path, relPath)
    Cont-->>Esc: n miembros con extensión de ROM
    Esc->>Esc: isValidArchiveCollection(miembros)
    alt n es 0
        Esc-->>Esc: se descarta el contenedor
    else n es 1
        Esc-->>Esc: se conserva el contenedor
    else n es mayor que 10
        Esc-->>Esc: se descarta el contenedor
    else entre 2 y 10
        Esc->>Esc: prefijo común y nombre más corto
        alt el prefijo tiene menos de 4 caracteres
            Esc-->>Esc: se descarta el contenedor
        else el prefijo es menor que el 30 % del nombre más corto
            Esc-->>Esc: se descarta el contenedor
        else
            Esc-->>Esc: se conserva el contenedor
        end
    end
```

**Rutas de fallo.** No hay ruta de fallo: el descarte es silencioso y no se propaga como
error. El motivo del descarte no llega a ninguna parte
(`internal/files/scanner.go:75`); el usuario no ve en la interfaz que un contenedor se
descartó.

## 3. Detección de colisión y renombrado a `duplicados/`

La interfaz llama a `ApplyRenaming` con los identificadores de las filas seleccionadas
(`app.go:341`).

```mermaid
sequenceDiagram
    participant UI as Interfaz
    participant App as app.go ApplyRenaming
    participant Ren as Renombrador
    participant Dis as Disco

    UI->>App: ApplyRenaming(ids)
    App->>Ren: RenameFileWithResult(rootPath, fila)
    Ren->>Dis: os.Stat(destino)
    alt el destino ya existe
        Ren->>Dis: os.MkdirAll(root/duplicados/jerarquía relativa)
        alt la carpeta no se puede crear
            Dis-->>Ren: error
            Ren-->>App: error al crear directorio de duplicados
        else la carpeta se crea
            Ren->>Dis: os.Stat(destino dentro de duplicados)
            alt el nombre ya existe en duplicados
                Ren->>Ren: añade el sufijo _sep_<hex>
            end
            Ren->>Dis: os.Rename(origen, destino en duplicados)
        end
    else el destino está libre
        Ren->>Dis: os.Rename(origen, destino)
    end
    alt el renombrado falló
        Ren-->>App: error
        App-->>UI: ErrorResult con el motivo y la fila queda en error
    else el renombrado funcionó
        Ren-->>App: RenameResult con la ruta nueva
        App-->>UI: la fila queda renombrada y con las rutas nuevas
    end
```

**Rutas de fallo.**

| Fallo | Mensaje | Dónde |
|---|---|---|
| No se pudo crear `duplicados/` | `error al crear directorio de duplicados: <causa>` | `internal/renamer/renamer.go:238` |
| El sistema operativo rechazó el cambio | `error al renombrar (posible bloqueo u origen faltante): <causa>` | `internal/renamer/renamer.go:251` |
| No se pudo calcular la ruta relativa | `error al calcular la ruta relativa del archivo renombrado: <causa>` | `internal/renamer/renamer.go:256` |
| La fila no tenía nombre nuevo | `el archivo no tiene un nuevo nombre validado` | `internal/renamer/renamer.go:180` |

Ninguno de estos fallos detiene el lote: cada uno se anota en el `ErrorResult` devuelto y
el siguiente fichero se sigue procesando (`app.go:415-425`). El catálogo completo está en
[Catálogo de errores](../../operations/errors.md).

## 4. Renombrado de un contenedor con sus miembros

Un contenedor se renombra como una unidad; sus miembros conservan su nombre interno
(`internal/renamer/renamer.go:189-199`).

```mermaid
sequenceDiagram
    participant App as app.go ApplyRenaming
    participant Ren as Renombrador
    participant Dis as Disco
    participant DB as session_files

    App->>Ren: RenameFileWithResult(rootPath, primer miembro)
    Ren->>Dis: os.Rename(pack.zip, Juego (USA).zip)
    Dis-->>Ren: renombrado
    Ren-->>App: ContainerPath = Juego (USA).zip
    App->>DB: UpdateFilePaths con el contenedor nuevo
    App->>App: guarda el par contenedor viejo y nuevo
    App->>App: siguiente miembro del mismo contenedor
    alt la aplicación ya renombró ese contenedor
        App->>DB: UpdateFilePaths con el contenedor nuevo
    else el renombrador lo detecta en el disco
        App->>Ren: RenameFileWithResult(rootPath, segundo miembro)
        Ren->>Dis: os.Stat(pack.zip) falla
        Ren->>Dis: os.Stat(Juego (USA).zip) tiene éxito
        Ren-->>App: AlreadyHandled = true
        App->>DB: UpdateFilePaths con el contenedor nuevo
    end
```

**Rutas de fallo.**

- Si el contenedor no existe ni con su nombre viejo ni con el nuevo, el `os.Rename`
  falla y el error es `error al renombrar (posible bloqueo u origen faltante)`
  (`internal/renamer/renamer.go:250-252`).
- La ruta relativa del contenedor nuevo puede fallar al calcularse:
  `error al calcular la ruta relativa del contenedor renombrado`
  (`internal/renamer/renamer.go:224`).
- Si la base de datos no se puede actualizar después del renombrado, el fichero **sí**
  queda renombrado en disco y el error se reporta aparte:
  `could not persist the new paths` (`app.go:464-465`).

## 5. Propuesta del nombre nuevo

Los metadatos los aporta el proveedor (ver
[api-management](../api-management/README.md)); aquí solo se ve cómo se convierte el
nombre propuesto.

```mermaid
sequenceDiagram
    participant Orq as Orquestador
    participant Ren as renamer.FormatName
    participant DB as session_files

    Orq->>Ren: FormatName(plantilla, TemplateData con los metadatos)
    Ren->>Ren: sustituye los tokens de la plantilla
    Ren->>Ren: elimina los grupos vacíos que dejan los tokens
    Ren->>Ren: normaliza espacios y recorta separadores
    Ren->>Ren: sanitizeName sustituye los caracteres no válidos
    alt falta el nombre del juego o el resultado queda vacío
        Ren->>Ren: usa el nombre original del fichero
    end
    Ren-->>Orq: nombre nuevo, sin extensión
    Orq->>DB: UpdateFileMetadata con new_name
```

**Rutas de fallo.**

- Si no hay ningún token con valor, el resultado es el nombre original del fichero; si
  tampoco lo hay, el resultado es una cadena vacía y el renombrado se rechaza con
  `el archivo no tiene un nuevo nombre validado`
  (`internal/renamer/renamer.go:125-128`, `:180`).
- La plantilla configurada se lee de la clave `naming_template` de la tabla `config`
  (`app.go:211`); si su lectura falla, el escaneo no arranca
  (ver [Configuración](../../operations/config.md)).

## 6. Cálculo del hash en una lectura

```mermaid
sequenceDiagram
    participant Orq as Orquestador
    participant Hash as internal/files/hashing.go
    participant Dis as Disco

    Orq->>Hash: HashFile(ruta) o HashCompressedFile(contenedor, miembro)
    alt ROM suelto
        Hash->>Dis: os.Open y lectura del fichero
    else miembro de un contenedor
        Hash->>Dis: abre el ZIP, RAR o 7Z y busca el miembro
    end
    Hash->>Hash: io.Copy hacia un io.MultiWriter con MD5, SHA1 y CRC32
    alt la lectura falla
        Dis-->>Hash: error
        Hash-->>Orq: error
    else la lectura termina
        Hash-->>Orq: FileHashes con las tres huellas
    end
```

**Rutas de fallo.**

- Un contenedor con un formato no soportado devuelve `formato no soportado: <ext>`
  (`internal/files/hashing.go:65`).
- Si el miembro no está en el contenedor, el error es
  `archivo <miembro> no encontrado en <formato>` (`internal/files/hashing.go:85`,
  `:112`, `:135`).
- Un fallo de lectura deja la fila en `error` con el mensaje del fallo
  (`internal/orchestrator/orchestrator.go:448-451`).

## Open questions

- ¿Debe el escaneo registrar en algún sitio los contenedores descartados como romsets y
  los errores de los contenedores ilegibles? Hoy solo van al registro de la aplicación
  (`internal/orchestrator/orchestrator.go:284`).
  `TBD (owner: mantenedor del repositorio)`.
- ¿Debe el renombrado verificar que el destino no existe justo antes de `os.Rename`? Hoy
  la comprobación es anterior y `os.Rename` sobrescribe en Unix
  (`internal/renamer/renamer.go:235`, `:250`).
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Operaciones sobre el sistema de archivos](README.md)
- [Datos](data.md)
- [Ciclo de vida del renombrado](states.md)
- [Catálogo de errores](../../operations/errors.md)
- [Guía: fallos de renombrado](../../operations/runbooks/fallos-de-renombrado.md)
- [Orquestación del scraping](../scraping-orchestration/README.md)
