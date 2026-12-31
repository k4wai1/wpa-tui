# wpa-tui

TUI en Go, estática y sin daemon, para gestionar Wi-Fi en Linux desde la terminal: escanear, conectar, desconectar, configurar perfiles, controlar la radio y la interfaz, cambiar el hostname, diagnosticar y auto-reparar fallos. El objetivo principal es Void Linux con `runit` + `wpa_supplicant` + `dhcpcd` + `iw` + `rfkill` + `ip`, sin depender de NetworkManager.

> **Estado (2026-12-30)**: el repositorio ya contiene implementación Go y pruebas, pero el proyecto está en **integración activa**, no en fase docs-only ni listo para uso sobre un sistema real. Las specs 001–007 y sus planes están **En revisión**. La integración root, funciones de pantallas y suites native/fake continúan en desarrollo; las tareas permanecen sin marcar hasta la validación final del coordinador.
>
> **No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.** Tampoco se da por realizado el QA PTY/terminal ni la verificación final de builds amd64/arm64.

La interfaz de usuario está en inglés; la documentación y los mensajes de commit están en español.

## Qué problema resuelve

En Void Linux y otros sistemas sin NetworkManager, conectar a una Wi-Fi implica coordinar radio (`rfkill`), interfaz (`ip`), `wpa_supplicant`, `dhcpcd`, DNS, rutas y verificación de conectividad. `wpa-tui` pretende reunir ese proceso en una interfaz de terminal con progreso, errores accionables, configuración reversible y diagnóstico, en lugar de exigir recordar y encadenar comandos manualmente.

## Implementación actual y límites conocidos

La tabla distingue el código existente del cumplimiento completo de cada spec. Que exista una implementación parcial no implica que la feature esté terminada.

| Área | Código presente (no implica cumplimiento completo) | Limitaciones verificadas y validación pendiente | Spec |
| --- | --- | --- | --- |
| Núcleo TUI | Modelo raíz, navegación, coordinador, componentes, seis pantallas, temas, logging y goldens | Integración root y QA PTY/terminal pendientes de validación final; OSC 11 no está cableado al arranque (`auto` usa fallback `dark`); rendimiento sin medir | [001](specs/001-core-tui/spec.md) |
| Escaneo | Modelos, parsers `iw`/`wpa_cli`/`rfkill`, agrupación, filtro/orden, radio, backend fake, vista Networks y refresco automático pausable | `Interfaces` ejecuta `iw dev`, por lo que el flujo completo aún requiere `iw` aunque `Scan` tenga fallback a `wpa_cli`; BSSID no es editable en la UI; suite final y QA con hardware pendientes | [002](specs/002-wifi-scanning/spec.md) |
| Conexión | Pipeline, backend nativo de conexión/verificación, credenciales redactadas, SSID oculto editable, Advanced settings, campos Enterprise/TLS y vistas de progreso/resultado | El hook `CredentialRetry` no se asigna en `startConnect`; la restauración de snapshot no reactiva por sí sola una conexión previa; integración root, pruebas finales y QA real pendientes | [003](specs/003-connection-flow/spec.md) |
| Gestión | Parsers/escritores WPA/dhcpcd, metadatos, validadores, `ProfileStore`, backend nativo y editores Saved/Interface con campos avanzados | El borrado de perfiles ajenos sigue rechazado (difiere de la propuesta abierta); BSSID no es editable; validación final de tests nativos y QA de archivos/radio/hostname pendientes | [004](specs/004-network-management/spec.md) |
| Orquestación | Contrato `Backend` (incluye `CompletePending` obligatorio), runner real/fake, backend nativo/fake, servicios runit/systemd/OpenRC, lock, estado, snapshots, configstore, detección WPA desde `proc` y fixture DHCP | Detección de ruta WPA y `dhcpcd-status.txt` presentes con tests; `pending-op.json` y `snapshots/` se guardan en `$XDG_STATE_HOME/wpa-tui/` (fallback `~/.local/state/wpa-tui/`); un error de `CompletePending` revierte la conexión; integración, suite/cobertura final y QA en init reales pendientes | [005](specs/005-system-orchestration/spec.md) |
| Diagnóstico | Catálogo `E001`–`E019`, motor, políticas, informes texto/JSON, asistente, recuperación al arranque (`internal/recovery`), pantallas y tests | La recuperación al arrancar **ofrece** restaurar con confirmación explícita (modal Decline/Restore/Details; nada se aplica hasta Restore): Decline conserva `pending-op.json` y el snapshot y se vuelve a ofrecer en el siguiente arranque; `E019` deja el manifiesto intacto; sin snapshot se ofrece la remediación `safe` `E006/1`; `--no-tui`/sin TTY solo reporta por `stderr` sin mutar; un pendiente sin resolver bloquea nuevas conexiones; el lock se libera antes de la TUI. Pendientes: checks completos agregados (10 entradas), sin check `dmesg`, logs del sistema ni portapapeles; varias remediaciones nativas no implementadas; exportación TUI cableada mediante `interactiveReportExporter`, pendiente de validación; QA real pendiente | [006](specs/006-diagnostics-recovery/spec.md) |
| CLI y ajustes | Flags, precedencia, TOML propio, guardado atómico, versión, códigos `0`–`7`, exportación CLI/TUI, modelo Settings y tests | Settings no expone todos los timeouts/preferencias; `main` ya resuelve la ruta XDG por defecto y la ayuda lista las variables de log; exportación TUI cableada; comportamiento ante TOML corrupto, suite y builds/QA finales pendientes | [007](specs/007-cli-config-settings/spec.md) |

