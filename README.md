# wpa-tui

TUI en Go, limpia e intuitiva, para gestionar **todo** el Wi-Fi en Linux desde la terminal: escanear, conectar, desconectar, configurar perfiles, controlar la radio y la interfaz, cambiar el hostname, diagnosticar y auto-reparar fallos. Pensada para el stack nativo de Void Linux (`runit` + `wpa_supplicant` + `dhcpcd` + `iw` + `rfkill` + `ip`), sin depender de NetworkManager.

> **Estado**: repositorio en fase de **especificación (docs-only)**. No hay código Go todavía; este repo define la constitución, el estándar SDD, las specs y la documentación técnica para construir la aplicación. La interfaz de usuario será **en inglés**; la documentación del repositorio está en español.

## Qué problema resuelve

En Void Linux (y en cualquier Linux sin NetworkManager) conectar a una Wi-Fi implica coordinar radio (`rfkill`), interfaz (`ip`), `wpa_supplicant`, `dhcpcd`, DNS, rutas y verificación de internet. Si un paso falla, las herramientas devuelven mensajes crípticos y el usuario se queda con configuración a medias. `nmtui` no está disponible en este stack.

`wpa-tui` ofrece una única interfaz de terminal que:

- Muestra el estado real de un vistazo (backend, interfaz, radio, SSID, IP, señal).
- Gestiona **todo** el proceso de conexión por etapas visibles y con cancelación.
- Repara automáticamente los fallos conocidos (servicio parado, radio bloqueada, DHCP caído, DNS roto…) y explica los que no puede reparar sola.
- Permite editar perfiles, IPv4/IPv6, DNS, rutas, MTU, MAC, radio, interfaz y hostname, con paridad funcional respecto a `nmtui` en Wi-Fi y extras de diagnóstico/recuperación.
- Nunca destruye configuración ajena: escribe en bloques gestionados, con validación, backups atómicos y rollback.

## Funcionalidades previstas

| Área | Qué incluye | Spec |
| --- | --- | --- |
| Núcleo TUI | Navegación teclado-first, cabecera de estado, ayuda contextual, modales, toasts, temas, `NO_COLOR`, modo ASCII, modo solo lectura | [001-core-tui](specs/001-core-tui/spec.md) |
| Escaneo | Redes en vivo con SSID, seguridad, señal, banda, canal, guardadas, conectadas, ocultas, multi-interfaz, estado de radio | [002-wifi-scanning](specs/002-wifi-scanning/spec.md) |
| Conexión | Pipeline Preflight → Prepare → Authenticate → Address → Resolve/Routes → Verify → Done; credenciales WPA/WPA2/WPA3/WEP/abierta/Enterprise básico; IP estática/DHCP; verificación de internet y portal cautivo; rollback | [003-connection-flow](specs/003-connection-flow/spec.md) |
| Gestión | Perfiles guardados (conectar, editar, olvidar, prioridad, autoconnect), IPv4/IPv6/DNS/rutas/MTU/MAC, radio on/off, interfaz up/down, hostname | [004-network-management](specs/004-network-management/spec.md) |
| Orquestación | Backend abstracto, backend nativo Void/runit, servicios runit/systemd/OpenRC, privilegios, lock, escritura atómica, runner sin shell | [005-system-orchestration](specs/005-system-orchestration/spec.md) |
| Diagnóstico | Checks de salud, catálogo `WPA-TUI-Exxx`, remediación con política `ask`/`safe-auto`/`off`, asistente "Why can't I connect?", informe exportable redactado | [006-diagnostics-recovery](specs/006-diagnostics-recovery/spec.md) |
| CLI y ajustes | Flags, variables de entorno, TOML de usuario, pantalla Settings, códigos de salida, build estático, privacidad | [007-cli-config-settings](specs/007-cli-config-settings/spec.md) |

Paridad detallada con `nmtui` y extras: [docs/nmtui-parity.md](docs/nmtui-parity.md).

