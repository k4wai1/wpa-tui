# Arquitectura de wpa-tui

Documento de referencia técnica. Define capas, responsabilidades, modelos, flujos y restricciones. No contiene código de implementación: los contratos se describen en prosa y tablas para que las specs 001–007 y sus planes sean la fuente de verdad.

## 1. Visión general

wpa-tui es un binario único en Go que ejecuta una TUI en la terminal y orquesta el stack de red Wi-Fi de Linux. No hay daemon ni servicio propio: todo ocurre dentro del proceso y termina al salir.

```
┌──────────────────────────────────────────────────────────────┐
│ cmd/wpa-tui          flags, config, versión, códigos de salida│
├──────────────────────────────────────────────────────────────┤
│ internal/app         modelo Bubble Tea, pantallas, teclas,    │
│                      coordinador de operaciones               │
├──────────────────────────────────────────────────────────────┤
│ internal/ui          tema, estilos, componentes, vistas       │
├──────────────────────────────────────────────────────────────┤
│ internal/connect     pipeline de conexión, etapas, rollback   │
│ internal/recovery    pending-op.json, snapshots y arranque    │
│ internal/diag        checks, catálogo de errores, remediación │
├──────────────────────────────────────────────────────────────┤
│ internal/backend     interfaz Backend, modelos, errores       │
├──────────────────────────────────────────────────────────────┤
│ internal/backend/native   wpa_supplicant, dhcpcd, iw, rfkill, │
│                           ip, sv/systemctl/rc-service,        │
│                           configstore, runner, locker         │
├──────────────────────────────────────────────────────────────┤
│ Sistema Linux         /etc/wpa_supplicant, /etc/dhcpcd.conf,  │
│                       /var/lib/wpa-tui, /run/wpa-tui          │
└──────────────────────────────────────────────────────────────┘
```

Regla de dependencias: `internal/app`, `internal/app/screens` e `internal/ui` no deben ejecutar comandos ni leer rutas del sistema (`/etc`, `/sys`, `/proc`, `/run`); el acceso al estado de red se realiza mediante `internal/backend.Backend`. En la implementación actual estos paquetes también importan configuración, logging y componentes de UI, por lo que la frase anterior no debe interpretarse como «solo importan backend/connect/diag». `internal/backend/native` concentra los comandos y archivos de configuración de red; `cmd/wpa-tui`, `internal/config` e `internal/logging` gestionan sus propios archivos de usuario, informes y logs. `connect` y `diag` orquestan mediante el contrato `Backend`.

## 2. Capas y responsabilidades

| Capa | Paquetes previstos | Responsabilidad | No hace |
| --- | --- | --- | --- |
| Entrada | `cmd/wpa-tui` | Parsear flags, resolver config, decidir modo (TUI, `--help`, `--version`, `--export-diagnostics`), traducir errores a códigos de salida, capturar señales | Lógica de red ni UI |
| Aplicación | `internal/app` | Estado global, navegación, foco, modales, toasts, serialización de operaciones, cabecera de estado | Ejecutar comandos ni leer archivos del sistema |
| Presentación | `internal/ui`, `internal/app/screens/*` | Componentes, temas, layout, formularios, listas, vistas por sección | Reglas de negocio |
| Orquestación | `internal/connect`, `internal/diag`, `internal/recovery` | Pipeline de conexión, rollback, checks de salud, remediaciones, catálogo de errores, informes y recuperación de operaciones pendientes al arrancar | Renderizar ni invocar `exec` directamente |
| Contrato | `internal/backend` | Interfaz `Backend`, modelos, `Capabilities`, errores `WPA-TUI-Exxx`, tipos `Secret` | Implementación del sistema |
| Backend nativo | `internal/backend/native` | Implementación Void/runit (y systemd/OpenRC): herramientas, configstore, servicios, runner, lock, estado | UI |
| Configuración | `internal/config` | Struct `Config`, defaults, carga con precedencia, TOML, guardado atómico | Sistema de red |
| Soporte | `internal/logging`, `internal/version` | Buffer de logs redactado; versión inyectada por ldflags | — |

