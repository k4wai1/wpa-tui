# Tasks: Flujo de conexión orquestado y verificado

- **Feature ID**: 003-connection-flow
- **Spec**: `specs/003-connection-flow/spec.md`
- **Plan**: `specs/003-connection-flow/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.
- **Revisión en curso (2026-12-30)**: se conservan todas las tareas en `[ ]` hasta que el coordinador valide la integración root, las pruebas nativas y el QA final.

## Fase 1 — Setup

- [ ] T001 [P] Definir `Credentials`, `ConnectRequest`, `StageState` y `ConnectResult` en `internal/backend/connect.go` y `credentials.go`.
- [ ] T002 [P] Crear fixtures `testdata/fixtures/wpa_cli-status.txt`, `dhcpcd-log.txt` y `wpa_supplicant.conf.sample`.

## Fase 2 — Pruebas

- [ ] T003 [P] Tests de validación de credenciales por seguridad (Open, WEP, PSK, SAE, Enterprise).
- [ ] T004 [P] Tests de redacción: ningún formateo/log de `Credentials` expone secretos.
- [ ] T005 [P] Tests del pipeline con backend falso: éxito por cada seguridad y fallo/timeout en cada etapa.
- [ ] T006 [P] Tests de rollback: cancelar/fallar en cada etapa restaura archivos y estado previo; incluye `CompletePending` en éxito y error (si falla al completar se revierte). Implementado; pendiente validación del coordinador.
- [ ] T007 [P] Tests de verificación: `Connected`, `No internet access`, `No DNS`, `No gateway`, `Captive portal detected`.
- [ ] T008 [P] Tests golden del asistente de credenciales, vista de progreso y pantalla de resultado.

## Fase 3 — Core

- [ ] T009 Implementar `internal/connect/pipeline.go` con etapas, timeouts, reintentos, eventos y cancelación.
- [ ] T010 Implementar etapas `preflight`, `prepare`, `authenticate`, `address`, `resolve` y `verify`.
- [ ] T011 Implementar `internal/connect/rollback.go` con snapshot y restauración verificable; `doneOperation` invoca `CompletePending` (contrato `Backend`) al completar con éxito. Implementado; pendiente QA manual real.
- [ ] T012 Integrar remediaciones de 006 en las etapas (política ask/safe-auto/off).

## Fase 4 — UI

- [ ] T013 Implementar `internal/app/screens/connect/credentials.go`: entrada oculta, revelado temporal, validación en vivo.
- [ ] T014 Implementar `wizard.go`: pasos de credenciales, opción de guardar perfil y `Advanced settings`.
- [ ] T015 Implementar `progress.go`: etapas, estados, tiempo, reparaciones y cancelación con confirmación.
- [ ] T016 Implementar pantalla de resultado y acciones (`Open diagnostics`, `View logs`, `Try again`, `Disconnect`).

## Fase 5 — Integración

- [ ] T017 Implementar `internal/backend/native/connect.go`: `wpa_cli`/`wpa_supplicant`, `dhcpcd`, `ip`, configuración atómica y asociación con espera de `COMPLETED`.
- [ ] T018 Implementar `internal/backend/native/verify.go`: gateway, DNS, HTTP y portal cautivo con endpoints configurables.
- [ ] T019 Implementar detección de estado inicial al arrancar (FR-021) y desconexión limpia (FR-019).
- [ ] T020 [P] Documentar la matriz de seguridades y el pipeline en `docs/backends.md`.
- [ ] T021 [P] Documentar el flujo de conexión y sus teclas en `docs/ux-guide.md`.

## Fase 6 — QA

- [ ] T022 QA manual: conectar a red WPA2, WPA3, abierta y oculta; contraseña incorrecta; cancelar a mitad; desconectar; comprobar verificación y portal si aplica. Anotar entorno y resultado.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado. Tampoco se probó en hardware real el crash a mitad de conexión con oferta de restauración al siguiente arranque.

## Dependencias

- T003–T008 dependen de T001–T002.
- T009–T012 dependen de T003–T005.
- T013–T016 dependen de T009 y de componentes de 001.
- T017–T019 dependen de T009–T012.
- T022 depende de T019–T021.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001, FR-002, FR-003 | T009, T010, T017 |
| FR-004, FR-005, FR-006, FR-007 | T003, T004, T010, T013, T017 |
| FR-008, FR-009 | T014, T017 |
| FR-010, FR-011, FR-012, FR-013 | T007, T010, T018 |
| FR-014, FR-015 | T005, T009, T015 |
| FR-016, FR-017 | T006, T011, T012 |
| FR-018, FR-019, FR-020, FR-021 | T019 |
| FR-022, FR-024, FR-025 | T009, T015, T016 |
| FR-023 | T016 |
| NFR-001–NFR-007 | T005, T006, T008, T010, T017 |
