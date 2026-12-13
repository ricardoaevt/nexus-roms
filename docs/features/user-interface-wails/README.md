---
title: Interfaz de escritorio (Wails)
owner: TBD
sources:
  - frontend/src/App.svelte
  - frontend/src/main.js
  - frontend/src/style.css
  - frontend/index.html
  - frontend/vite.config.js
  - frontend/package.json
  - frontend/wailsjs/go/main/App.d.ts
  - frontend/wailsjs/go/models.ts
  - frontend/wailsjs/runtime/runtime.js
  - app.go
  - main.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Interfaz de escritorio (Wails)

El **panel de control** de Nexus ROMs: la única superficie con la que el usuario habla con
la aplicación. Es una ventana de escritorio (1024×768, `main.go:48-49`) construida con
Svelte 5 sobre el puente de Wails, embebida en el binario (`main.go:15-16`,
`//go:embed all:frontend/dist`).

Todo el **comportamiento** de la interfaz vive en un solo componente:
`frontend/src/App.svelte` (777 líneas). El resto es el punto de entrada
(`frontend/src/main.js`), la hoja de estilos (`frontend/src/style.css`) y el HTML
(`frontend/index.html`). No hay router, ni store global, ni librerías de estado: el
componente declara sus variables reactivas, importa los métodos del backend y escucha el
evento `progress`.

## Qué hace

- **Elige la carpeta de ROMs** de trabajo con el diálogo nativo del sistema
  (`SelectDirectory`, `frontend/src/App.svelte:119-125`, `app.go:276-280`).
- **Arranca, pausa, reanuda y detiene** el escaneo, y decide si continúa una sesión
  anterior o empieza de cero (`frontend/src/App.svelte:127-158`).
- **Muestra el avance en vivo**: porcentaje, barra de progreso, contadores de ficheros
  procesados y de cola, el fichero en curso y el registro de salida
  (`frontend/src/App.svelte:357-386`, `frontend/src/App.svelte:448-464`).
- **Muestra la tabla de coincidencias**: el nombre original de cada fichero junto al nombre
  propuesto, con selección de filas y renombrado de lo seleccionado
  (`frontend/src/App.svelte:391-446`, `frontend/src/App.svelte:241-293`).
- **Edita los ajustes**: credenciales de ScreenScraper y TheGamesDB, plantilla de nombres,
  número de workers, tasa de peticiones, intentos por fichero y cuotas mensuales
  (`frontend/src/App.svelte:469-577`).
- **Informa de los fallos** de renombrado, en la propia fila y en un modal de resumen
  (`frontend/src/App.svelte:267-285`, `frontend/src/App.svelte:683-711`).

## Para quién

Para la persona que tiene una carpeta de ROMs y quiere renombrarla con los metadatos que
publican los [proveedores](../../glossary.md) (ScreenScraper o TheGamesDB). No es una
herramienta de administración: no hay usuarios, roles ni permisos; toda la configuración
es local y por usuario.

## Casos de uso

| Caso | Qué hace el usuario | Flujo |
|---|---|---|
| Escanear una carpeta | Elige la carpeta, arranca el motor y sigue el avance en vivo | [Flujo 1](flows.md) |
| Controlar un escaneo largo | Pausa, reanuda o detiene la ejecución sin cerrar la ventana | [Flujo 2](flows.md) |
| Renombrar lo seleccionado | Revisa la tabla, marca las filas y aplica el renombrado | [Flujo 3](flows.md) |
| Configurar el motor | Edita credenciales, plantilla y límites, y los sincroniza | [Flujo 4](flows.md) |
| Diagnosticar un renombrado fallido | Lee el motivo del fallo en la fila y en el modal de errores | [Flujo 5](flows.md) |

## Componentes (C4 nivel 3)

El contenedor "Interfaz de escritorio" de [C4 nivel 2](../../architecture/c4-containers.md) se
descompone aquí en los componentes que lo forman y en el camino que recorre una llamada
hasta el backend.