## 3. Interfaz `Backend` (contrato)

La UI y los orquestadores dependen de este contrato. La tabla siguiente refleja la interfaz real de `internal/backend/backend.go` en la revisión actual; los nombres de las specs que no aparecen aquí son objetivos de diseño, no métodos existentes.

| Grupo | Operaciones | Specs |
| --- | --- | --- |
| Detección | `Name`, `Detect`, `Capabilities`, `ReadOnly` | 005 |
| Interfaces | `Interfaces`, `Status`, `SetLink` | 004, 005 |
| Radio | `RadioState`, `SetRadio` | 002, 004 |
| Escaneo | `Scan` | 002 |
| Perfiles | `ListProfiles`, `GetProfile`, `PreviewProfile`, `SaveProfile`, `DeleteProfile`, `ReorderProfiles` | 004 |
| Conexión | `Preflight`, `Prepare`, `Authenticate`, `ConfigureAddress`, `Resolve`, `Verify`, `Disconnect` | 003 |
| Sistema | `Hostname`, `SetHostname`, `ServiceStatus`, `ServiceControl`, `WaitReady` | 004, 005 |
| Snapshots | `Snapshot`, `RestoreSnapshot`, `PendingSnapshot`, `CompletePending` (obligatorio) | 003, 005, 006 |
| Diagnóstico | `Diagnose`, `ApplyRemedy`, `Logs` | 006 |

La exportación de informes no es un método de `Backend`: se implementa en `cmd/wpa-tui` y en el exportador inyectado en el modelo de la aplicación.

### 3.1 Capacidades

`Capabilities` es un conjunto de flags que declara qué sabe hacer el backend: `Scan`, `WPA3`, `Enterprise`, `StaticIPv4`, `IPv6`, `Hostname`, `RadioControl`, `ServiceControl`, `BackupRestore`, `CaptivePortal`. La UI consulta capacidades para habilitar, deshabilitar u ocultar acciones y explicar el motivo cuando no están soportadas.

### 3.2 Modelos principales

| Modelo | Campos clave | Notas |
| --- | --- | --- |
| `InterfaceInfo` | nombre, MAC, driver, link up, IPv4/IPv6, conexión activa, señal | Una entrada por interfaz inalámbrica |
| `RadioState` | `on`, `off`, `soft-blocked`, `hard-blocked` | Derivado de `rfkill` |
| `Network` | SSID saneado/crudo, seguridad, mejor señal, banda, canal, `saved`, `connected`, `inRange`, lista de BSS | Agrupado por SSID |
| `Profile` | ID, SSID, seguridad, secreto redactado, `autoconnect`, prioridad, IPv4/IPv6/DNS/rutas/MTU/MAC | Secreto nunca se serializa en claro en logs |
| `ConnectionState` | `disconnected`, `connecting`, `connected`, `no-internet`, `no-dns`, `no-gateway`, `captive-portal` | Reflejado en la cabecera |
| `StageState` | etapa, estado, mensaje, detalle, inicio/fin, reparaciones | Pipeline de 003 |
| `CheckResult` | id, título, estado, detalle, remediación, requiere confirmación | Motor de 006 |
| `ErrorSpec` | código, título, causa, acción, severidad, remediaciones | Catálogo único |

## 4. Flujo de conexión (resumen)

```
Usuario elige red / introduce SSID
        │
        ▼
┌───────────────────┐   fallo → remediación / error accionable
│ 1. Preflight      │   root, backend, iface, rfkill, driver, servicio, conflictos
├───────────────────┤
│ 2. Prepare        │   unblock radio (política), link up, wpa_supplicant ready
├───────────────────┤
│ 3. Authenticate   │   validar credenciales → escribir perfil → asociar → COMPLETED
├───────────────────┤
│ 4. Address        │   dhcpcd (libera concesión previa y renueva) o IP estática
├───────────────────┤
│ 5. Resolve/Routes │   ruta por defecto y DNS efectivo (espera transitoria tras DHCP)
├───────────────────┤
│ 6. Verify         │   gateway → DNS → HTTP → portal cautivo
├───────────────────┤
│ 7. Done           │   Connected / No internet / No DNS / No gateway / Captive portal
└───────────────────┘
   cancelar o fallo no recuperable → rollback a snapshot previo
```

