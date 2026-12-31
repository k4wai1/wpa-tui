# Backends y stack del sistema

Referencia operativa del backend nativo (objetivo principal: Void Linux con `runit`) y del contrato que deben cumplir futuros backends.

## 1. Entorno objetivo y herramientas previstas

La siguiente tabla describe el stack objetivo y las herramientas que el backend puede utilizar. No constituye una verificación del anfitrión ni un QA ejecutado; las capacidades efectivas se comprueban mediante `Detect` y las pruebas con runners inyectados.

| Componente | Rol | Notas |
| --- | --- | --- |
| Void Linux + `runit` | Init y supervisión | Servicios en `/etc/sv/*` enlazados en `/var/service/*`; control con `sv` |
| `wpa_supplicant` | Autenticación WPA/WPA2/WPA3 y asociación | El default inyectable de `ControlDir` es `/run/wpa_supplicant`; no se ha verificado la configuración del anfitrión |
| `wpa_cli` | Control del supplicant | `status`, `scan`, `scan_results`, `reconfigure`, `disconnect`, `select_network` |
| `wpa_passphrase` | Herramienta opcional de derivación de PSK | **No se invoca en el flujo actual**; WPA/WPA2 usa `deriveWPAPSK` (PBKDF2-HMAC-SHA1) en `native/profiles.go` |
| `dhcpcd` | Cliente DHCP y configuración IP por interfaz | Servicio `dhcpcd`; configuración `/etc/dhcpcd.conf` |
| `iw` | nl80211 CLI | `iw dev <iface> scan`, `iw dev <iface> link` |
| `rfkill` | Estado y bloqueo de radio | `rfkill list`, `rfkill block/unblock wifi` |
| `ip` (`iproute2`) | Interfaces, direcciones y rutas | `ip link`, `ip addr`, `ip route` |
| `hostname` / `hostnamectl` | Hostname del sistema | `hostname` en Void/runit; `hostnamectl` si existe systemd |
| `sv` / `systemctl` / `rc-service` | Control de servicios según init | Detección por `/run/runit`, `/run/systemd/system`, `/run/openrc` |

El backend nativo es el único implementado en v1. Existe detección de `NetworkManager`, `iwd` y `ConnMan` como servicios para avisar de conflictos; no se ha localizado detección de procesos ni se ha verificado en esta revisión la presencia o ausencia de esos paquetes en el anfitrión.

## 2. Matriz de herramientas por operación

| Operación | Herramienta principal | Alternativa / fallback | Notas |
| --- | --- | --- | --- |
| Escanear redes | `iw dev <iface> scan` | `wpa_cli scan` + `wpa_cli scan_results` | `LC_ALL=C`; timeout 10 s; requiere root o `CAP_NET_ADMIN` |
| Estado de radio | `rfkill list` | — | Distinguir soft/hard block; `rfkill -J` no se usa en el flujo actual |
| Encender/apagar radio | `rfkill unblock wifi` / `rfkill block wifi` | — | Soft block; hard block no se puede forzar |
| Levantar/bajar interfaz | `ip link set <iface> up/down` | — | Confirmar si hay conexión activa |
| Estado de asociación | `wpa_cli -i <iface> status` | `iw dev <iface> link` | `wpa_state=COMPLETED` indica asociado |
| Escribir red | Configstore → `wpa_supplicant.conf` | — | Bloque gestionado + `wpa_supplicant -t` |
| Aplicar config Wi-Fi | `wpa_cli reconfigure` | `sv restart wpa_supplicant` | Preferir reconfigure |
| Conectar a red guardada | `wpa_cli select_network <id>` tras `reconfigure` | — | Esperar `COMPLETED`; `reassociate` no se usa en el flujo actual |
| Desconectar | `wpa_cli disconnect` | — | Luego liberar DHCP |
| Estado del servicio | `sv status wpa_supplicant` | `systemctl is-active` / `rc-service status` | Según init |
| Arrancar/reiniciar servicio | `sv start/restart` | `systemctl` / `rc-service` | Esperar condición real |
| Obtener IP (DHCP) | `dhcpcd -n <iface>` | `dhcpcd -k <iface>` previo si la interfaz ya tenía dirección | Al cambiar de red se libera la concesión anterior (best effort) antes del rebind, aunque el bloque gestionado de `dhcpcd.conf` no haya cambiado |
| Config IP estática | Bloque gestionado en `dhcpcd.conf` | — | Validar con `dhcpcd -T -f <tmp>`; `ConfigureAddress` aplica siempre con `dhcpcd -n <iface>` y espera dirección |
| Rutas y DNS | `ip -json route show default`, `ip -json address show`, `/etc/resolv.conf` | — | Verificar ruta por defecto, direcciones y `resolv.conf` |
| Hostname | `hostname <n>` + `/etc/hostname` | `hostnamectl set-hostname` | Backup y persistencia |
| Logs del sistema | **No implementados en la revisión actual** | — | La pantalla Logs consume el buffer de la aplicación; no se ha localizado integración con `vlogger`, `journalctl` o `dmesg` |
| Diagnóstico de driver | `Interfaces` intenta `Readlink` en `/sys/class/net/<iface>/device/driver`; si falla, deja el driver vacío | `dmesg` solo como clasificador puro/fixture | No hay check `dmesg` registrado en `FullChecks`; el `skip` explícito por permisos y la cobertura de diagnóstico completo siguen pendientes |

