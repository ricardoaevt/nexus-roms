---
title: "0001 — La clave de cifrado de las credenciales vive en el código"
owner: TBD
sources:
  - internal/crypto/crypto.go
  - internal/db/credentials.go
  - odd/tasks/robustez-roms.md
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# 0001. La clave de cifrado de las credenciales vive en el código

- **Estado:** accepted
- **Fecha:** 2026-12-12 (decidido en la sesión de robustez; registrado en
  `odd/tasks/robustez-roms.md`, entradas `L3` y `D1`)
- **Decididores:** el mantenedor del repositorio
- **Afecta a:** [Gestión de APIs](../features/api-management/README.md),
  [Autenticación y autorización](../security/auth.md)

## Contexto

ScreenScraper exige un identificador de desarrollador y una contraseña; TheGamesDB exige
una clave de API. Guardarlas en texto plano en la base de datos local las expondría a
cualquiera que pudiera leer el fichero `roms_renamer.db`.

El cifrado resuelve el problema solo a medias: la clave con la que se cifra tiene que
vivir en algún sitio accesible al proceso. Las opciones reales eran un almacén de
credenciales del sistema operativo (keyring), una clave derivada del usuario, o una
clave fija en el código.

El usuario decidió explícitamente: *"las claves por ahora dejalas hardcodeadas"*, y el
trabajo con keyring quedó aplazado, no descartado.

## Decisión

Vamos a **mantener la clave de cifrado como un literal fijo de 32 bytes dentro del
código** (`internal/crypto/crypto.go:66-70`, `crypto.GetKey()`), y a seguir cifrando la
contraseña y la clave de API de cada proveedor con AES-256-GCM antes de guardarlas en
`api_credentials` (`internal/db/credentials.go:26-42`).

El keyring del sistema operativo no se implementa ahora. La decisión se revisa cuando
se planifique ese trabajo.

## Alternativas consideradas

| Opción | Por qué no |
|---|---|
| Guardar la clave en el keyring del sistema operativo | Requiere una dependencia y un flujo de desbloqueo por plataforma; el usuario aplazó ese trabajo de forma explícita |
| Derivar la clave del usuario o de una contraseña maestra | Introduce un concepto nuevo (contraseña maestra) y una comprobación en cada arranque; el usuario prefiere no pedir nada al usuario |
| No cifrar y guardar en texto plano | Las credenciales de los proveedores quedarían a un `strings` de distancia de cualquier lectura del fichero SQLite |

## Consecuencias

- **Bueno:** el arranque no pide nada al usuario; el cifrado AES-256-GCM con nonce
  aleatorio está implementado y probado (`internal/crypto/crypto.go:13-60`); las
  credenciales no aparecen en texto plano en la base de datos.
- **Malo:** la clave viaja dentro del binario distribuido, así que cualquiera con el
  binario (o con el repositorio) puede derivarla y descifrar el `roms_renamer.db` de
  cualquier usuario. La protección real de las credenciales es el permiso de lectura del
  fichero de base de datos, no el cifrado.
- **Malo:** el cambio de clave en el futuro invalidaría las credenciales ya guardadas;
  hará falta una migración.
- **Seguimiento:** documentar la dependencia en
  [Clasificación de datos](../security/data-classification.md) y en
  [Modelo de amenazas](../security/threat-model.md); el trabajo con keyring sigue
  pendiente.

## Ver también

- [Clasificación de datos](../security/data-classification.md)
- [Autenticación y autorización](../security/auth.md)
