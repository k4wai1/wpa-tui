# Plan técnico: <Título de la feature>

- **Feature ID**: NNN-nombre
- **Spec**: `specs/NNN-nombre/spec.md`
- **Estado**: Borrador | Aprobado | Implementado
- **Fecha**: AAAA-MM-DD
- **Constitución**: v0.1.0

## Resumen técnico

<Enfoque elegido en pocas líneas: qué paquetes se tocan, qué técnica se usa y por qué encaja con la constitución.>

## Arquitectura / estructura de archivos

```
cmd/wpa-tui/                 # entrypoint
internal/app/                # modelo Bubble Tea, enrutado de pantallas, teclas
internal/ui/                 # componentes, tema, estilos, layout
internal/backend/            # interfaz Backend, modelos, errores, capacidades
internal/backend/native/     # implementación Void/runit + wpa_supplicant + dhcpcd
internal/backend/fake/       # backend determinista para tests
internal/config/             # configuración de usuario y defaults
internal/logging/            # buffer de logs y redacción
internal/diag/               # checks de salud y remediaciones
testdata/fixtures/           # salidas reales saneadas de herramientas del sistema
```

- **Responsabilidades**:
  - `<archivo/paquete>`: <qué hace y qué no hace>.

## Decisiones

- **D-01 — <Decisión>**
  - Motivo: <por qué>.
  - Alternativas consideradas: <opción A> (descartada porque <razón>); <opción B> (descartada porque <razón>).
- **D-02 — <Decisión>**
  - Motivo: <por qué>.
  - Alternativas consideradas: <...>.

## Contrato de datos / interfaces

- **Modelos**: <campos y significado>.
- **Métodos del Backend implicados**: <nombres y semántica observable>.
- **Errores**: <códigos `WPA-TUI-Exxx` implicados>.
- **Archivos del sistema**: <rutas, formato, permisos, bloques gestionados>.
- **Compatibilidad**: <entradas inválidas, versiones de herramientas, degradación>.

## Estrategia de pruebas

- **Automáticas** (`go test ./...`): <qué se cubre y con qué casos límite; fixtures usados>.
- **Manuales (QA)**: <pasos concretos, hardware/entorno y resultado esperado>.
- **No cubierto por tests**: <lo que solo puede verificarse a mano>.

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| <riesgo> | baja/media/alta | bajo/medio/alto | <acción> |

## Fases

1. **Setup**: <preparación mínima>.
2. **Pruebas**: <tests que definen el comportamiento>.
3. **Core**: <lógica principal>.
4. **UI**: <pantallas y componentes>.
5. **Integración**: <backend nativo, configuración, documentación>.
6. **QA**: <verificación manual>.