## 3. Pipeline de conexión y comandos asociados

| Etapa | Qué hace | Comandos / archivos (backend nativo) |
| --- | --- | --- |
| Preflight | Comprueba privilegios, backend, interfaz, radio, driver, servicio, control interface, conflictos | `Detect`, `Interfaces` (`iw dev`), `RadioState` (`rfkill list`), `ServiceStatus` y socket/control path; los conflictos se consultan como servicios, no como procesos |
| Prepare | Desbloquea radio si procede, levanta enlace, arranca supplicant y espera control interface | `rfkill unblock wifi`, `ip link set <iface> up`, control de servicio según init y comprobación del socket en `ControlDir` |
| Authenticate | Valida credenciales, escribe bloque de red, asocia y espera `COMPLETED` | derivación PBKDF2 interna en `profiles.go` para WPA/WPA2 (no se invoca `wpa_passphrase`), configstore sobre `wpa_supplicant.conf`, `wpa_supplicant -t`, `wpa_cli reconfigure`/`select_network`/`status` |
| Address | Aplica DHCP o estática; al cambiar de red renueva la concesión | `dhcpcd -k <iface>` (best effort si ya hay dirección), `dhcpcd -n <iface>` siempre; bloque en `dhcpcd.conf`; `ip -json address show dev <iface>` y espera de dirección |
| Resolve/Routes | Verifica ruta por defecto y DNS, tolerando la aparición transitoria de la ruta tras DHCP | `Status` usa `ip -json route show default` y lee `ResolvConf`; espera hasta `min(2 s, DHCPTimeout)` a que aparezca la ruta por defecto antes de devolver `E010`; no se ha localizado una llamada separada a `ip -6 route` |
| Verify | Gateway, DNS, HTTP, portal cautivo | tabla de vecinos `ip -json neigh` y fallback TCP a los puertos 53/80 del gateway; resolución DNS de `verify_dns_host`; petición HTTP a `verify_http_url` |
| Done | Resultado tipado | — |

Timeouts por defecto: preflight 5 s, prepare 10 s, authenticate 20 s, address 15 s por intento (máx. 3), resolve 5 s, verify 5 s por prueba. Son configurables mediante TOML/`internal/config`; la pantalla Settings actual no expone todos estos campos.

## 4. Archivos de configuración y bloques gestionados

### 4.1 `wpa_supplicant.conf`

