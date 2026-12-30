# Tasks: Gestión de perfiles, interfaces y hostname

- **Feature ID**: 004-network-management
- **Spec**: `specs/004-network-management/spec.md`
- **Plan**: `specs/004-network-management/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.
- **Revisión en curso (2026-12-30)**: se conservan todas las tareas en `[ ]` mientras se completan las pantallas, las pruebas nativas y la validación del coordinador.

## Fase 1 — Setup

- [ ] T001 [P] Definir `Profile`, `IPv4Config`, `IPv6Config`, `InterfaceDetail` y `Hostname` en `internal/backend`.
- [ ] T002 [P] Crear fixtures `testdata/fixtures/wpa_supplicant.conf.mixed`, `dhcpcd.conf.mixed` y `networks.json.sample`.

## Fase 2 — Pruebas

- [ ] T003 [P] Tests de parser/escritor de `wpa_supplicant.conf`: bloques gestionados/ajenos, enterprise, comentarios, round-trip byte a byte de lo ajeno.
- [ ] T004 [P] Tests de parser/escritor de `dhcpcd.conf`: bloques por interfaz, estático, DNS, rutas, MTU, round-trip de lo ajeno.
- [ ] T005 [P] Tests de validación de todos los campos del editor (SSID, WEP, PSK, IPv4/IPv6, DNS, rutas, MTU, MAC, hostname).
- [ ] T006 [P] Tests de `ProfileStore`: prioridad, autoconnect, altas/bajas, persistencia y rollback.
- [ ] T007 [P] Tests golden de Saved, editor (incluido 60×18), diff y pantalla Interface.

## Fase 3 — Core

- [ ] T008 Implementar `internal/config/wpa/parser.go`, `writer.go` y `validate.go`.
- [ ] T009 Implementar `internal/config/dhcpcd/parser.go`, `writer.go` y `validate.go`.
- [ ] T010 Implementar `internal/config/profiles.go` (metadatos, prioridad, autoconnect).
- [ ] T011 Implementar `internal/backend/native/profiles.go` con vista previa de cambios, backup, validación y recarga.

## Fase 4 — UI

- [ ] T012 Implementar pantalla Saved (`model.go`, `update.go`, `view.go`) con acciones y confirmaciones.
- [ ] T013 Implementar editor de perfil por secciones con validación en vivo, revelado de contraseña y diff.
- [ ] T014 Implementar pantalla Interface: radio, interfaces, enlace, selección de interfaz y hostname.
- [ ] T015 Implementar diálogo de confirmación reforzada para perfiles ajenos y vista previa de diff.

## Fase 5 — Integración

- [ ] T016 Implementar `internal/backend/native/interface.go` (ip link, MAC, driver) y `hostname.go`.
- [ ] T017 Conectar Saved con el flujo de conexión de 003 y con la cabecera global.
- [ ] T018 [P] Documentar formato de bloques gestionados, archivos y validaciones en `docs/backends.md`.
- [ ] T019 [P] Documentar pantallas Saved/Interface y teclas en `docs/ux-guide.md`.

## Fase 6 — QA

- [ ] T020 QA manual: editar perfil real, cambiar hostname y restaurarlo, apagar/encender radio, verificar integridad de archivos. Anotar entorno y resultado.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.

## Dependencias

- T003–T007 dependen de T001–T002.
- T008–T011 dependen de T003–T006.
- T012–T015 dependen de T011 y de componentes de 001.
- T016–T017 dependen de T011.
- T020 depende de T017–T019.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001, FR-002, FR-018 | T012 |
| FR-003, FR-004 | T005, T013 |
| FR-005, FR-006, FR-007 | T003, T004, T008, T009, T011, T015 |
| FR-008, FR-009 | T006, T010, T011 |
| FR-010, FR-011, FR-013 | T014, T016 |
| FR-012 | T005, T014, T016 |
| FR-014 | T011, T013, T015 |
| FR-015, FR-016, FR-017 | T011, T012, T014 |
| NFR-001–NFR-006 | T003, T004, T007, T011, T020 |
