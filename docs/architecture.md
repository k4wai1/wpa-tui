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

Regla de dependencias: `app` y `ui` solo importan `backend` (contrato), `connect` y `diag`; nunca `os/exec`, `/etc`, `/sys` ni `/proc`. `backend/native` es el único paquete que ejecuta comandos y toca archivos del sistema. `connect` y `diag` orquestan a través de `Backend` y `Runner`.

## 2. Capas y responsabilidades

| Capa | Paquetes previstos | Responsabilidad | No hace |
| --- | --- | --- | --- |
| Entrada | `cmd/wpa-tui` | Parsear flags, resolver config, decidir modo (TUI, `--help`, `--version`, `--export-diagnostics`), traducir errores a códigos de salida, capturar señales | Lógica de red ni UI |
| Aplicación | `internal/app` | Estado global, navegación, foco, modales, toasts, serialización de operaciones, cabecera de estado | Ejecutar comandos ni leer archivos del sistema |
| Presentación | `internal/ui`, `internal/app/screens/*` | Componentes, temas, layout, formularios, listas, vistas por sección | Reglas de negocio |
| Orquestación | `internal/connect`, `internal/diag` | Pipeline de conexión, rollback, checks de salud, remediaciones, catálogo de errores, informes | Renderizar ni invocar `exec` directamente |
| Contrato | `internal/backend` | Interfaz `Backend`, modelos, `Capabilities`, errores `WPA-TUI-Exxx`, tipos `Secret` | Implementación del sistema |
| Backend nativo | `internal/backend/native` | Implementación Void/runit (y systemd/OpenRC): herramientas, configstore, servicios, runner, lock, estado | UI |
| Configuración | `internal/config` | Struct `Config`, defaults, carga con precedencia, TOML, guardado atómico | Sistema de red |
| Soporte | `internal/logging`, `internal/version` | Buffer de logs redactado; versión inyectada por ldflags | — |

## 3. Interfaz `Backend` (contrato)

La UI y los orquestadores dependen de este contrato. Los nombres son orientativos de diseño; el plan de cada spec fija la firma exacta al implementar.

| Grupo | Operaciones | Specs |
| --- | --- | --- |
| Detección | `Detect`, `Capabilities` | 005 |
| Interfaces | `Interfaces`, `InterfaceStatus`, `SetLink` | 004, 005 |
| Radio | `RadioState`, `SetRadio` | 002, 004 |
| Escaneo | `Scan` | 002 |
| Perfiles | `ListProfiles`, `GetProfile`, `SaveProfile`, `DeleteProfile`, `ReorderProfiles`, `PreviewConfigChanges` | 004 |
| Conexión | `Preflight`, `Prepare`, `Authenticate`, `ConfigureAddress`, `Verify`, `Disconnect`, `RestoreSnapshot` | 003 |
| Sistema | `SetHostname`, `ServiceStatus`, `ServiceControl` (implícito en prepare/preflight) | 004, 005 |
| Diagnóstico | `Diagnose`, `ApplyRemedy`, `ExportDiagnostics`, `Logs`, `PendingSnapshot` | 006 |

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
│ 4. Address        │   dhcpcd (reintentos) o IP estática
├───────────────────┤
│ 5. Resolve/Routes │   ruta por defecto, DNS efectivo
├───────────────────┤
│ 6. Verify         │   gateway → DNS → HTTP → portal cautivo
├───────────────────┤
│ 7. Done           │   Connected / No internet / No DNS / No gateway / Captive portal
└───────────────────┘
   cancelar o fallo no recuperable → rollback a snapshot previo
```

Cada etapa emite eventos de progreso al coordinador de operaciones, que los convierte en mensajes para Bubble Tea. El detalle está en `specs/003-connection-flow/` y `docs/backends.md`.

## 5. Concurrencia y estado

- **Modelo Bubble Tea**: un `RootModel` con un `Update` que reduce mensajes y un `View` puro. Las operaciones lentas se ejecutan como `tea.Cmd` con `context.Context` cancelable y devuelven mensajes al bucle principal.
- **Operación única**: el coordinador permite una sola operación mutante (`connecting`, `disconnecting`, `saving`, `diagnosing` según spec) a la vez; el resto de acciones en conflicto se deshabilitan y se indica por qué.
- **Operaciones de lectura**: escaneo, estado y diagnóstico pueden solaparse si no interfieren; el backend decide con el lock exclusivo solo para mutaciones.
- **Cancelación**: `Esc`/`Ctrl+C` durante una operación dispara cancelación del contexto; el backend mata el grupo de procesos en curso y ejecuta rollback si la operación había empezado a mutar.
- **Lock entre procesos**: `/run/wpa-tui/lock` con PID y detección de obsoletos; se toma antes de cualquier mutación y se libera al terminar.
- **Estado inicial**: al arrancar se detecta el estado real (conectado, interfaz, perfil) sin lanzar operaciones de red.

## 6. Persistencia y rutas

| Ruta | Contenido | Permisos | Notas |
| --- | --- | --- | --- |
| `$XDG_CONFIG_HOME/wpa-tui/config.toml` | Preferencias de usuario | `0644`/`0600` | Sin secretos |
| `/etc/wpa_supplicant/wpa_supplicant*.conf` | Configuración Wi-Fi (bloques gestionados) | `0600` root | Backup antes de escribir; validación con `wpa_supplicant -t` |
| `/etc/dhcpcd.conf` | Configuración IP por interfaz (bloque gestionado) | `0644` root | No tocar el resto; validar con `dhcpcd -t` |
| `/etc/hostname` | Hostname del sistema | `0644` root | Backup y restauración |
| `/var/lib/wpa-tui/networks.json` | Metadatos de perfiles (prioridad, autoconnect, última conexión) | `0600` root | Estado mutable |
| `/var/lib/wpa-tui/backups/<archivo>/<timestamp>` | Copias de seguridad | `0600` root | Retención de las últimas 5 |
| `/run/wpa-tui/lock` | Lock de operación mutante | `0600` root | Runtime, se limpia al reiniciar |
| `/run/wpa-tui/pending-op.json` | Snapshot de operación pendiente | `0600` root | Sin secretos; se detecta al arrancar |
| Log opcional | Eventos redactados | `0600` | Desactivado por defecto |

## 7. Manejo de errores

- Todos los errores del sistema se normalizan a `WPA-TUI-Exxx` (`docs/error-catalog.md`) con título, causa probable, acción sugerida y detalle técnico.
- La UI muestra título + causa + acción; el detalle técnico solo aparece con `--debug` o en Diagnostics/Logs.
- Los errores de validación de formularios son distintos de los errores del sistema y se muestran junto al campo.
- Un error inesperado de Go se captura en el nivel superior: se restaura el terminal, se escribe un mensaje saneado y, si hay log, se registra sin secretos.

## 8. Privacidad y red

wpa-tui no tiene telemetría ni envía datos a servidores propios. Las únicas salidas de red posibles son:

1. Consultas de escaneo Wi-Fi (tráfico 802.11 normal del adaptador).
2. Verificación de conectividad configurable: alcance del gateway (ARP/ICMP), resolución DNS de `verify_dns_host`, petición HTTP(S) a `verify_http_url` y detección de portal cautivo a partir de esa respuesta.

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
