# AGENTS.md — Guía para agentes

Guía rápida para trabajar en wpa-tui. La documentación y los mensajes de commit van en **español**; el código, los identificadores, los nombres de archivo y **todo el texto visible de la interfaz** van en **inglés**.

## Propósito

TUI en Go, estática y sin daemon, para gestionar Wi-Fi en Linux (objetivo principal: Void Linux con `runit` + `wpa_supplicant` + `dhcpcd` + `iw` + `rfkill` + `ip`). Debe cubrir al menos la funcionalidad de `nmtui` en Wi-Fi y añadir orquestación completa de la conexión, diagnóstico, auto-reparación y rollback. El repositorio está actualmente en fase **docs-only** (sin código).

## Reglas clave de la constitución

El texto completo está en `.specify/memory/constitution.md`. Resumen operativo:

1. **TUI primero, teclado primero, UI en inglés**: toda acción alcanzable por teclado, ayuda contextual (`?`), estados loading/empty/error explícitos, mensajes accionables.
2. **SDD**: todo cambio nace de una spec (`specs/NNN-nombre/` con `spec.md`, `plan.md`, `tasks.md`). No hay comportamiento sin requisito y tarea trazable.
3. **Backend único**: la UI y los orquestadores nunca ejecutan comandos ni leen `/etc`, `/sys`, `/proc`; todo pasa por `internal/backend.Backend`. El backend nativo de Void es la primera implementación.
4. **Orquestación y auto-recuperación**: pipeline de conexión con etapas, remediaciones clasificadas (`safe`/`disruptive`/`destructive`), rollback garantizado, operaciones idempotentes. Lo disruptivo/destructivo requiere confirmación explícita.
5. **Seguridad y privacidad**: mutaciones solo con root (sin escalada interna); sin secretos en logs, errores, argv ni informes; escritura atómica con backup y permisos `0600`; sin shell intermedio; sin telemetría.
6. **Go estático y dependencias mínimas**: `CGO_ENABLED=0`; solo `bubbletea`, `bubbles`, `lipgloss` y transitivas; herramientas del sistema documentadas en `docs/backends.md`.
7. **UX limpia y accesible**: sin dependencia exclusiva del color, `NO_COLOR`, modo ASCII, 80×24 y degradación a 60×18, UI receptiva con operaciones asíncronas cancelables.
8. **Testabilidad**: tests sin red ni sistema real (runner/backend fake, `t.TempDir()`), fixtures saneados, golden files, QA manual anotado en `tasks.md`.
9. **Documentación viva**: README, AGENTS, docs y specs sincronizados.

## Comandos (cuando exista `go.mod`)

```bash
gofmt -l .
go vet ./...
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=dev -X main.commit=$(git rev-parse --short HEAD) -X main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o /tmp/wpa-tui ./cmd/wpa-tui
```

- Cross-compile: `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ...`.
- Actualmente no existe `go.mod`: las tareas de implementación de `specs/*/tasks.md` están pendientes (`[ ]`).
- Dependencias permitidas: `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/bubbles`, `github.com/charmbracelet/lipgloss` (versiones ya disponibles en la caché del autor: `v1.3.10`, `v0.21.0`, `v1.1.0`). Cualquier otra requiere justificación en la spec/plan y enmienda de constitución.

## Dónde va cada cosa

- **Constitución**: `.specify/memory/constitution.md`.
- **Plantillas**: `.specify/templates/{spec,plan,tasks}-template.md`.
- **Specs**: `specs/NNN-nombre/` (`spec.md`, `plan.md`, `tasks.md`).
- **Documentación técnica**: `docs/` (`architecture.md`, `backends.md`, `ux-guide.md`, `nmtui-parity.md`, `error-catalog.md`, `testing-strategy.md`).
- **Código futuro**:
  - `cmd/wpa-tui/` — entrypoint, flags, modos, códigos de salida.
  - `internal/app/` — modelo Bubble Tea, pantallas, teclas, coordinador de operaciones.
  - `internal/ui/` — tema, estilos, componentes.
  - `internal/connect/` — pipeline de conexión, etapas, rollback.
  - `internal/diag/` — catálogo de errores, checks, remediación, informes.
  - `internal/backend/` — interfaz `Backend`, modelos, errores.
  - `internal/backend/native/` — implementación Void/runit, runner, lock, configstore, servicios.
  - `internal/backend/fake/` — backend determinista para tests.
  - `internal/config/` — configuración de usuario, TOML, defaults.
  - `internal/logging/` — buffer de logs con redacción.
  - `internal/version/` — versión inyectada por ldflags.
  - `testdata/fixtures/` — salidas reales saneadas de herramientas del sistema.
- **Licencia**: `LICENSE` (GPL-3.0-or-later).

