---
title: Guía de operación — cuota de proveedor agotada
owner: TBD
sources:
  - internal/scraper/scraper.go
  - internal/orchestrator/orchestrator.go
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Cuota de proveedor agotada

**Síntomas:** el escaneo termina (o se queda sin trabajo) con muchos ficheros en estado
`pending` o `not_found` (los que no se pudieron buscar por la cuota local) o en `error`
(los que falló un proveedor por otra causa); el registro del proceso muestra `scraper:
monthly quota limit
reached` o `scraper: quota exceeded`; la tabla de resultados no propone nombres para
una parte de la colección.

**Impacto:** los ficheros no se identifican ni se renombran en esta ejecución. No se
pierde nada: los ficheros siguen en disco y las filas de la sesión se conservan.

## Comprobar

1. Ver el límite configurado: en **Ajustes**, el valor de `quota_limit_screenscraper` y de
   `quota_limit_thegamesdb` (`internal/scraper/scraper.go:202-215`).
2. Ver el consumo del mes: las claves `api_tracker_screenscraper` y
   `api_tracker_thegamesdb` guardan `{"Period":"YYYY-MM","Count":N}`
   (`internal/scraper/scraper.go:176-198`). El periodo se reinicia solo al cambiar de mes
   natural (`internal/scraper/scraper.go:249-257`).
3. Confirmar en el registro si el rechazo fue del límite configurado
   (`ErrQuotaLimitReached`, `internal/scraper/scraper.go:242`) o del propio proveedor
   (`ErrQuotaExceeded`, HTTP 429, `internal/scraper/scraper.go:26`).

## Resolver

1. **Si el límite configurado es el que bloquea**: súbelo en **Ajustes** o ponlo a `0`
   (sin límite), teniendo en cuenta el plan de tu suscripción al proveedor.
2. **Si el proveedor responde 429**: el error es permanente y no se reintenta
   (`internal/scraper/scraper.go:60-70`). Espera al reinicio de la cuota del proveedor y
   vuelve a iniciar el escaneo; la sesión se reanuda donde se quedó.
3. **Para reducir el consumo en la siguiente ejecución**: baja `requests_per_second` o
   `worker_count` (`internal/orchestrator/orchestrator.go:25,202,344-347`) y desactiva la
   búsqueda por nombre, que consume una petición por fichero frente a la de hash.
4. **Reiniciar la sesión**: `StartScraping(rootPath, true)` marca la sesión anterior como
   `completed` y empieza de cero (`app.go:176-183`). Ojo: los ficheros ya identificados
   se vuelven a procesar.

## Escalar

- Si el límite configurado no coincide con el plan contratado, el problema no es técnico:
  revisar la cuenta del proveedor.

## Ver también

- [Configuración](../config.md)
- [Catálogo de errores](../errors.md)
