# Plan técnico: Diagnóstico, catálogo de errores y auto-recuperación

- **Feature ID**: 006-diagnostics-recovery
- **Spec**: `specs/006-diagnostics-recovery/spec.md`
- **Estado**: En revisión
- **Seguimiento**: los modelos de pantallas y tests existen; quedan checks independientes, logs/portapapeles, remediaciones nativas y arranque con snapshot. La exportación TUI está cableada y pendiente de validación, al igual que la suite final. Ver `spec.md`.
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0

## Resumen técnico

`internal/diag` contiene un registro de checks (cada uno con función pura sobre el backend/runner, severidad y remediación opcional), el catálogo tipado de errores `WPA-TUI-Exxx`, el motor de remediación con política y límites, el generador de informes redactados y el asistente de causas. La UI añade las pantallas Diagnostics y Logs y el flujo del asistente. El orquestador de conexión (003) consume el mismo catálogo y motor de remediación.

## Arquitectura / estructura de archivos

```
internal/diag/
  catalog.go                   # códigos WPA-TUI-Exxx: título, causa, acción, severidad, remediaciones
  check.go                     # interfaz Check y resultado tipado
  checks_radio.go              # rfkill, interfaz, driver, firmware/dmesg
  checks_service.go            # wpa_supplicant, control interface, dhcpcd, init, conflictos
  checks_config.go             # validez de configuraciones, herramientas y versiones
  checks_network.go            # asociación, IP/rutas, DNS, gateway, HTTP, portal
  engine.go                    # ejecución paralela con timeout, cancelación y agregación
  remediate.go                 # escalera, política ask/safe-auto/off, límites y backoff
  assistant.go                 # "Why can't I connect?": priorización por contexto
  report.go                    # exportación texto/JSON determinista y redactada
  snapshot.go                  # helpers de operación pendiente y restauración
  classify.go                  # clasificadores puros de fixtures (no checks registrados)
internal/app/screens/diagnostics.go # lista agrupada, detalle, acciones y exportar
internal/app/screens/logs.go        # buffer, filtro, búsqueda y follow
internal/app/screens/assistant.go   # preguntas/acciones guiadas
testdata/fixtures/
  dmesg-wifi-errors.txt, iw-link.txt, ip-route.txt, resolv.conf.sample
```

- **Responsabilidades y estructura real**:
  - Las pantallas están en archivos planos de `internal/app/screens/`, no en subdirectorios por pantalla.
  - `pending-op.json` y `snapshots/` se guardan actualmente bajo `/var/lib/wpa-tui/`; la ruta `/run/wpa-tui/pending-op.json` indicada anteriormente en este plan queda como discrepancia pendiente de resolver.
  - `checks_*`: lectura y clasificación; nunca mutan estado.
  - `remediate.go`: única vía de mutación del módulo; consulta política y confirmación.
  - `report.go`: serialización estable y redacción; no lee archivos directamente.

## Decisiones

- **D-01 — Catálogo de errores como fuente única de verdad en código y en `docs/error-catalog.md`**
  - Motivo: coherencia entre UI, orquestador, tests y documentación; el test de catálogo detecta divergencias.
  - Alternativas consideradas: mensajes dispersos por paquete (descartada: inconsistencia y fugas de detalle técnico).
- **D-02 — Checks como registro de funciones independientes con ejecución paralela acotada**
  - Motivo: facilita añadir checks, testear cada uno y mantener el tiempo total bajo el presupuesto.
  - Alternativas consideradas: una función monolítica (descartada: difícil de testear y de mostrar progreso).
- **D-03 — Tres niveles de remediación con confirmación obligatoria para disruptive/destructive**
  - Motivo: cumple el principio de seguridad y la petición de auto-reparación sin sorpresas peligrosas.
  - Alternativas consideradas: auto-reparar todo (descartada: riesgo de romper conexiones o drivers); solo informar (descartada: no cumple "ella gestiona TODO").
- **D-04 — Asistente basado en reglas sobre checks y contexto, sin modelos externos**
  - Motivo: determinista, offline y testeable.
  - Alternativas consideradas: heurísticas en la UI (descartada: acoplamiento); LLM (descartada: fuera de alcance y privacidad).
- **D-05 — Informe en texto y JSON con secciones ordenadas y redacción centralizada**
  - Motivo: seguro para compartir y fácil de parsear.
  - Alternativas consideradas: solo texto (descartada: menos útil para herramientas); volcar logs crudos (descartada: riesgo de secretos).

## Contrato de datos / interfaces

- **Modelos**: `CheckResult{ID, Title, Status, Detail, Remediation, RequiresConfirmation}`, `ErrorSpec{Code, Title, Cause, Action, Severity, Remedies}`, `Remedy{Kind, Description, Confirm, Apply}`, `Report{...}`.
- **Métodos del Backend**: `Diagnose(ctx, quick bool)`, `ApplyRemedy(ctx, code, remedyIndex)`, `Logs`, `ExportDiagnostics`, `PendingSnapshot`, `RestoreSnapshot`.
- **Errores**: catálogo `E001`–`E018`.
- **Archivos**: `/var/lib/wpa-tui/backups/`, snapshot pendiente en `/run/wpa-tui/pending-op.json` (sin secretos), informes exportados en la ruta elegida por el usuario.

## Estrategia de pruebas

- **Automáticas**:
  - Tabla de errores: cada código tiene metadatos completos y remediaciones bien clasificadas.
  - Motor de remediación: política `ask`/`safe-auto`/`off`, confirmaciones, límites y backoff.
  - Checks con backend/runner fake: escenarios de radio, servicios, DHCP, DNS, portal, conflicto.
  - Redacción del informe: configuración con secretos no aparece en la salida.
  - Asistente: escenarios simulados producen causas priorizadas esperadas.
  - Snapshot pendiente: detección y restauración.
  - Golden de Diagnostics, Logs y asistente.
- **Manuales (QA)**: Void real con `rfkill block wlan`, `sv stop wpa_supplicant`, contraseña incorrecta, DNS roto y sin root.
- **No cubierto por tests**: firmware real ausente o drivers problemáticos de hardware concreto.

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| Remediación peligrosa ejecutada sin querer | baja | alto | Clasificación obligatoria + confirmación para disruptive/destructive + tests |
| Fuga de secretos en informes | baja | alto | Redacción centralizada + test con secretos |
| Diagnóstico lento por comandos colgados | media | medio | Timeouts por check, paralelismo acotado y cancelación |
| Divergencia entre catálogo y docs | media | medio | Test que compara códigos del catálogo con `docs/error-catalog.md` |
| Checks que asumen herramientas presentes | media | medio | Cada check comprueba disponibilidad y devuelve `skip` explicado |

## Fases

1. **Setup**: catálogo de errores y tipos de check; fixtures de `dmesg`, `iw link`, `ip route`, `resolv.conf`.
2. **Pruebas**: catálogo, checks, remediación, informe, asistente y snapshot.
3. **Core**: engine, checks, remediate, report, assistant, snapshot.
4. **UI**: Diagnostics, Logs y asistente; exportación y detalle.
5. **Integración**: consumo desde 003 (remediación en etapas) y desde 002/004; cableado en backend nativo.
6. **QA**: escenarios reales en Void y anotación.
