# Plan técnico: Orquestación del sistema

- **Feature ID**: 005-system-orchestration
- **Spec**: `specs/005-system-orchestration/spec.md`
- **Estado**: En revisión
- **Seguimiento**: los servicios para los tres init están en `native/service.go` y existen tests native/fake. La detección de ruta WPA desde `proc` y el fixture `dhcpcd-status.txt` ya tienen implementación y tests; quedan su integración, la suite/cobertura final y QA en init reales. Ver `spec.md`.
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0

## Resumen técnico

Se define `internal/backend` como contrato único y `internal/backend/native` como implementación de referencia para Void/runit con piezas desacopladas y testeables: `Runner` (ejecución de comandos con timeout/cancelación), `ServiceManager` (runit/systemd/OpenRC), `ConfigStore` (escritura atómica + backups + validación), `Locker` (lock exclusivo), `StateStore` (`/var/lib/wpa-tui`), `Secret` (redacción) y detectores de entorno. El backend nativo compone estas piezas; las features 002–004 y 006 las consumen.

## Arquitectura / estructura de archivos

```
internal/backend/
  backend.go                   # interfaz Backend y Capabilities
  models.go                    # InterfaceInfo, RadioState, ConnectionState, Backup, etc.
  errors.go                    # WPA-TUI-Exxx y normalización de errores
  runner.go                    # interfaz Runner (la implementación exec está en native)
  lock.go                      # interfaz Locker (FileLocker está en native)
internal/backend/native/
  detect.go, tools.go          # autodetección de entorno, init, herramientas y versiones
  wpa_path.go                  # detección de la ruta WPA desde cmdline en ProcDir
  service.go                   # sv/systemctl/rc-service y WaitReady para los tres init
  configstore.go               # lectura/escritura atómica, backups, retención y restore
  state.go                     # /var/lib/wpa-tui (redes), delegación de snapshots a internal/recovery
  lock.go                      # FileLocker con flock/PID; lock por defecto /run/wpa-tui/lock
  connect.go, profiles.go      # wpa_cli/wpa_supplicant, asociación y perfiles
  verify.go                    # gateway, DNS, HTTP y portal cautivo
  dhcpcd.go                    # bloques gestionados de dhcpcd
  runner_exec.go               # implementación exec sin shell
testdata/fixtures/
  sv-status.txt, systemctl-show.txt, rc-service-status.txt
  wpa_cli-status.txt
  dhcpcd-status.txt            # fixture sintético presente, con parse/dhcpcd.go y test
```

- **Responsabilidades**:
  - `native/runner_exec.go`: frontera donde se usa `os/exec`; impone `argv`, entorno, timeout y kill del grupo.
  - `configstore.go`: atomicidad, backups, validación y restore; no decide qué escribir.
  - `native/service.go`: misma semántica para cada init; `WaitReady` con condición real.
  - `detect.go`: capacidades y selección de backend.

## Decisiones

- **D-01 — `Runner` como interfaz inyectable**
  - Motivo: permite tests deterministas sin comandos reales y centraliza las garantías de seguridad (sin shell, timeout, cancelación).
  - Alternativas consideradas: llamar a `exec.CommandContext` disperso por el backend (descartada: difícil de testear y de auditar).
- **D-02 — Escritura atómica con backup rotado y validación previa**
  - Motivo: evita corrupción y permite rollback fiable.
  - Alternativas consideradas: escritura directa (descartada: riesgo de archivo a medias); copia manual del usuario (descartada: no garantiza nada).
- **D-03 — `wpa_cli reconfigure` como aplicación preferida**
  - Motivo: no corta conexiones activas y es más rápido que reiniciar.
  - Alternativas consideradas: reiniciar siempre (descartada: disruptiva); `update_config=1` (descartada como fuente de verdad).
- **D-04 — Lock exclusivo en `/run/wpa-tui/lock` con detección de obsoletos**
  - Motivo: evita dos instancias mutando a la vez y sobrevive a reinicios del sistema (runtime limpio).
  - Alternativas consideradas: solo lock en memoria (descartada: no protege entre procesos); lock en `/var/lib` (descartada: persiste innecesariamente).