Cada etapa emite eventos de progreso al coordinador de operaciones, que los convierte en mensajes para Bubble Tea. El detalle está en `specs/003-connection-flow/` y `docs/backends.md`.

## 5. Concurrencia y estado

- **Modelo Bubble Tea**: un `Model` (el nombre `RootModel` de los planes iniciales no es el tipo real) con `Update`/`updateMessage` y `View`. Las operaciones lentas se ejecutan como `tea.Cmd` con `context.Context` cancelable y devuelven mensajes al bucle principal.
- **Operación única**: el coordinador permite una sola operación mutante (`connecting`, `disconnecting`, `saving`, `diagnosing` según spec) a la vez; el resto de acciones en conflicto se deshabilitan y se indica por qué.
- **Operaciones de lectura**: escaneo, estado y diagnóstico pueden solaparse si no interfieren; el backend decide con el lock exclusivo solo para mutaciones.
- **Cancelación**: `Esc`/`Ctrl+C` durante una operación dispara cancelación del contexto; el backend mata el grupo de procesos en curso y ejecuta rollback si la operación había empezado a mutar.
- **Lock entre procesos**: `/run/wpa-tui/lock` con PID y detección de obsoletos; se toma antes de cualquier mutación y se libera al terminar.
- **Recuperación al arranque (oferta con confirmación)**: antes de mostrar la UI, `cmd/wpa-tui` ejecuta una vez `recovery.Service.InspectOnStartup(ctx)` bajo el lock exclusivo (`/run/wpa-tui/lock`) y con timeout/cancelación; el lock se libera antes de arrancar la TUI. La inspección no aplica nada: operación completada → limpia el manifiesto; snapshot válido → prepara una oferta (severidad `disruptive`, archivos afectados en rutas legibles sin secretos); sin snapshot → ofrece la remediación `safe` `E006/1`; snapshot corrupto/inválido → error `WPA-TUI-E019`, `pending-op.json` intacto y aviso. La TUI muestra un modal de confirmación compartido (`internal/ui.ConfirmDialog`) con Decline (foco por defecto), Restore y Details; `Apply` solo se ejecuta al pulsar Restore (bajo el mismo lock) y `Decline` no muta nada, conserva manifiesto y snapshot y la oferta reaparece en el siguiente arranque. Mientras `PendingRecovery` esté activo (ofrecida, rechazada o inválida), `startConnect` se bloquea con `WPA-TUI-E006` «Pending operation unresolved». En modo no interactivo (`--no-tui`, pipes, CI o sin TTY) no se ofrece, aplica ni limpia nada: solo se reporta la operación pendiente por `stderr` sin secretos y sin bloquear el arranque. Un subcomando CLI de recuperación (`recovery status|restore|decline`) queda como pendiente documentado.
- **Cierre de operación**: al completar una conexión con éxito el pipeline llama a `Backend.CompletePending(ctx, snapshotID)` (método obligatorio del contrato); el manifiesto queda `completed` y el siguiente arranque lo limpia sin ofrecer ni restaurar. Si `CompletePending` falla, la etapa `Done` falla y el rollback normal restaura el estado previo.
- **Estado inicial**: al arrancar se detecta el estado real (conectado, interfaz, perfil) sin lanzar operaciones de red.

## 6. Persistencia y rutas