Los detalles y decisiones abiertas están en cada `spec.md`; `tasks.md` es la lista de trabajo pendiente de validación, no un informe de features terminadas.

## Stack técnico

- **Lenguaje**: Go 1.26 (`go.mod`), binario estático con `CGO_ENABLED=0` para `linux/amd64` y `linux/arm64`.
- **TUI**: `bubbletea v1.3.10`, `bubbles v0.21.0` y `lipgloss v1.1.0`, más dependencias transitivas.
- **Backend nativo**: `wpa_supplicant`/`wpa_cli`, `dhcpcd`, `iw`, `rfkill`, `ip`, `hostname`/`hostnamectl` y `sv`/`systemctl`/`rc-service` según init.
- **Configuración**: parser TOML mínimo propio; no hay dependencia TOML externa.
- **Sin daemon, sin shell intermedio, sin telemetría y sin escalada interna de privilegios**.

## Instalación en Void Linux

Instalación rápida con un solo comando (no requiere clonar el repositorio ni tener Go):

```bash
curl -fsSL https://github.com/k4wai1/wpa-tui/releases/latest/download/install-void.sh | sh
```

Para ver el plan sin modificar nada:

```bash
curl -fsSL https://github.com/k4wai1/wpa-tui/releases/latest/download/install-void.sh | sh -s -- --dry-run
```

También funciona desde un checkout local (en ese caso compila el código del checkout):

```bash
git clone https://github.com/k4wai1/wpa-tui.git
cd wpa-tui
./scripts/install-void.sh --dry-run   # muestra el plan sin modificar nada
./scripts/install-void.sh             # pide confirmación y usa sudo/doas como root
```

Qué hace el instalador [`scripts/install-void.sh`](scripts/install-void.sh):

