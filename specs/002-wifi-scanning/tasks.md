# Tasks: Descubrimiento y escaneo de redes Wi-Fi

- **Feature ID**: 002-wifi-scanning
- **Spec**: `specs/002-wifi-scanning/spec.md`
- **Plan**: `specs/002-wifi-scanning/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.
- **Revisión en curso (2026-12-30)**: se conservan todas las tareas en `[ ]` hasta que el coordinador valide la integración, las pruebas native/fake y el QA final.

## Fase 1 — Setup

- [ ] T001 [P] Definir modelos `BSS`, `Network`, `ScanResult` en `internal/backend/scan.go`.
- [ ] T002 [P] Crear fixtures saneados `testdata/fixtures/iw-scan.txt`, `wpa_cli-scan-results.txt` y `rfkill-list.txt`.

## Fase 2 — Pruebas

- [ ] T003 [P] Tests del parser `iw` en `internal/backend/parse/iw_test.go` (bandas, seguridades, oculto, SSID con control/UTF-8, bloques incompletos).
- [ ] T004 [P] Tests del parser `wpa_cli` en `internal/backend/parse/wpa_cli_test.go`.
- [ ] T005 [P] Tests de agrupación por SSID, orden por defecto, ciclado de orden y filtro.
- [ ] T006 [P] Tests de saneado de SSID (sin escapes ANSI ni caracteres de control).
- [ ] T007 [P] Tests golden de la pantalla Networks en todos sus estados.

## Fase 3 — Core

- [ ] T008 Implementar `internal/backend/parse/iw.go` y `wpa_cli.go`.
- [ ] T009 Implementar `internal/backend/parse/rfkill.go`.
- [ ] T010 Implementar `internal/backend/native/scan.go` con timeout, `LC_ALL=C`, cancelación y fallback `wpa_cli`.
- [ ] T011 Implementar `internal/backend/native/radio.go` (lectura y cambio con `rfkill`).
- [ ] T012 Implementar `internal/backend/fake/fake_scan.go` con escenarios deterministas.

## Fase 4 — UI

- [ ] T013 Implementar `internal/app/screens/networks/model.go`, `update.go` y `view.go` con lista, detalle y selección.
- [ ] T014 Implementar banners y acciones para radio apagada/bloqueada, sin interfaz y error de permisos.
- [ ] T015 Implementar filtro (`/`), orden (`s`), refresco manual (`r`) y entrada `Connect to hidden network…`.
- [ ] T016 Implementar refresco automático con ticker pausable y hora del último escaneo.

## Fase 5 — Integración

- [ ] T017 Conectar Networks con la cabecera global, selección de interfaz y acción de conexión de 003.
- [ ] T018 [P] Actualizar `docs/backends.md` con los comandos y parsers de escaneo.
- [ ] T019 [P] Actualizar `docs/ux-guide.md` con la pantalla Networks y sus teclas.

## Fase 6 — QA

- [ ] T020 QA manual: escanear redes reales 2.4 GHz y 5 GHz, red oculta, radio apagada con `rfkill`, y sin root. Anotar entorno y resultado.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.

## Dependencias

- T003–T007 dependen de T001–T002.
- T008–T012 dependen de T003–T004 (parsers).
- T013–T016 dependen de T012 y de los componentes de 001.
- T017 depende de T013–T016.
- T020 depende de T017–T019.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001, FR-002, FR-003 | T005, T008, T013 |
| FR-004, FR-017 | T010, T012 |
| FR-005, FR-016 | T013, T017 |
| FR-006, FR-007 | T012, T016 |
| FR-008 | T005, T015 |
| FR-009, FR-011, FR-012 | T011, T014 |
| FR-010 | T017 |
| FR-013, FR-015 | T015, T017 |
| FR-014 | T006, T013 |
| NFR-001–NFR-006 | T010, T016, T020 |
| NFR-007 | T014, T020 |
