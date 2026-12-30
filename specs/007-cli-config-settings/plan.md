# Plan técnico: CLI, configuración, ajustes y empaquetado

- **Feature ID**: 007-cli-config-settings
- **Spec**: `specs/007-cli-config-settings/spec.md`
- **Estado**: En revisión
- **Seguimiento**: existe parser TOML propio y modelo Settings con tests. `main.go` ya resuelve la ruta XDG por defecto y `options.go` ya documenta las variables de log, ambos con tests; quedan preferencias/timeouts, validación de exportación TUI, revisión de TOML corrupto y builds/QA finales. Ver `spec.md`.
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0

## Resumen técnico

`cmd/wpa-tui` parsea flags con la librería estándar (`flag` o parser mínimo propio para soportar `--flag` y errores controlados), resuelve la precedencia flags > entorno > TOML > defaults y construye un `config.Config` validado que se inyecta en la app. La pantalla Settings edita el mismo struct y persiste el TOML atómicamente. El build usa ldflags para versión/commit/fecha. `--export-diagnostics` ejecuta el diagnóstico de 006 sin iniciar la TUI.

## Arquitectura / estructura de archivos

```
cmd/wpa-tui/main.go, options.go # flags, --help, --version, exportación y códigos de salida
internal/config/
  config.go                    # struct Config, defaults, validación
  load.go                      # precedencia flags > env > TOML > defaults
  save.go                      # escritura atómica del TOML de usuario
  toml.go                      # parser/escritor TOML mínimo propio
internal/app/screens/settings.go # formulario de ajustes, defaults, restaurar y validación
internal/app/settings.go        # conversión y persistencia de valores de Settings
internal/version/version.go     # Version, Commit, Date inyectables por ldflags
```

- **Responsabilidades y estructura real**:
  - Settings está en `internal/app/screens/settings.go`; no existe el subdirectorio `internal/app/screens/settings/` previsto inicialmente.
  - `internal/config`: única fuente de defaults y validación; no conoce la UI ni el backend.
  - `cmd/wpa-tui`: decide modo TUI vs `--help`/`--version`/`--export-diagnostics` y traduce errores a códigos de salida.
  - Pantalla Settings: edita `Config`, valida y persiste; no implementa reglas de negocio.

## Decisiones

- **D-01 — TOML mínimo propio o dependencia acotada**
  - Motivo: el esquema es plano (claves simples, sin tablas anidadas salvo `timeouts`); un parser mínimo reduce dependencias y superficie. Si se necesita robustez TOML completa, se justifica una dependencia (p. ej. `BurntSushi/toml`) en enmienda de constitución.
  - Alternativas consideradas: JSON (descartado: peor para edición humana); YAML (descartado: dependencia y ambigüedad); TOML con dependencia desde el inicio (válido si el parser propio se vuelve costoso).
- **D-02 — Precedencia explícita y testeada**
  - Motivo: comportamiento predecible para usuarios y scripts.
  - Alternativas consideradas: solo flags (descartado: sin persistencia de preferencias); solo archivo (descartado: sin overrides puntuales).
- **D-03 — Settings edita el mismo `Config` que se carga al inicio**
  - Motivo: una sola representación y validación; evitar divergencias.
  - Alternativas consideradas: estado separado de UI (descartado: duplicación y bugs).
- **D-04 — ldflags para versión**
  - Motivo: sin archivos generados ni `go generate`; `--version` refleja el build.
  - Alternativas consideradas: `debug.ReadBuildInfo` (útil como complemento, pero no garantiza commit/fecha en builds locales).
- **D-05 — Códigos de salida documentados y centralizados**
  - Motivo: scripts y empaquetadores pueden distinguir errores; tests directos.
  - Alternativas consideradas: solo 0/1 (descartado: ambiguo).

## Contrato de datos / interfaces

- **Modelo `Config`**: todos los campos de FR-006 con tipos y validadores; `Defaults()` y `Validate()`.
- **Funciones**: `Load(flags, env, path) (Config, []Warning, error)`, `Save(path, Config) error`.
- **Rutas**: `$XDG_CONFIG_HOME/wpa-tui/config.toml`; estado `/var/lib/wpa-tui`; runtime `/run/wpa-tui`.
- **Códigos de salida**: `0`–`7` según FR-010.

## Estrategia de pruebas

- **Automáticas**:
  - Parseo de flags: válidos, inválidos, desconocidos, `--help`, `--version`.
  - Precedencia flags > env > archivo > defaults para cada campo.
  - TOML: claves desconocidas, valores inválidos, archivo ausente, archivo corrupto.
  - `Save` atómico y round-trip.
  - Códigos de salida `0`–`7` con `main` testeable.
  - Inyección de versión con ldflags (test de build o de variable).
  - Golden de Settings.
- **Manuales (QA)**: ejecutar todos los flags en Void, exportar diagnóstico, editar Settings y reiniciar la app para comprobar persistencia.
- **No cubierto por tests**: empaquetado real en `xbps` (fuera de alcance v1).

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| Parser TOML propio incompleto | media | medio | Alcance mínimo documentado + tests; migrar a dependencia si crece |
| Divergencia entre defaults de código y docs | media | medio | Test que valida claves contra README/docs |
| Secretos en configuración de usuario | baja | medio | La config de usuario no contiene secretos; test y documentación |
| Flags inconsistentes entre versiones | baja | medio | Tests de `--help` y versionado semántico |

## Fases

1. **Setup**: struct `Config`, defaults, `internal/version`.
2. **Pruebas**: flags, precedencia, TOML, códigos de salida y Settings golden.
3. **Core**: `load.go`, `save.go`, `toml.go`, `main.go` con modos.
4. **UI**: pantalla Settings con todos los controles y restauración de defaults.
5. **Integración**: `--export-diagnostics`, captura de señales, build con ldflags, documentación de privacidad.
6. **QA**: flags y Settings en Void; builds amd64/arm64.
