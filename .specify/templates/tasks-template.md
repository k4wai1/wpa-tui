# Tasks: <Título de la feature>

- **Feature ID**: NNN-nombre
- **Spec**: `specs/NNN-nombre/spec.md`
- **Plan**: `specs/NNN-nombre/plan.md`
- **Leyenda**: `[P]` = paralelizable (no comparte archivos ni depende de otra tarea en curso); `[ ]` pendiente; `[x]` hecha.
- **Política [P]**: una tarea puede marcarse `[P]` solo si trabaja sobre archivos distintos de las demás tareas de su misma fase y no necesita el resultado de ninguna de ellas. Ante la duda, no se marca `[P]`.

## Fase 1 — Setup

- [ ] T001 [P] <Preparación del entorno o de archivos base>
- [ ] T002 [P] <...>

## Fase 2 — Pruebas

- [ ] T003 [P] <Test de ... en ...>
- [ ] T004 [P] <...>

## Fase 3 — Core

- [ ] T005 <Implementación de la lógica principal en ...>
- [ ] T006 [P] <...>

## Fase 4 — UI

- [ ] T007 [P] <Pantalla o componente ...>
- [ ] T008 [P] <...>

## Fase 5 — Integración

- [ ] T009 <Backend nativo / configuración / documentación>
- [ ] T010 [P] <...>

## Fase 6 — QA

- [ ] T011 QA manual: <pasos y resultado esperado>

## Dependencias

- T003 depende de T001.
- T005 depende de T003.
- T009 depende de T005 y T007.
- T011 depende de T009 y T010.
- Tareas sin dependencia indicada pueden ejecutarse en paralelo si no comparten archivos.

## Trazabilidad

| Requisito | Tareas |
| --- | --- |
| FR-001 | T003, T005 |
| NFR-001 | T009, T011 |
