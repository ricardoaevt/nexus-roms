# Nexus ROMs — documentación

Nexus ROMs es una aplicación de escritorio (Wails v2, Go 1.24, Svelte 5, SQLite) que
recorre una colección local de ROMs, identifica cada fichero contra ScreenScraper o
TheGamesDB, propone un nombre nuevo con una plantilla y renombra los ficheros que el
usuario selecciona.

Todo ocurre en la máquina del usuario: no hay servidor, ni cuentas, ni API HTTP. La
aplicación se distribuye como un binario único con la interfaz embebida.

## Empieza aquí

- [Ejecución local](operations/local-setup.md) — requisitos, pasos y problemas frecuentes
- [Glosario](glossary.md) — los términos del dominio y dónde se definen en el código
- [Contexto del sistema (C4 nivel 1)](architecture/c4-context.md) → [Contenedores (C4 nivel 2)](architecture/c4-containers.md)

## Features

Cada feature tiene su carpeta con los componentes, el modelo de datos, el ciclo de vida y
los flujos críticos.

| Feature | Qué hace | Documentos |
|---|---|---|
| [filesystem-operations](features/filesystem-operations/README.md) | Escanea directorios, detecta contenedores comprimidos y romsets, calcula hashes y renombra con gestión de colisiones | [Datos](features/filesystem-operations/data.md) · [Estados](features/filesystem-operations/states.md) · [Flujos](features/filesystem-operations/flows.md) |
| [scraping-orchestration](features/scraping-orchestration/README.md) | Dirige la sesión de escaneo: workers, cola, pausa, cuota y emisión del progreso | [Datos](features/scraping-orchestration/data.md) · [Estados](features/scraping-orchestration/states.md) · [Flujos](features/scraping-orchestration/flows.md) |
| [api-management](features/api-management/README.md) | Credenciales cifradas, consultas a los proveedores, reintentos y cuota mensual | [Datos](features/api-management/data.md) · [Estados](features/api-management/states.md) · [Flujos](features/api-management/flows.md) |
| [user-interface-wails](features/user-interface-wails/README.md) | El panel de escritorio: ajustes, tabla de coincidencias, registro en vivo y reporte de errores | [Datos](features/user-interface-wails/data.md) · [Estados](features/user-interface-wails/states.md) · [Flujos](features/user-interface-wails/flows.md) |

## Decisiones

| ADR | Estado | Decisión |
|---|---|---|
| [0001](adr/0001-clave-de-cifrado-en-el-codigo.md) | accepted | La clave de cifrado de las credenciales vive en el código |
| [0002](adr/0002-driver-sqlite-en-go-puro.md) | proposed | SQLite con el driver en Go puro, sin cgo |

## Arquitectura

| Documento | Qué contiene |
|---|---|
| [Contexto del sistema](architecture/c4-context.md) | El sistema, sus actores y los sistemas externos |
| [Contenedores](architecture/c4-containers.md) | Las unidades desplegables y cómo hablan |
| [Despliegue](architecture/deployment.md) | Entornos, publicación de versiones y datos en la máquina del usuario |
| [Requisitos no funcionales](architecture/nfr.md) | Objetivos con su fuente y las preguntas que quedan abiertas |
| [Contrato de la API](api/wails-bindings.md) | Los métodos vinculados y los modelos del puente (documento generado) |

## Operaciones

| Documento | Qué contiene |
|---|---|
| [Ejecución local](operations/local-setup.md) | Del clon a la aplicación en marcha |
| [Despliegue y reversión](operations/deploy-and-rollback.md) | Publicar una versión y volver atrás |
| [Configuración](operations/config.md) | Claves de `config`, variables de entorno y quién las cambia |
| [Catálogo de errores](operations/errors.md) | Cada fallo visible, su causa y si es reintentable |
| [Guía: cuota de proveedor agotada](operations/runbooks/cuota-de-proveedor-agotada.md) | Qué hacer cuando un proveedor deja de responder |
| [Guía: fallos de renombrado](operations/runbooks/fallos-de-renombrado.md) | Qué hacer cuando los ficheros no se renombran |

## Seguridad

| Documento | Qué contiene |
|---|---|
| [Autenticación y autorización](security/auth.md) | El único principal es la cuenta del sistema operativo; las credenciales de los proveedores |
| [Clasificación de datos](security/data-classification.md) | Qué dato es público, interno, personal o restringido y dónde vive |
| [Modelo de amenazas](security/threat-model.md) | STRIDE por frontera de confianza, con la mitigación en el código |

## Mantener esto al día

Cada documento declara el código que describe (`sources`) y el commit en el que se
comprobó por última vez (`verified`). Para saber qué quedó atrás:

```bash
node <ruta-del-skill>/scripts/docs-check.mjs
```

El script informa de los documentos cuyo código cambió desde `verified`, del front matter
que falta, de los enlaces rotos y de los diagramas Mermaid que no renderizarían.

- El contrato de la API ([api/wails-bindings.md](api/wails-bindings.md)) es **generado**:
  se regenera con `wails generate module` y después `node scripts/gen-api-docs.mjs`.
- Los documentos que describes código sin haberlo abierto no sirven: el primer requisito
  de esta documentación es que cada afirmación apunte a `fichero.go:línea`.
