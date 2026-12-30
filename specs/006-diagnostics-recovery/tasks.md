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
- [ ] T008 [P] Tests de snapshot pendiente: oferta, aceptación y rechazo. Incluye `internal/recovery`: `InspectOnStartup` sin mutar (operación completada se limpia; snapshot válido se ofrece; sin snapshot se ofrece `E006/1` safe), `Apply` solo tras aceptación, `Decline` conserva manifiesto y snapshot y re-oferta, snapshot corrupto/inválido (`E019`, manifiesto intacto), idempotencia, concurrencia con lock, timeout, liberación del lock y permisos `0600`/`0700` sin `psk`. Implementado; pendiente QA manual real.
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
- [ ] T019 Implementar la inspección de operación pendiente al arrancar (`InspectOnStartup` antes de la UI bajo `/run/wpa-tui/lock`, con timeout/cancelación y liberación del lock), el modal de oferta Decline/Restore/Details y el bloqueo de nuevas conexiones mientras `PendingRecovery` esté activo. Implementado; pendiente QA manual real.
- [ ] T020 [P] Completar `docs/error-catalog.md` con todos los códigos, causas, acciones y remediaciones (incluido `E019`).
- [ ] T021 [P] Documentar Diagnostics, Logs y asistente en `docs/ux-guide.md`.
- [ ] T023 Implementar `internal/recovery`: `PendingOp`/`Store` con `LoadPendingOp`/`SavePendingOp` atómicos (`0600`), `snapshots/<id>/`, `InspectOnStartup` (solo oferta), `Apply` (solo tras aceptación, bajo lock, idempotente) y `Decline` (sin mutación) con timeout/cancelación y casos a–d. Implementado; pendiente QA manual real.
- [ ] T024 Resolver la ruta de estado persistente de recuperación con `config.DefaultStateDir(env)` (`$XDG_STATE_HOME/wpa-tui/`, fallback `~/.local/state/wpa-tui/`) e inyectarla en `native.Options.RecoveryDir` y `recovery.Store`. Implementado; pendiente QA manual real.
- [ ] T025 Cablear `cmd/wpa-tui` para inspeccionar una vez antes de la TUI, mostrar la oferta como modal de confirmación (sin restaurar en silencio), exponer errores (`E019`) como aviso no bloqueante y ejecutar `Apply`/`Decline` desde la UI. Implementado; pendiente QA manual real.
- [ ] T027 Implementar el modal de restauración sobre el componente compartido `internal/ui.ConfirmDialog` (Decline por defecto, Restore, Details/Hide details, `?` y vuelta, 80×24/60×18, sin secretos) y su uso en la confirmación de remediaciones disruptivas/destructivas. Implementado; pendiente QA manual real.
- [ ] T028 Implementar el modo no interactivo (`--no-tui` y ausencia de TTY): reportar la operación pendiente por `stderr` sin secretos y sin mutar; documentar el subcomando `recovery status|restore|decline` como pendiente. Implementado; pendiente QA manual real.
- [ ] T029 Hacer `CompletePending` obligatorio en el contrato `Backend` (native y fake), invocarlo en `Done` y cubrir con test éxito, error con rollback y que el siguiente arranque no ofrezca/restaure una operación completada. Implementado; pendiente QA manual real.
- [ ] T030 Test con `FileLocker` real en `t.TempDir()` de que el lock se libera antes de arrancar la TUI y que `Apply` concurrente se serializa. Implementado; pendiente QA manual real.
- [ ] T026 Añadir entrada `WPA-TUI-E019` al catálogo Go, `docs/error-catalog.md` y test de clasificación; actualizar `docs/architecture.md` y `docs/backends.md`. Implementado; pendiente QA manual real.

## Fase 6 — QA

- [ ] T022 QA manual en Void: radio bloqueada, `wpa_supplicant` parado, contraseña incorrecta, DNS roto, sin root; exportar informe y verificar redacción. Anotar entorno y resultado.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.
  - **QA pendiente (recuperación al arrancar)**: no se probó un crash real del proceso ni el modal de oferta Decline/Restore/Details en terminal real (80×24 y 60×18), ni la restauración sobre `/etc/wpa_supplicant.conf`/`/etc/dhcpcd.conf` reales, ni `--no-tui` con el binario; solo se cubrió con `fake.Backend`, `t.TempDir()` y `FileLocker` en directorio temporal. Entorno pendiente: Void/runit + terminal real.

## Dependencias

- T003–T009 dependen de T001–T002.
- T010–T014 dependen de T003–T005.
- T015–T017 dependen de T012–T014 y de componentes de 001.
- T018–T019 dependen de T013 y de 003/005.
- T023–T026 dependen de T008 y de 005; T019 depende de T023–T025 y T027; T027–T030 dependen de T023–T025.
- T022 depende de T018–T021 y T023–T030.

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
| FR-012 | T008, T019, T023, T024, T025, T026, T027, T028, T030 |
| FR-020 (005), FR-017 (003) | T029 |
| FR-013 | T013, T018 |
| FR-003, FR-004 (E019) | T003, T010, T026 |
| NFR-001–NFR-006 | T004, T006, T012, T022 |