- Ruta: `native.Options.WPAConfig` tiene como default `/etc/wpa_supplicant/wpa_supplicant.conf` y puede inyectarse en tests. La implementación actual también incluye `native/wpa_path.go`: si no se proporciona una ruta explícita, inspecciona `Options.ProcDir` (default `/proc`) para leer el `cmdline` de procesos `wpa_supplicant` y detectar `-c`/`-c<path>`, con fallback al default. Hay tests con `proc` inyectado; la selección por interfaz/múltiples procesos y el QA real siguen pendientes.
- Cada red gestionada por wpa-tui se escribe como bloque `network={ ... }` precedido por un comentario identificador estable `# wpa-tui:<id>`. En `native/profiles.go`, el id se deriva del SSID mediante SHA-256 truncado a 16 bytes (32 caracteres hex); no se ha localizado generación UUID ni tratamiento específico de colisiones. Los metadatos se guardan en `/var/lib/wpa-tui/networks.json`.
- Se conserva el resto del archivo byte a byte (comentarios, bloques ajenos, opciones globales).
- Antes de instalar: copia a temporal en el mismo directorio, validación con `wpa_supplicant -t -c <tmp>` y backup bajo `/var/lib/wpa-tui/backups/<parent>-<base>/<timestamp>` (por ejemplo, `wpa_supplicant-wpa_supplicant.conf`), con retención de cinco copias.
- Permisos: `0600`, propietario `root:root`. Aplicación: `wpa_cli reconfigure`; si falla, reinicio controlado del servicio.
- Seguridades: `key_mgmt NONE` (abierta), `NONE` + `wep_key0`/`wep_tx_keyidx 0` (WEP), `WPA-PSK` (WPA/WPA2), `SAE` (WPA3), `WPA-PSK SAE` (WPA2/WPA3 mixta), `WPA-EAP` (Enterprise: PEAP/TTLS/TLS). PSK de 64 hex o derivada internamente con PBKDF2-HMAC-SHA1 en `deriveWPAPSK`; `wpa_passphrase` no forma parte del flujo actual.
- Perfiles externos: si un bloque `network={...}` no declara `key_mgmt` pero contiene `psk`, se infiere WPA-PSK (WPA2 salvo `proto=WPA` explícito); `proto=RSN` implica WPA2 y `proto=WPA` sin RSN implica WPA. Solo se clasifica WEP cuando hay `wep_key0` (o `Privacy` sin IEs WPA/RSN en el escaneo), y Open cuando no hay credenciales ni `key_mgmt` distinto de `NONE`. En el parser `iw`, un bloque RSN sin la línea `Authentication suites` (por ejemplo truncado) se clasifica como WPA2, nunca como WEP.

### 4.2 `dhcpcd.conf`

- Ruta: `/etc/dhcpcd.conf`.
- Bloque gestionado por interfaz delimitado por marcadores:

```
# >>> wpa-tui managed: wlp2s0 >>>
interface wlp2s0
static ip_address=192.0.2.50/24
static routers=192.0.2.1
static domain_name_servers=198.51.100.1 203.0.113.1
# <<< wpa-tui managed: wlp2s0 <<<
```

- Para DHCP no se escribe bloque estático; se asegura que no haya un bloque estático previo de wpa-tui para esa interfaz y que `dhcpcd` gestione la interfaz.
- Validación con `dhcpcd -T -f <tmp>` mediante `ConfigStore.ValidateDHCPCD` antes de instalar; backup y permisos preservados. No se ha localizado un fallback automático cuando la herramienta no soporta `-T`.
- Aplicación: `ConfigureAddress` ejecuta `dhcpcd -n <iface>` siempre, aunque el bloque no haya cambiado y la interfaz ya tuviera dirección; si ya había dirección, primero lanza `dhcpcd -k <iface>` (best effort) para descartar la concesión de la red anterior y evitar rutas/DNS obsoletos al cambiar de SSID. Después espera con `ip -json address show dev <iface>`. Las remediaciones pueden reiniciar el servicio por separado; no hay una rama general de reinicio en `ConfigureAddress`. Las remediaciones que necesitan una interfaz usan la del socket de control activo de `wpa_supplicant` y solo caen a la primera interfaz wireless si no existe socket.

### 4.3 `/etc/hostname`

- Lectura/escritura atómica con backup; aplicación con `hostname <n>` y persistencia en `/etc/hostname` (o `hostnamectl set-hostname` si systemd está activo).

### 4.4 Estado de wpa-tui