```mermaid
flowchart TB
  usuario(["Usuario"])

  subgraph interfaz["Interfaz de escritorio (Svelte 5)"]
    shell["Shell y navegación"]
    control["Control de sesión"]
    analitica["Analítica de escaneo"]
    tabla["Tabla de coincidencias"]
    ajustes["Ajustes"]
    modales["Modales"]
    capa["Capa de estado"]
  end

  subgraph puente["Puente de Wails (frontend/wailsjs)"]
    enlaces["App.d.ts / App.js"]
    modelos["models.ts"]
    runtime["runtime (EventsOn)"]
  end

  subgraph backend["Backend Go"]
    app["App: métodos vinculados"]
    orch["Orquestador"]
  end

  usuario --> shell
  shell --> control
  shell --> analitica
  shell --> tabla
  shell --> ajustes
  control --> capa
  modales --> capa
  control -->|"llamada"| enlaces
  ajustes -->|"llamada"| enlaces
  tabla -->|"llamada"| enlaces
  enlaces -->|"petición"| app
  modelos -.->|"tipos"| enlaces
  orch -->|"Progress"| app
  app -->|"evento progress"| runtime
  runtime --> analitica
```

| Componente | Responsabilidad | Código |
|---|---|---|
| Shell y navegación | Ventana, logo y las dos pestañas `DASHBOARD` / `SETTINGS`; monta el componente en el DOM | `frontend/src/App.svelte:296-311`, `frontend/src/main.js:1-9`, `frontend/index.html:9-10` |
| Control de sesión | Ruta de solo lectura, botón de carpeta y los botones `START ENGINE`, `Pause`, `Resume` y `Stop` | `frontend/src/App.svelte:329-364` |
| Analítica de escaneo | Porcentaje, barra de progreso, contadores `Processed` / `Queue` y la línea `Live Stream` | `frontend/src/App.svelte:368-398` |
| Tabla de coincidencias | Filas `Original Filename` / `Proposed Name`, casilla de marcado, botón `RENAME SELECTED` e insignia `N MATCHES` | `frontend/src/App.svelte:400-446` |
| Consola de salida | Últimos 100 mensajes con marca de tiempo y color por tipo | `frontend/src/App.svelte:462-478`, `frontend/src/style.css:314-343` |
| Ajustes | Credenciales de los dos proveedores, plantilla de nombres, workers, tasa, intentos y cuotas | `frontend/src/App.svelte:479-591` |
| Modales | Sesión previa detectada y resumen de errores de renombrado | `frontend/src/App.svelte:606-680`, `frontend/src/App.svelte:694-722` |
| Capa de estado | Superposición `ENGINE ACTIVE` con spinner y contador de ficheros procesados | `frontend/src/App.svelte:684-691`, `frontend/src/style.css:473-499` |
| Puente de Wails | Enlazados tipados, modelos serializados y runtime de eventos | `frontend/wailsjs/go/main/App.d.ts`, `frontend/wailsjs/go/models.ts`, `frontend/wailsjs/runtime/runtime.js` |
| Backend Go | Métodos vinculados de `App` y emisión del evento `progress` | `app.go`, `main.go:46-58` |

### El puente de Wails

La interfaz **no** llama al backend por HTTP ni accede a la base de datos ni al sistema de
archivos: solo usa los once métodos generados que importa al principio del componente
(`frontend/src/App.svelte:5-17`). El contrato completo de esos métodos —firmas Go,
superficie JavaScript y modelos— está en el [contrato de la API](../../api/wails-bindings.md);
aquí no se repite.

En sentido contrario, el backend emite **un solo evento** hacia la interfaz, `progress`, que
la interfaz escucha con `EventsOn` (`frontend/src/App.svelte:57`).

### Indicadores de estado no bloqueantes

La capa `ENGINE ACTIVE` es un `position: fixed` sobre toda la ventana con
`pointer-events: all` (`frontend/src/style.css:473-486`), es decir, **intercepta los clics**.
Para que no bloquee el control del escaneo, la tarjeta "Session control" se eleva a
`z-index: 1001` mientras `isScraping` es cierto (`frontend/src/App.svelte:329`), por encima
del `z-index: 999` de la capa (`frontend/src/style.css:478`): `Pause` y `Stop` siguen siendo
pulsables. Es el comportamiento que exige
[`openspec/specs/user-interface-wails/spec.md`](../../../openspec/specs/user-interface-wails/spec.md)
("Indicadores de estado visuales no bloqueantes").