- **Avisa antes de continuar** de que `wpa-tui` usa **`wpa_supplicant`** (con `wpa_cli`, `dhcpcd`, `iw`, `rfkill` e `ip`) y **no** NetworkManager, `iwd` ni ConnMan; mezclarlos puede romper la conectividad o la configuración de red. También avisa si detecta esos servicios instalados/habilitados.
- **Comprueba las herramientas/dependencias antes de instalar**: valida los paquetes que falten con `xbps-install -Sn` y los instala como root con `xbps-install -Sy` (`wpa_supplicant`, `dhcpcd`, `iw`, `iproute2`, `util-linux`, `runit`, `inetutils-hostname`; `go`/`git` solo si va a compilar desde fuente).
- **Descarga el último release** desde [GitHub Releases](https://github.com/k4wai1/wpa-tui/releases) para `linux/amd64` o `linux/arm64`, verifica el `SHA256SUMS` y lo instala en `/usr/local/bin/wpa-tui` (prefijo configurable con `--prefix` o `WPA_TUI_PREFIX`). Si la descarga falla, intenta compilar desde el repositorio automáticamente.
- **Pide confirmación** antes de instalar (desde el terminal, incluso cuando se ejecuta con `curl | sh`). Usa `--yes` para instalaciones no interactivas. Si no hay terminal y no se pasa `--yes`, se detiene sin tocar nada.
- No reescribe perfiles Wi-Fi ni enlaza servicios automáticamente; si faltan, recuerda cómo habilitar `wpa_supplicant` y `dhcpcd`. Aun así, conviene respaldar `/etc/wpa_supplicant`, `/etc/dhcpcd.conf` y `/etc/resolv.conf` antes de probar.

Opciones:

```bash
--yes            # sin confirmación
--dry-run        # muestra el plan sin instalar ni modificar nada
--prefix DIR     # prefijo de instalación (por defecto /usr/local)
--tag TAG        # release concreto, p. ej. v0.1.0 (por defecto: último)
--source         # compila desde el código fuente clonado temporalmente (requiere go)
--binary         # fuerza la descarga del binario del release
--help           # ayuda
```

También acepta `WPA_TUI_PREFIX`, `WPA_TUI_TAG` y `WPA_TUI_VERSION`. Tras instalar, ejecuta:

```bash
sudo wpa-tui
```

### Cambio de red y `WPA-TUI-E010`

Al cambiar de SSID, una versión anterior podía conservar la IP, la ruta por defecto o el DNS de la red anterior si el bloque de `dhcpcd.conf` no cambiaba, y mostrar el modal de remediación `Stage: Resolve/Routes · WPA-TUI-E010` en cualquier red. Desde **v0.1.1**, `Address` libera la concesión previa (`dhcpcd -k`, best effort) y ejecuta siempre `dhcpcd -n` antes de esperar la nueva dirección; `Resolve/Routes` sondea brevemente la ruta por defecto para no fallar por una carrera transitoria. Si ves ese modal con una instalación antigua, actualiza con el comando de instalación de arriba. Detalle técnico en [docs/backends.md](docs/backends.md) y [docs/error-catalog.md](docs/error-catalog.md).

## Compilación y verificación

Los comandos siguientes son la referencia de trabajo; no se afirma que pasen hasta que el coordinador valide el estado final:

```bash
gofmt -l .
go vet ./...
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X main.version=dev -X main.commit=$(git rev-parse --short HEAD) -X main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -o /tmp/opencode/wpa-tui ./cmd/wpa-tui
```

Cross-compilación:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o /tmp/opencode/wpa-tui-amd64 ./cmd/wpa-tui
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o /tmp/opencode/wpa-tui-arm64 ./cmd/wpa-tui
```

`wpa-tui` requiere root para arrancar la TUI; sin privilegios sale con código `4` y el mensaje `wpa-tui requires root privileges to run. Start it with: sudo wpa-tui` (solo `--help`, `--version` y `--export-diagnostics` funcionan sin root). No se debe probar el binario contra la red, el hostname, la configuración o los servicios del sistema anfitrión; usar una máquina virtual o host aislado.

## CLI y configuración presentes

Flags implementados en `cmd/wpa-tui/options.go`:

- `--backend <auto|native|networkmanager|iwd|connman>`; solo `auto` y `native` tienen backend en v1. Los otros devuelven error con código `3`.
- `--interface <name>`, `--config <path>`, `--log-file <path>`.
- `--no-color`, `--ascii`, `--debug`.
- `--export-diagnostics <path>` y `--export-diagnostics-json`.
- `--no-tui`: no inicia la TUI ni muta estado; si hay una operación pendiente la reporta por `stderr` sin secretos y sale con `0` (también se implica cuando stdin/stdout no son un terminal).
- `--help`/`-h` y `--version`/`-v`.

Variables reconocidas por el loader y listadas en la ayuda actual: `NO_COLOR`, `WPA_TUI_BACKEND`, `WPA_TUI_INTERFACE`, `WPA_TUI_CONFIG`, `WPA_TUI_DEBUG`, `WPA_TUI_LOG_FILE` y `WPA_TUI_LOG_LEVEL`. Queda la validación final de CLI.

La configuración se lee de `$XDG_CONFIG_HOME/wpa-tui/config.toml` o, por defecto, `~/.config/wpa-tui/config.toml`. La precedencia es flags > entorno > TOML > defaults. El esquema y los defaults están en `internal/config/config.go` y en [la spec 007](specs/007-cli-config-settings/spec.md). Un archivo ausente es válido; las claves desconocidas, los valores semánticamente inválidos y muchas líneas malformadas generan avisos y se omiten. El parser es un subconjunto TOML mínimo, no un parser TOML completo: el comportamiento ante todos los casos de sintaxis corrupta debe revisarse antes de afirmar el fallback exigido por la spec.

Códigos de salida: `0` éxito, `1` error genérico, `2` uso, `3` backend no disponible, `4` permiso denegado, `5` cancelado, `6` configuración inválida y `7` error de diagnóstico/exportación.

## Estructura del código

- `cmd/wpa-tui/`: flags, modos, señales, exportación y códigos de salida.
- `internal/app/`: modelo Bubble Tea, reducción de mensajes, operaciones y coordinación.
- `internal/app/screens/`: pantallas en archivos planos (`networks.go`, `saved.go`, `connect.go`, etc.).
- `internal/ui/`: tema, estilos, layout y componentes.
- `internal/connect/`: pipeline, etapas, eventos, credenciales, remediación y rollback.
- `internal/diag/`: catálogo, checks, motor, remediación, informes, asistente y snapshots.
- `internal/recovery/`: `pending-op.json` y `snapshots/<id>/` atómicos, `RestoreOnStartup` idempotente bajo lock y aviso de resultado al arrancar.
- `internal/backend/`: contrato, modelos, errores y runners.
- `internal/backend/native/`: implementación Linux/Void y servicios.
- `internal/backend/fake/`: implementaciones deterministas para tests.
- `internal/backend/parse/`: parsers de herramientas del sistema.
- `internal/config/`: configuración de usuario, perfiles y paquetes `wpa`/`dhcpcd`.
- `internal/logging/`, `internal/version/`: logging redactado y versión inyectada.
- `testdata/fixtures/`: salidas saneadas o sintéticas para pruebas.

## Documentación SDD

- [Constitución](.specify/memory/constitution.md).
- Plantillas: [spec](.specify/templates/spec-template.md), [plan](.specify/templates/plan-template.md) y [tasks](.specify/templates/tasks-template.md).
- [AGENTS.md](AGENTS.md): reglas operativas, comandos y checklist.
- Specs: [001](specs/001-core-tui/spec.md), [002](specs/002-wifi-scanning/spec.md), [003](specs/003-connection-flow/spec.md), [004](specs/004-network-management/spec.md), [005](specs/005-system-orchestration/spec.md), [006](specs/006-diagnostics-recovery/spec.md) y [007](specs/007-cli-config-settings/spec.md).
- Documentación técnica: [arquitectura](docs/architecture.md), [backends](docs/backends.md), [UX](docs/ux-guide.md), [paridad nmtui](docs/nmtui-parity.md), [errores](docs/error-catalog.md) y [pruebas](docs/testing-strategy.md).

El flujo sigue siendo SDD: constitución → spec → plan → tasks → implementación → verificación. Ninguna casilla debe cerrarse solo porque exista código: hacen falta las pruebas automatizadas correspondientes y, cuando la tarea lo exige, QA manual aislado anotado.

## Privacidad y salidas de red

No hay telemetría, analytics ni envío automático de informes. Las salidas de red previstas en el código actual son:

1. Operaciones Wi-Fi normales de escaneo y asociación.
2. Comprobación del gateway mediante tabla de vecinos y, como fallback, conexiones TCP a los puertos `53` y `80` del gateway, sin datos de aplicación.
3. Resolución del host configurado en `verify_dns_host` (default `example.com`).
4. Petición HTTP(S) a `verify_http_url` (default `http://connectivitycheck.gstatic.com/generate_204`) para conectividad y portal cautivo.

Con `verify_internet=false` se omiten DNS, HTTP y portal; la comprobación del gateway sigue formando parte de la verificación. Los informes se generan localmente y aplican redacción; no se envían a ningún servidor.

## Licencia y autoría

- Licencia: **GPL-3.0-or-later** ([LICENSE](LICENSE)).
- Autor y mantenedor: **k4wai1**.