## Reglas de código (al implementar)

- **Idioma**: identificadores, paquetes, archivos, comentarios de código y strings de UI en inglés. Documentación y commits en español.
- **UI sin sistema**: `internal/ui`, `internal/app` y `internal/app/screens` no importan `os/exec` ni acceden a `/etc`, `/sys`, `/proc` ni `/run`. Todo a través de `Backend`.
- **Ejecución de comandos**: solo en `internal/backend/native` mediante el `Runner`; `argv` explícito, sin `sh -c`, `LC_ALL=C`, timeout y cancelación del grupo de procesos.
- **Secretos**: usar tipos dedicados (`Secret`) con `String()` redactado; nunca pasar contraseñas por `argv`; nunca escribirlas en logs, informes ni errores.
- **Archivos del sistema**: escritura atómica (temp en el mismo directorio + `fsync` + `rename`), backup previo con retención 5, validación con la herramienta (`wpa_supplicant -t`, `dhcpcd -t`) antes de instalar, permisos `0600` si hay secretos.
- **Configuración gestionada**: bloques `# wpa-tui:<id>` en `wpa_supplicant.conf` y marcadores `# >>> wpa-tui managed: <iface> >>>`/`# <<< ... <<<` en `dhcpcd.conf`; nunca modificar ni reformatear bloques ajenos.
- **Errores**: normalizar a `WPA-TUI-Exxx` (`docs/error-catalog.md`); añadir un código exige entrada en el catálogo, tipo, test y actualización de la spec 006.
- **Operaciones**: idempotentes, con lock exclusivo (`/run/wpa-tui/lock`), cancelables por contexto y con rollback si mutan.
- **Privacidad**: sin telemetría; únicas salidas de red: verificación configurable de gateway/DNS/HTTP/portal.
- **Tests**: sin red ni sistema real; usar `Runner`/`Backend` fake, `t.TempDir()`, fixtures saneados y golden files con actualización explícita.
- **Estilo Go**: `gofmt`, `go vet`, funciones cortas, errores envueltos con contexto (`fmt.Errorf("...: %w", err)`), sin dependencias no justificadas.

## Convenciones de specs

- Cada requisito tiene ID estable (`FR-xxx`, `NFR-xxx`, `US-xx`) y se referencia en la trazabilidad de `tasks.md`.
- Los requisitos no se borran: si cambian, se editan y se anota el motivo en la spec.
- Los estados de spec/plan son `Borrador`, `En revisión`, `Aprobada`, `Implementada`.
- Las tareas usan `- [ ] TNNN [P] ...`; `[P]` solo si no comparte archivos ni depende de otra tarea de la misma fase.
- Antes de implementar una spec, revisar sus preguntas abiertas y resolverlas o dejarlas explícitamente aceptadas en la spec/plan.

## Checklist antes de dar una tarea por terminada (cuando haya código)

- [ ] `gofmt -l .` sin salida; `go vet ./...` en verde.
- [ ] `CGO_ENABLED=0 go test -count=1 ./...` en verde.
- [ ] `CGO_ENABLED=0 go build` estático correcto (amd64 y, si aplica, arm64).
- [ ] Sin dependencias fuera de las permitidas.
- [ ] `internal/ui` e `internal/app` sin `os/exec` ni rutas del sistema.
- [ ] Sin secretos en logs, errores, argv, fixtures ni informes.
- [ ] Spec, plan y tasks de la feature actualizados; tareas completadas con `[x]`.
- [ ] Trazabilidad requisito → tareas/tests al día.
- [ ] QA manual anotado en `tasks.md` (entorno, terminal, resultado); si no se pudo probar en hardware real, la tarea queda `[ ]` y se indica.
- [ ] Documentación afectada actualizada (README, AGENTS, docs, catálogo de errores).
- [ ] Cambios limitados al alcance de la spec; sin tocar archivos ajenos.

## Estilo de commits

Conventional Commits, en español, imperativo y conciso:

- `feat: ...` nueva funcionalidad
- `fix: ...` corrección de errores
- `docs: ...` documentación, specs y plantillas
- `test: ...` tests
- `chore: ...` mantenimiento, configuración

Ejemplos: `docs: crea spec 003 de conexión`, `feat: añade escaneo con iw`, `test: cubre parser de wpa_cli`. Un commit por cambio lógico; no mezclar refactor y feature.

## Identidad y licencia

- Identidad pública única: **k4wai1**. No escribir nombres legales, correos personales, tokens ni rutas locales privadas en el repositorio.
- Licencia por defecto: `GPL-3.0-or-later` (`LICENSE`).
- No hacer commit de binarios, secretos, configuraciones reales de red ni fixtures con datos personales.