## Dependencias

| Dependencia | Versión / origen | Para qué |
|---|---|---|
| `svelte` | `^5.0.0` (`frontend/package.json:13`) | Componente único de la interfaz |
| `vite` | `^6.0.0` (`frontend/package.json:14`) | Empaquetado del frontend; `frontend/vite.config.js:1-6` |
| `@sveltejs/vite-plugin-svelte` | `^5.0.0` (`frontend/package.json:12`) | Plugin de Svelte para Vite |
| `frontend/wailsjs/` | Generado por `wails generate module` | Enlazados, modelos y runtime |
| `github.com/wailsapp/wails/v2` | `go.mod` | Ventana web, diálogos nativos y eventos |
| `frontend/src/style.css` | Propio | Paleta, tarjetas, tablas, consola y capa de estado |

Dependencias de negocio: la interfaz **depende del backend** (orquestador, base de datos,
proveedores) solo a través del puente. En la otra dirección, el backend no depende de la
interfaz: la base de datos se inicializa en el hook `startup`
(`app.go:68-90`, enganchado en `main.go:54`), antes de que la interfaz invoque ningún
método.

## Hallazgos

- **La insignia de versión no está ligada al proyecto.** El pie muestra `v1.2.0-ELITE`
  escrito en el marcado (`frontend/src/App.svelte:600`), mientras `wails.json:5` declara
  `"version": "1.1.0"`. Ningún código construye la insignia.
- **Los rótulos de la interfaz están en inglés** (`DASHBOARD`, `SETTINGS`, `START ENGINE`,
  `Engine Configuration`) y `frontend/index.html:2` declara `lang="en"`, aunque la
  documentación del repositorio está en español.
- **La tabla de coincidencias está acotada a 50 filas** (`frontend/src/App.svelte:68-69`,
  `matchedFiles.slice(0, 49)`) pero la insignia `N MATCHES` muestra `matchedFiles.length`
  (`frontend/src/App.svelte:411`): el número que ve el usuario es el de filas retenidas, no
  el de coincidencias encontradas. El detalle está en [data.md](data.md).
- **El máximo `max="16"` del campo de workers no se valida al guardar**: el atributo HTML
  solo restringe los botones del control numérico, y `saveNumberSetting` solo comprueba el
  mínimo (`frontend/src/App.svelte:558`, `frontend/src/App.svelte:180-199`). Escribir 99
  guarda 99.

## Open questions

- ¿Debe traducirse al español la interfaz, o se mantiene en inglés? `TBD (owner: mantenedor
  del repositorio)`.
- ¿De dónde debe obtenerse la versión que muestra el pie (`v1.2.0-ELITE`), de `wails.json` o
  de una constante del código? `TBD (owner: mantenedor del repositorio)`.
- ¿El tope de 50 coincidencias visibles en la tabla debe ser configurable? `TBD (owner:
  mantenedor del repositorio)`.

## Ver también

- [Modelos de datos](data.md)
- [Estados de la interfaz](states.md)
- [Flujos de usuario](flows.md)
- [Glosario](../../glossary.md)
- [Contexto del sistema](../../architecture/c4-context.md)
- [Contenedores (C4 nivel 2)](../../architecture/c4-containers.md)
- [Contrato de la API](../../api/wails-bindings.md)
- [Configuración](../../operations/config.md)
- [Catálogo de errores](../../operations/errors.md)
- [ADR 0001: clave de cifrado en el código](../../adr/0001-clave-de-cifrado-en-el-codigo.md)
- [ADR 0002: driver SQLite en Go puro](../../adr/0002-driver-sqlite-en-go-puro.md)
- [Orquestación del escaneo](../scraping-orchestration/README.md)
- [Gestión de las API](../api-management/README.md)
- [Operaciones sobre el sistema de archivos](../filesystem-operations/README.md)
