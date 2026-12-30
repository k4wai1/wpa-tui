# Tasks: Orquestación del sistema

- **Feature ID**: 005-system-orchestration
- **Spec**: `specs/005-system-orchestration/spec.md`
- **Plan**: `specs/005-system-orchestration/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.
- **Revisión en curso (2026-12-30)**: existen archivos de pruebas native/fake en desarrollo, pero todas las tareas permanecen en `[ ]` hasta que el coordinador confirme que la suite completa pasa y que la cobertura corresponde a cada tarea.

## Fase 1 — Setup

- [ ] T001 Definir la interfaz `Backend`, `Capabilities` y modelos en `internal/backend/backend.go` y `models.go`.
- [ ] T002 [P] Definir `Runner` en `internal/backend/runner.go` y `Locker` en `internal/backend/lock.go`.
- [ ] T003 [P] Crear fixtures `sv-status.txt`, `systemctl-show.txt`, `rc-service-status.txt`, `dhcpcd-status.txt`.

## Fase 2 — Pruebas

- [ ] T004 [P] Tests del runner exec: sin shell (metacaracteres literales), entorno `LC_ALL=C`, timeout, cancelación, código de salida y stderr.
- [ ] T005 [P] Tests del runner fake y de secuencias de comandos.
- [ ] T006 [P] Tests de `ConfigStore`: atomicidad, backup, retención 5, restore y permisos 0600.
- [ ] T007 [P] Tests de `ServiceManager` con fixtures y `WaitReady` con condición simulada.
- [ ] T008 [P] Tests de autodetección de backend, init, herramientas y capacidades.
- [ ] T009 [P] Tests de `Locker`: exclusión, lock obsoleto y liberación.
- [ ] T010 [P] Tests de normalización de errores: un caso por código `WPA-TUI-Exxx`.

## Fase 3 — Core

- [ ] T011 Implementar `internal/backend/native/runner_exec.go` (kill de grupo de procesos, captura acotada).
- [ ] T012 Implementar `internal/backend/native/lock.go` y `state.go` (`/var/lib/wpa-tui`, `/run/wpa-tui`); `StateStore.PendingDir` y `native.Options.RecoveryDir` delegan `pending-op.json` y `snapshots/` en `internal/recovery` bajo `$XDG_STATE_HOME/wpa-tui/` (fallback `~/.local/state/wpa-tui/`). Implementado; pendiente validación del coordinador y QA manual.
- [ ] T013 Implementar `internal/backend/native/configstore.go` con vista previa, validación y restore.
- [ ] T014 Implementar `internal/backend/native/detect.go` y `tools.go`.

## Fase 4 — Servicios

- [ ] T015 Implementar `service_runit.go` (`sv` + `WaitReady`).
- [ ] T016 [P] Implementar `service_systemd.go` (`systemctl` + `WaitReady`).
- [ ] T017 [P] Implementar `service_openrc.go` (`rc-service` + `WaitReady`).
- [ ] T018 Implementar `wpa.go` (control interface, `wpa_cli status/reconfigure/disconnect`, fallback) y `dhcpcd.go`.

## Fase 5 — Integración

- [ ] T019 Cablear el backend nativo con 002 (escaneo), 003 (conexión), 004 (perfiles) y 006 (diagnóstico).
- [ ] T023 Hacer `CompletePending` obligatorio en el contrato `Backend` (implementado por native y fake) y cubrir con test que un error al completar revierte la conexión y que tras completar el siguiente arranque no ofrece ni restaura. Implementado; pendiente QA manual real.
- [ ] T020 [P] Documentar herramientas, rutas, bloques gestionados y matriz de servicios en `docs/backends.md`.
- [ ] T021 [P] Documentar el catálogo de errores completo en `docs/error-catalog.md`.

## Fase 6 — QA

- [ ] T022 QA manual en Void/runit: parar/arrancar servicios, aplicar/restaurar configuración, lock obsoleto tras matar la app. Anotar entorno y resultado.
  - **QA pendiente**: no ejecutado en el sistema anfitrión para no alterar la red/servicios; incluye comprobar la ruta XDG state real y el lock `/run/wpa-tui/lock` con el binario.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.

## Dependencias

- T004–T010 dependen de T001–T003.
- T011–T014 dependen de T004–T006.
- T015–T018 dependen de T007 y T011–T014.
- T019 depende de T015–T018; T023 depende de T012 y T019.
- T022 depende de T019–T021 y T023.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001, FR-002, FR-003, FR-004 | T008, T014, T019 |
| FR-005, FR-017 | T004, T005, T011 |
| FR-006, FR-007 | T009, T012 |
| FR-008, FR-009, FR-010 | T007, T015, T016, T017 |
| FR-011, FR-012, FR-020 | T006, T013, T023 |
| FR-013, FR-014, FR-015 | T018 |
| FR-016 | T012 |
| FR-018, FR-021 | T010, T013 |
| FR-019, FR-022 | T013, T018 |
| NFR-001–NFR-006 | T004, T006, T011, T022 |