- **D-05 — Estado mutable en `/var/lib/wpa-tui/`, recuperación en XDG state y runtime en `/run/wpa-tui/`**
  - Motivo: `networks.json` y backups siguen en FHS; `pending-op.json` y `snapshots/` se resuelven con `config.DefaultStateDir(env)` (`$XDG_STATE_HOME/wpa-tui/`, fallback `~/.local/state/wpa-tui/`) para poder inyectar la ruta en tests y separar el estado de recuperación por usuario.
  - Alternativas consideradas: todo en `/etc` (descartada: mezcla estado y configuración); todo en `/var/lib/wpa-tui/` (descartada para recuperación: la iteración exige XDG state inyectable); todo en `/run` (descartada: se pierde al reiniciar).

## Contrato de datos / interfaces

- **Interfaz `Runner`**: `Run(ctx, argv, env, timeout) (Result{Stdout, Stderr, ExitCode, TimedOut}, error)`.
- **Interfaz `Locker`**: `Acquire(ctx, name) (Release, error)`.
- **Interfaz `ServiceManager`**: `Status`, `Start`, `Stop`, `Restart`, `WaitReady`.
- **Interfaz `ConfigStore`**: `Read`, `Preview`, `ApplyAtomic`, `Backup`, `Restore`, `Validate`.
- **Métodos del Backend**: los de 001–004 y 006; `Detect`, `Capabilities`, `PreviewConfigChanges`, `Snapshot`, `RestoreSnapshot`, `PendingSnapshot`, `CompletePending` (obligatorio en el contrato; native y fake lo implementan).
- **Errores**: `docs/error-catalog.md` completo (`E001`–`E019`).
- **Archivos y rutas**: `/etc/wpa_supplicant/…`, `/etc/dhcpcd.conf`, `/etc/hostname`, `/var/lib/wpa-tui/{networks.json,backups/}`, `$XDG_STATE_HOME/wpa-tui/{pending-op.json,snapshots/}` (fallback `~/.local/state/wpa-tui/`), `/run/wpa-tui/{lock,*.tmp}`, `/run/wpa_supplicant/`.

## Estrategia de pruebas

- **Automáticas**:
  - Runner real: sin shell (argumentos con espacios/metacaracteres se pasan literales), timeout, cancelación, captura de stderr y código de salida.
  - Runner fake: secuencias de respuestas por comando, lentitud simulada, errores.
  - `ConfigStore`: atomicidad (fallo simulado antes de rename), backups, retención 5, restore, permisos 0600.
  - `ServiceManager`: fixtures de `sv`/`systemctl`/`rc-service`, `WaitReady` con condición simulada.
  - `detect`: matriz de herramientas presentes/ausentes y elección de backend/capacidades.
  - `Locker`: exclusión, lock obsoleto, liberación.
  - Errores: cada código `WPA-TUI-Exxx` tiene test de normalización.
- **Manuales (QA)**: Void real con runit; parar/arrancar `wpa_supplicant` y `dhcpcd`; aplicar y restaurar configuración; matar la app durante una operación y comprobar lock obsoleto.
- **No cubierto por tests**: diferencias de versión de `sv`, `dhcpcd` y `wpa_supplicant` en hardware real.

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| Inyección de comandos | baja | alto | `argv` sin shell + tests con metacaracteres |
| Pérdida de configuración del usuario | media | alto | Bloques gestionados + backups + validación + restore |
| Lock obsoleto tras crash | media | medio | PID + comprobación de proceso vivo + timeout de lock |
| Dependencia de versión de herramientas | media | medio | Detección de versión/capacidades + errores claros |
| `WaitReady` da falso positivo | media | medio | Condición real (socket/lease) en lugar de solo estado del servicio |

## Fases

1. **Setup**: interfaces `Runner`, `Locker`, `ServiceManager`, `ConfigStore`; modelos y errores.
2. **Pruebas**: tests de runner, lock, configstore, detectores y errores con fixtures.
3. **Core**: implementación de runner exec, locker, configstore, state store y detectores.
4. **Servicios**: `service_runit.go`, `service_systemd.go`, `service_openrc.go`.
5. **Integración**: `wpa.go`, `dhcpcd.go`, `tools.go` y cableado con 002–004/006.
6. **QA**: operaciones reales en Void/runit y anotación.
