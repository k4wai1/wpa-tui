# Tasks: Diagnóstico, catálogo de errores y auto-recuperación

- **Feature ID**: 006-diagnostics-recovery
- **Spec**: `specs/006-diagnostics-recovery/spec.md`
- **Plan**: `specs/006-diagnostics-recovery/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.
- **Revisión en curso (2026-12-30)**: se conservan todas las tareas en `[ ]` hasta que el coordinador valide los checks, la integración UI, las pruebas y el QA final.

## Fase 1 — Setup

- [ ] T001 [P] Definir `ErrorSpec`, `Remedy`, `CheckResult` y `Report` en `internal/diag`.
- [ ] T002 [P] Crear fixtures `dmesg-wifi-errors.txt`, `iw-link.txt`, `ip-route.txt` y `resolv.conf.sample`.

## Fase 2 — Pruebas

- [ ] T003 [P] Test de catálogo: `E001`–`E019` completos, clasificación de remediaciones y sincronía con `docs/error-catalog.md`.
- [ ] T004 [P] Tests del motor de remediación: política `ask`/`safe-auto`/`off`, confirmaciones, límites y backoff.
- [ ] T005 [P] Tests de checks con backend/runner fake para cada capa (radio, servicio, config, red, conflicto, portal).
- [ ] T006 [P] Tests de redacción del informe con secretos en configuración.
- [ ] T007 [P] Tests del asistente: escenarios simulados y causas priorizadas.
- [ ] T008 [P] Tests de snapshot pendiente: detección y restauración. Incluye `internal/recovery`: operación completada, snapshot válido, snapshot corrupto/inválido (`E019`, manifiesto intacto), operación sin snapshot (remediación `safe` y marca `non_restorable`), idempotencia, concurrencia con lock, timeout y permisos `0600`. Implementado; pendiente validación del coordinador.
- [ ] T009 [P] Tests golden de Diagnostics, Logs y asistente.

## Fase 3 — Core

- [ ] T010 Implementar `internal/diag/catalog.go` con todos los códigos y sus remediaciones.
- [ ] T011 Implementar `checks_radio.go`, `checks_service.go`, `checks_config.go` y `checks_network.go`.
- [ ] T012 Implementar `engine.go` con ejecución paralela acotada, timeout, cancelación y agregación.
- [ ] T013 Implementar `remediate.go` con política, confirmaciones, límites y registro.
- [ ] T014 Implementar `assistant.go`, `report.go` y `snapshot.go`.

## Fase 4 — UI

- [ ] T015 Implementar pantalla Diagnostics: grupos, estados, detalle, `r`, acciones de remediación y exportar.
- [ ] T016 Implementar pantalla Logs: buffer, filtro por nivel, búsqueda, follow y logs del sistema acotados.
- [ ] T017 Implementar asistente "Why can't I connect?" con pasos y acciones.

## Fase 5 — Integración

- [ ] T018 Integrar remediaciones en el pipeline de 003 y en los errores de 002/004.
- [ ] T019 Implementar la recuperación de operación pendiente al arrancar: `recovery.RestoreOnStartup` antes de la UI bajo `/run/wpa-tui/lock`, con timeout/cancelación y aviso no bloqueante del resultado; completar la operación al finalizar el pipeline (`CompletePending`). Implementado; pendiente QA manual real.
- [ ] T020 [P] Completar `docs/error-catalog.md` con todos los códigos, causas, acciones y remediaciones (incluido `E019`).
- [ ] T021 [P] Documentar Diagnostics, Logs y asistente en `docs/ux-guide.md`.
- [ ] T023 Implementar `internal/recovery`: `PendingOp`/`Store` con `LoadPendingOp`/`SavePendingOp` atómicos (`0600`), `snapshots/<id>/`, `RestoreOnStartup` idempotente bajo lock con timeout/cancelación y casos a–d. Implementado; pendiente QA manual real.
- [ ] T024 Resolver la ruta de estado persistente de recuperación con `config.DefaultStateDir(env)` (`$XDG_STATE_HOME/wpa-tui/`, fallback `~/.local/state/wpa-tui/`) e inyectarla en `native.Options.RecoveryDir` y `recovery.Store`. Implementado; pendiente QA manual real.
- [ ] T025 Cablear `cmd/wpa-tui` para ejecutar `RestoreOnStartup` una vez antes de la TUI y exponer el resultado (ok/restaurado/error) como aviso no bloqueante; `app.Model.QueueStartupNotice` y tick de limpieza. Implementado; pendiente QA manual real.
- [ ] T026 Añadir entrada `WPA-TUI-E019` al catálogo Go, `docs/error-catalog.md` y test de clasificación; actualizar `docs/architecture.md` y `docs/backends.md`. Implementado; pendiente QA manual real.

## Fase 6 — QA

- [ ] T022 QA manual en Void: radio bloqueada, `wpa_supplicant` parado, contraseña incorrecta, DNS roto, sin root; exportar informe y verificar redacción. Anotar entorno y resultado.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.
  - **QA pendiente (recuperación al arrancar)**: no se probó un crash real del proceso ni la restauración sobre `/etc/wpa_supplicant.conf`/`/etc/dhcpcd.conf` reales, ni el aviso en terminal real; solo se cubrió con `fake.Backend`, `t.TempDir()` y `FileLocker` en directorio temporal. Entorno pendiente: Void/runit + terminal (80×24 y 60×18).

## Dependencias

- T003–T009 dependen de T001–T002.
- T010–T014 dependen de T003–T005.
- T015–T017 dependen de T012–T014 y de componentes de 001.
- T018–T019 dependen de T013 y de 003/005.
- T023–T026 dependen de T008 y de 005; T019 depende de T023–T025.
- T022 depende de T018–T021 y T023–T026.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001, FR-002 | T005, T011, T012 |
| FR-003, FR-004 | T003, T010 |
| FR-005, FR-006, FR-007 | T004, T013 |
| FR-008, FR-014, FR-015 | T009, T012, T015 |
| FR-009 | T006, T014, T015 |
| FR-010 | T009, T016 |
| FR-011, FR-016 | T007, T014, T017 |
| FR-012 | T008, T019, T023, T024, T025, T026 |
| FR-013 | T013, T018 |
| FR-003, FR-004 (E019) | T003, T010, T026 |
| NFR-001–NFR-006 | T004, T006, T012, T022 |