## Stack técnico

- **Lenguaje**: Go ≥ 1.26, binario estático `CGO_ENABLED=0` para `linux/amd64` y `linux/arm64`.
- **TUI**: Bubble Tea + Bubbles + Lip Gloss.
- **Backend nativo**: `wpa_supplicant`/`wpa_cli`/`wpa_passphrase`, `dhcpcd`, `iw`, `rfkill`, `ip`, `sv` (runit; también `systemctl`/`rc-service` según init).
- **Sin daemon, sin shell intermedio, sin telemetría**.

## Documentación SDD

- [Constitución](.specify/memory/constitution.md) — principios no negociables del proyecto.
- Plantillas SDD: [spec](.specify/templates/spec-template.md), [plan](.specify/templates/plan-template.md), [tasks](.specify/templates/tasks-template.md).
- [AGENTS.md](AGENTS.md) — reglas operativas para agentes y desarrolladores: comandos, gates, convenciones, checklist.
- Especificaciones (cada una con `spec.md`, `plan.md` y `tasks.md`):
  - [001-core-tui](specs/001-core-tui/spec.md)
  - [002-wifi-scanning](specs/002-wifi-scanning/spec.md)
  - [003-connection-flow](specs/003-connection-flow/spec.md)
  - [004-network-management](specs/004-network-management/spec.md)
  - [005-system-orchestration](specs/005-system-orchestration/spec.md)
  - [006-diagnostics-recovery](specs/006-diagnostics-recovery/spec.md)
  - [007-cli-config-settings](specs/007-cli-config-settings/spec.md)
- Documentación técnica:
  - [docs/architecture.md](docs/architecture.md) — capas, contrato `Backend`, flujo, concurrencia, rutas y errores.
  - [docs/backends.md](docs/backends.md) — stack Void/runit, matriz de comandos, bloques gestionados, servicios e init.
  - [docs/ux-guide.md](docs/ux-guide.md) — pantallas, layout, keybindings, glosario y accesibilidad.
  - [docs/nmtui-parity.md](docs/nmtui-parity.md) — paridad con nmtui y extras.
  - [docs/error-catalog.md](docs/error-catalog.md) — catálogo `WPA-TUI-Exxx` y escaleras de remediación.
  - [docs/testing-strategy.md](docs/testing-strategy.md) — pirámide de tests, fixtures, escenarios y QA manual.

## Flujo de trabajo (SDD)

1. **Constitución** → principios que toda feature debe cumplir.
2. **Spec** → problema, historias de usuario, requisitos `FR-xxx`/`NFR-xxx`, criterios de aceptación y fuera de alcance.
3. **Plan** → decisiones técnicas, estructura de archivos, contratos, riesgos y fases.
4. **Tasks** → tareas por fases con checkboxes, dependencias y trazabilidad.
5. **Implementación** → solo lo especificado; si aparece algo nuevo, primero se actualiza la spec.
6. **Verificación** → `go test`, golden files, revisión estática y QA manual anotado en `tasks.md`.

Ninguna feature se implementa sin su spec/plan/tasks aprobados. El orden recomendado de implementación es: 005 (base de backend) → 001 (shell TUI) → 002 (escaneo) → 004 (perfiles/interface) → 003 (conexión) → 006 (diagnóstico/remediación) → 007 (CLI/ajustes), ajustando dependencias según lo indicado en cada `tasks.md`.

## Privacidad

Sin telemetría, sin analytics y sin envío de informes. Las únicas salidas de red son las comprobaciones configurables de conectividad y portal cautivo (gateway, DNS de verificación, HTTP de verificación), que pueden desactivarse en Settings. Ver [docs/architecture.md](docs/architecture.md#8-privacidad-y-red).

## Licencia y autoría

- Licencia: **GPL-3.0-or-later** (ver [LICENSE](LICENSE)).
- Autor y mantenedor: **k4wai1**.