| Ruta | Contenido | Permisos | Notas |
| --- | --- | --- | --- |
| `$XDG_CONFIG_HOME/wpa-tui/config.toml` | Preferencias de usuario | `0644`/`0600` | Sin secretos |
| `/etc/wpa_supplicant/wpa_supplicant*.conf` | Configuración Wi-Fi (bloques gestionados) | `0600` root | Backup antes de escribir; validación con `wpa_supplicant -t` |
| `/etc/dhcpcd.conf` | Configuración IP por interfaz (bloque gestionado) | `0644` root | No tocar el resto; validar con `dhcpcd -T` |
| `/etc/hostname` | Hostname del sistema | `0644` root | Backup y restauración |
| `/var/lib/wpa-tui/networks.json` | Metadatos de perfiles (prioridad, autoconnect, última conexión) | `0600` root | Estado mutable |
| `/var/lib/wpa-tui/backups/<parent>-<base>/<timestamp>` | Copias de seguridad | `0600` root | Ruta formada por `ConfigStore.backupRoot`; retención de las últimas 5 |
| `/run/wpa-tui/lock` | Lock de operación mutante | `0600` root | Runtime, se limpia al reiniciar |
| `$XDG_STATE_HOME/wpa-tui/pending-op.json` | Manifiesto de operación pendiente | `0600` | Resolución en `config.DefaultStateDir(env)` con fallback `~/.local/state/wpa-tui/`; solo metadatos, sin configuración ni credenciales. Lo consume `internal/recovery` al arrancar |
| `$XDG_STATE_HOME/wpa-tui/snapshots/<id>/` | Payload y metadatos del snapshot | `0600`/`0700` | Junto a `pending-op.json`; archivos de configuración originales, material sensible. Se limpia al restaurar o completar la operación |
| Log opcional | Eventos redactados | `0600` | Desactivado por defecto |

## 7. Manejo de errores

- Todos los errores del sistema se normalizan a `WPA-TUI-Exxx` (`docs/error-catalog.md`) con título, causa probable, acción sugerida y detalle técnico.
- La UI muestra título + causa + acción; el detalle técnico solo aparece con `--debug` o en Diagnostics/Logs.
- Los errores de validación de formularios son distintos de los errores del sistema y se muestran junto al campo.
- Un error inesperado de Go se captura en el nivel superior: se restaura el terminal, se escribe un mensaje saneado y, si hay log, se registra sin secretos.

## 8. Privacidad y red

wpa-tui no tiene telemetría ni envía datos a servidores propios. Las únicas salidas de red posibles son:

1. Consultas de escaneo Wi-Fi (tráfico 802.11 normal del adaptador).
2. Verificación de conectividad configurable: consulta de la tabla de vecinos y fallback TCP a los puertos 53/80 del gateway, resolución DNS de `verify_dns_host`, petición HTTP(S) a `verify_http_url` y detección de portal cautivo a partir de esa respuesta.

Si `verify_internet=false`, no se realizan las pruebas de DNS/HTTP/portal. Todo ello se documenta en `README.md` y en la pantalla Settings.

## 9. Build y dependencias

- Go ≥ 1.26, `CGO_ENABLED=0`, objetivos `linux/amd64` y `linux/arm64`.
- Dependencias permitidas: `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/bubbles`, `github.com/charmbracelet/lipgloss` y sus transitivas. Cualquier otra requiere justificación y enmienda de constitución.
- Herramientas del sistema en runtime: las listadas en `docs/backends.md`.
- Licencia: GPL-3.0-or-later.

## 10. Referencias

- `specs/001-core-tui/` — shell, UX y accesibilidad.
- `specs/002-wifi-scanning/` — escaneo y radio.
- `specs/003-connection-flow/` — pipeline de conexión, verificación y rollback.
- `specs/004-network-management/` — perfiles, interfaz y hostname.
- `specs/005-system-orchestration/` — backend, servicios, privilegios, configuración atómica.
- `specs/006-diagnostics-recovery/` — diagnóstico, catálogo de errores y remediación.
- `specs/007-cli-config-settings/` — CLI, configuración, Settings y build.
- `docs/backends.md`, `docs/error-catalog.md`, `docs/ux-guide.md`, `docs/nmtui-parity.md`, `docs/testing-strategy.md`.