- `/var/lib/wpa-tui/networks.json`: metadatos por perfil (id, SSID, autoconnect, prioridad, última conexión, origen gestionado/ajeno).
- `/var/lib/wpa-tui/backups/`: copias con retención de las últimas 5 por archivo.
- `/run/wpa-tui/lock`: lock de operación mutante.
- `$XDG_STATE_HOME/wpa-tui/pending-op.json` (fallback `~/.local/state/wpa-tui/pending-op.json`): manifiesto de operación pendiente, con permisos `0600`. Solo contiene metadatos (id, estado, snapshot asociado y marcas de tiempo); nunca configuración ni credenciales. La ruta se resuelve en `config.DefaultStateDir(env)` y se inyecta en `native.Options.RecoveryDir` y en `recovery.Store`.
- `$XDG_STATE_HOME/wpa-tui/snapshots/<id>/`: payload y metadatos del snapshot, junto al manifiesto. Los archivos pueden contener secretos (`psk=`), usan permisos `0600` (directorio `0700`) y nunca se copian a logs, errores, manifiesto ni oferta. `internal/recovery` los lee al arrancar para preparar la oferta; solo se aplican tras confirmación explícita y se eliminan al restaurar o al limpiar una operación completada. `Decline` no los borra.
- Las copias de seguridad de configuración (`/var/lib/wpa-tui/backups/`) y `networks.json` no cambian de ubicación en esta iteración.

## 5. Servicios e init systems

| Acción | runit (Void) | systemd | OpenRC |
| --- | --- | --- | --- |
| Detectar | `/run/runit` o `sv` presente | `/run/systemd/system` | `/run/openrc` |
| Estado | `sv status <svc>` | `systemctl is-active <svc>` | `rc-service <svc> status` |
| Arrancar | `sv start <svc>` | `systemctl start <svc>` | `rc-service <svc> start` |
| Parar | `sv stop <svc>` | `systemctl stop <svc>` | `rc-service <svc> stop` |
| Reiniciar | `sv restart <svc>` | `systemctl restart <svc>` | `rc-service <svc> restart` |
| Esperar listo | Comprobar socket de control / lease | Igual | Igual |

Servicios relevantes: `wpa_supplicant` y `dhcpcd`. Si el sistema usa configuración por interfaz de `dhcpcd` (servicio único), `WaitReady` comprueba la dirección/lease en la interfaz, no solo el estado del servicio.

## 6. Privilegios y seguridad

- Cualquier mutación requiere UID efectivo 0; sin root la CLI rechaza el arranque de la TUI con mensaje y código `4` (solo `--export-diagnostics`, `--help` y `--version` funcionan sin root).
- Nunca se invoca un shell: todos los comandos usan `argv` explícito, `LC_ALL=C`, timeout y cancelación por grupo de procesos.
- Las credenciales se escriben en la configuración gestionada con permisos `0600`; el runner también admite entrada por stdin para herramientas compatibles. No se invoca `wpa_passphrase` en el flujo actual y no se pasan secretos por `argv`.
- Los archivos con secretos se escriben con `0600`; los backups también.
- `wpa_cli` se ejecuta con `-p <ControlDir> -i <iface>`; `ControlDir` tiene como default `/run/wpa_supplicant` y es inyectable. No se detecta dinámicamente el control interface desde el proceso: esa detección y el fallback completo siguen pendientes de validación.

## 7. Conflictos con otros gestores

Si `Preflight` detecta `NetworkManager`, `iwd` o `ConnMan` activos como servicios, Diagnostics lo marca como `E014`; no se ha localizado detección de procesos. La remediación declarada es **disruptiva** y requiere confirmación explícita incluso con `safe-auto`, pero `native.ApplyRemedy` actualmente devuelve `unsupported remedy` para `E014`.

## 8. Backends futuros

El contrato `Backend` permite implementar adaptadores para NetworkManager (`nmcli`/D-Bus), iwd (`iwctl`/D-Bus) y ConnMan (`connmanctl`). En v1 solo se implementa el backend nativo; si el usuario fuerza otro backend, se devuelve un error claro de backend no soportado (código de salida 3 o aviso en la TUI) y se documenta su estado en Diagnostics. La UI no cambia: solo consulta `Capabilities`.

## 9. Comprobación de conectividad (salidas de red)

| Prueba | Qué hace | Configurable |
| --- | --- | --- |
| Gateway | Consulta de la tabla de vecinos y, como fallback, conexiones TCP a los puertos `53` y `80` del gateway, sin datos de aplicación | — |
| DNS | Resolución de `verify_dns_host` | Sí (`verify_dns_host`) |
| HTTP | Petición a `verify_http_url` | Sí (`verify_http_url`) |
| Portal cautivo | Analiza redirección/contenido de la respuesta HTTP | Ligado a `verify_internet` |

Con `verify_internet=false` no se realizan DNS de verificación, HTTP ni detección de portal.
