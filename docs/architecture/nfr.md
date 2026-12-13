---
title: Requisitos no funcionales
owner: TBD
sources:
  - internal/scraper/screenscraper.go
  - internal/scraper/thegamesdb.go
  - internal/db/db.go
  - internal/scraper/retry.go
  - openspec/specs/unit-testing-suite/spec.md
verified: 1dbbfdf9ae26b4a8e705d3bea67bb6ada5e41f51
status: current
---

# Requisitos no funcionales

Cada objetivo tiene su fuente. Cuando el código no dice nada, el valor queda como
`TBD (owner: …)` y la pregunta aparece en **Open questions**: no se inventan cifras.

| Área | Objetivo | Cómo se mide | Fuente | Valor actual |
|---|---|---|---|---|
| Tiempo de espera por petición al proveedor | La petición HTTP a un proveedor se corta a los 30 s | `http.Client.Timeout` | `internal/scraper/screenscraper.go:26-28`, `internal/scraper/thegamesdb.go:24-26` | 30 s |
| Bloqueo de la base de datos | Una operación espera hasta 5 s por un bloqueo de SQLite antes de fallar | `busy_timeout(5000)` en el DSN | `internal/db/db.go:37` | 5000 ms |
| Integridad referencial | Las claves foráneas están activas en cada conexión del pool | `foreign_keys(1)` en el DSN | `internal/db/db.go:37` | Activa |
| Paralelismo por defecto | 4 ficheros se procesan en paralelo | `worker_count` | `app.go:215-223`, `internal/orchestrator/orchestrator.go:344-347` | 4 |
| Cadencia de peticiones por defecto | 4 peticiones por segundo a los proveedores, compartidas por todos los workers | `requests_per_second` (token bucket) | `internal/orchestrator/orchestrator.go:25,202,348` | 4/s |
| Reintentos ante fallo transitorio | 3 reintentos con retardo base de 2 s y duplicación exponencial | `NewRetryScraper(cliente, 3, 2*time.Second)` | `app.go:195,204`, `internal/scraper/retry.go:112-159` | 3 reintentos |
| Intentos por fichero | 3 intentos antes de que una sesión reanudada deje un fichero fuera | `max_attempts` | `internal/db/sessions.go:14,203-210` | 3 |
| Duración de la suite de pruebas | `go test ./...` no debe tardar más de 10 s | Tiempo de ejecución de la suite | `openspec/specs/unit-testing-suite/spec.md` (requisito *Performance and Isolation*) | Por medir en CI |
| Cobertura por paquete | Al menos el 90 % de las líneas de `renamer`, `scraper/retry` y `orchestrator` | `go test -coverprofile` | `openspec/specs/unit-testing-suite/spec.md` (requisito *Package-Level Coverage*) | El README declara 90,9 % en `renamer`, 76,8 % en `orchestrator` y 70,6 % en `scraper`: la cifra del README es una afirmación, no una medición de este documento |
| Aislamiento de las pruebas | Ninguna prueba hace llamadas de red ni depende de una base de datos física | Regla del propio suite | `openspec/specs/unit-testing-suite/spec.md` | Enforced por el mocks de `internal/scraper/mocks/Scraper.go` |
| Concurrencia sin carreras | El detector de carreras pasa en CI | `go test -race ./...` | `.github/workflows/ci.yml` | Obligatorio en CI |
| Formato y análisis estático | Todo el código pasa `gofmt` y `go vet` | `gofmt -l .` y `go vet ./...` | `.github/workflows/ci.yml` | Obligatorio en CI |

## Open questions

- **Disponibilidad**: al ser una aplicación de escritorio local, no hay un SLO de
  disponibilidad del servicio. ¿Se define un objetivo de disponibilidad para los
  proveedores externos? `TBD (owner: mantenedor del repositorio)`.
- **Latencia percibida**: no hay ningún objetivo declarado de tiempo por fichero ni por
  escaneo. `TBD (owner: mantenedor del repositorio)`.
- **Límite de escala**: no hay un tope declarado de ficheros por sesión ni de tamaño de
  colección; el pool de conexiones de SQLite no está acotado
  (`internal/db/db.go:38`). `TBD (owner: mantenedor del repositorio)`.
- **Retención**: la base de datos local conserva sesiones, ficheros y contadores de uso
  sin ninguna política de borrado en el código. `TBD (owner: mantenedor del repositorio)`.
- **Copias de seguridad**: no hay copia automática del fichero `roms_renamer.db`. ¿RPO y
  RTO? `TBD (owner: mantenedor del repositorio)`.
- **Coste**: el consumo de cuota de ScreenScraper depende del plan del usuario; el
  repositorio solo fija `quota_limit_screenscraper` con 0 por defecto (ilimitado).
  `TBD (owner: mantenedor del repositorio)`.

## Ver también

- [Configuración](../operations/config.md)
- [Catálogo de errores](../operations/errors.md)
- [Guías de operación](../operations/runbooks/)
