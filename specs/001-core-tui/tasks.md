# Tasks: Núcleo de la TUI

- **Feature ID**: 001-core-tui
- **Spec**: `specs/001-core-tui/spec.md`
- **Plan**: `specs/001-core-tui/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.
- **Revisión en curso (2026-12-30)**: se conservan todas las tareas en `[ ]` hasta que el coordinador valide la integración root, las pruebas y el QA final; la presencia de código o tests no cierra por sí sola una tarea.

## Fase 1 — Setup

- [ ] T001 Crear `go.mod` (`github.com/k4wai1/wpa-tui`, Go 1.26) y fijar `bubbletea`, `bubbles` y `lipgloss`.
- [ ] T002 [P] Crear `cmd/wpa-tui/main.go` con flags mínimos (`--no-color`, `--ascii`, `--debug`, `--help`, `--version`) y arranque/parada de Bubble Tea.
- [ ] T003 [P] Crear `internal/backend/backend.go` con modelos base (`Capabilities`, `InterfaceInfo`, `RadioState`, `ConnectionState`, `OperationStatus`) y la interfaz `Backend`.
- [ ] T004 [P] Crear `internal/backend/errors.go` con el tipo de error `WPA-TUI-Exxx` y su presentación (título, causa, acción, detalle técnico).
- [ ] T005 [P] Crear `internal/logging/ring.go`: buffer acotado de 500 entradas con redacción de secretos.

## Fase 2 — Pruebas

- [ ] T006 [P] Tests de `RootModel`: navegación entre secciones, foco, apertura/cierre de ayuda y modales.
- [ ] T007 [P] Tests de confirmación: `Cancel` preseleccionado, `Enter` no confirma sin mover el foco, `Esc` cancela.
- [ ] T008 [P] Tests del coordinador de operaciones: una sola operación mutante, cancelación con `Esc`/`Ctrl+C`, vuelta a `idle`.
- [ ] T009 [P] Tests de `NO_COLOR`, `--no-color`, `--ascii` y modo solo lectura.
- [ ] T010 [P] Tests golden de cabecera, barra de ayuda, modal, progreso y toast en 80×24, 60×18 y 120×40.
- [ ] T011 [P] Tests de `internal/backend/errors.go` y de redacción de `internal/logging`.

## Fase 3 — Core

- [ ] T012 Implementar `internal/app/operations.go`: coordinador de operación única con contexto cancelable y estado global.
- [ ] T013 Implementar `internal/app/keys.go`: keybindings globales y ayuda contextual por pantalla.
- [ ] T014 Implementar `internal/app/update.go`: reducción de teclas, mensajes de operación, toasts y modales.
- [ ] T015 Implementar `internal/backend/fake/fake.go` con guiones deterministas (éxito, error, lento, cancelable).

## Fase 4 — UI

- [ ] T016 Implementar `internal/ui/theme.go` y `styles.go`: temas dark/light/auto, detección de `NO_COLOR`, modo ASCII.
- [ ] T017 [P] Implementar componentes `header`, `tabs`, `help`, `toast` y `spinner`.
- [ ] T018 [P] Implementar componentes `list`, `modal` (confirmación), `progress` y `textinput` (búsqueda/filtro).
- [ ] T019 Implementar `internal/app/view.go` y pantallas placeholder de Networks, Saved, Interface, Diagnostics, Logs y Settings con estados loading/empty/error.
- [ ] T020 Implementar aviso de tamaño mínimo (< 60×18) y degradación de layout.

## Fase 5 — Integración

- [ ] T021 Conectar `main.go` con detección de backend, modo solo lectura (UID ≠ 0) y banner persistente.
- [ ] T022 [P] Documentar keybindings, glosario y patrones de UI en `docs/ux-guide.md` (sincronizar con lo implementado).
- [ ] T023 [P] Añadir fixtures y documentación de errores base en `docs/error-catalog.md`.

## Fase 6 — QA

- [ ] T024 QA manual: arranque y salida en `kmscon`/TTY y emulador; redimensionado; `SIGINT`; `NO_COLOR=1`; modo solo lectura sin root. Anotar entorno y resultado.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado. Además, no se ha ejecutado QA PTY/terminal automatizado ni manual.

## Dependencias

- T002–T005 dependen de T001.
- T006–T011 dependen de T003–T005 y T012–T016 según el caso (los tests de UI dependen de T016–T019).
- T019 depende de T016–T018.
- T021 depende de T015 y T019.
- T024 depende de T021–T023.
- Tareas sin dependencia indicada pueden ejecutarse en paralelo si no comparten archivos.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001, FR-002, FR-003 | T002, T017, T019, T021 |
| FR-004, FR-017 | T013, T017, T019 |
| FR-005, FR-019 | T007, T018 |
| FR-006, FR-012 | T008, T012, T018 |
| FR-007, FR-008 | T004, T011, T014, T017 |
| FR-009, FR-020 | T019, T020 |
| FR-010, FR-011, FR-014 | T009, T010, T016 |
| FR-013 | T005, T011, T019 |
| FR-015, FR-016, FR-018 | T014, T019, T021 |
| NFR-001–NFR-004 | T002, T012, T016 |
| NFR-005, NFR-006 | T004, T005, T011 |
| NFR-007 | T006–T011 |
| NFR-008 | T003, T021 |
