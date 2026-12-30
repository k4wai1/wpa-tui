# Tasks: CLI, configuración, ajustes y empaquetado

- **Feature ID**: 007-cli-config-settings
- **Spec**: `specs/007-cli-config-settings/spec.md`
- **Plan**: `specs/007-cli-config-settings/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.
- **Revisión en curso (2026-12-30)**: se conservan todas las tareas en `[ ]` hasta que el coordinador valide Settings, exportación, builds estáticos, pruebas y QA final.

## Fase 1 — Setup

- [ ] T001 [P] Definir `Config`, defaults y validadores en `internal/config/config.go`.
- [ ] T002 [P] Crear `internal/version/version.go` con `Version`, `Commit`, `Date` inyectables.

## Fase 2 — Pruebas

- [ ] T003 [P] Tests de flags: válidos, inválidos, desconocidos, `--help`, `--version` y `--no-tui`. Implementado; pendiente QA manual real.
- [ ] T004 [P] Tests de precedencia flags > entorno > TOML > defaults para cada campo.
- [ ] T005 [P] Tests de TOML: claves desconocidas, valores inválidos, archivo ausente y corrupto.
- [ ] T006 [P] Tests de `Save` atómico y round-trip.
- [ ] T007 [P] Tests de códigos de salida `0`–`7`.
- [ ] T008 [P] Tests golden de la pantalla Settings.

## Fase 3 — Core

- [ ] T009 Implementar `internal/config/load.go`, `save.go` y `toml.go`.
- [ ] T010 Implementar `cmd/wpa-tui/main.go` con parseo de flags, modos (`--help`, `--version`, `--export-diagnostics`, `--no-tui`, TUI), detección de TTY y captura de señales; en no interactivo solo se reporta la operación pendiente por `stderr` sin mutar. Implementado; pendiente QA manual real.
- [ ] T011 Implementar validación al arrancar y avisos por claves desconocidas/valores inválidos.

## Fase 4 — UI

- [ ] T012 Implementar pantalla Settings con selectores, toggles, campos validados, defaults y restauración.
- [ ] T013 Implementar aplicación inmediata de cambios y aviso cuando algo requiera reinicio.

## Fase 5 — Integración

- [ ] T014 Conectar `--export-diagnostics` con el motor de diagnóstico de 006 y reportar la operación pendiente por `stderr` sin ofrecerla, aplicarla ni limpiarla. Implementado; pendiente QA manual real.
- [ ] T015 [P] Documentar flags, variables, TOML, rutas, códigos de salida y privacidad en `README.md` y `docs/architecture.md`.
- [ ] T016 [P] Documentar comandos de build/test y checklist en `AGENTS.md`; verificar build amd64/arm64 con ldflags.

## Fase 6 — QA

- [ ] T017 QA manual: todos los flags en Void, exportar diagnóstico, editar Settings y comprobar persistencia; builds estáticos. Anotar entorno y resultado.
  - **QA pendiente**: No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado. Los builds estáticos tampoco se dan por verificados en esta revisión documental.

## Dependencias

- T003–T008 dependen de T001–T002.
- T009–T011 dependen de T003–T006.
- T012–T013 dependen de T009 y de componentes de 001.
- T014 depende de T010 y de 006.
- T017 depende de T014–T016.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001, FR-002, FR-017 | T003, T010 |
| FR-003 | T007, T010, T014 |
| FR-004, FR-005, FR-006, FR-016 | T004, T005, T009, T011 |
| FR-007, FR-008 | T008, T012, T013 |
| FR-009, FR-010 | T006, T007, T009, T010 |
| FR-011, FR-012 | T010, T015 |
| FR-013, FR-014, FR-015 | T002, T010, T016 |
| NFR-001–NFR-006 | T003, T004, T007, T016, T017 |
