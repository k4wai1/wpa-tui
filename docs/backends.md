# Backends y stack del sistema

Referencia operativa del backend nativo (objetivo principal: Void Linux con `runit`) y del contrato que deben cumplir futuros backends.

## 1. Entorno objetivo (verificado en el sistema del autor)

| Componente | Rol | Notas |
| --- | --- | --- |
| Void Linux + `runit` | Init y supervisión | Servicios en `/etc/sv/*` enlazados en `/var/service/*`; control con `sv` |
| `wpa_supplicant` | Autenticación WPA/WPA2/WPA3 y asociación | En el sistema de referencia corre con `-M` y control interface en `/run/wpa_supplicant` |
| `wpa_cli` | Control del supplicant | `status`, `scan`, `scan_results`, `reconfigure`, `disconnect`, `select_network` |
| `wpa_passphrase` | Derivación de PSK | Evita guardar la frase en claro cuando se puede usar el hash |
| `dhcpcd` | Cliente DHCP y configuración IP por interfaz | Servicio `dhcpcd`; configuración `/etc/dhcpcd.conf` |
| `iw` | nl80211 CLI | `iw dev <iface> scan`, `iw dev <iface> link` |
| `rfkill` | Estado y bloqueo de radio | `rfkill list`, `rfkill block/unblock wifi` |
| `ip` (`iproute2`) | Interfaces, direcciones y rutas | `ip link`, `ip addr`, `ip route` |
| `hostname` / `hostnamectl` | Hostname del sistema | `hostname` en Void/runit; `hostnamectl` si existe systemd |
| `sv` / `systemctl` / `rc-service` | Control de servicios según init | Detección por `/run/runit`, `/run/systemd/system`, `/run/openrc` |

En el entorno del autor **no** están instalados `NetworkManager`, `nmcli`, `nmtui`, `iwd` ni `ConnMan`: el backend nativo es el único operativo. La detección de esos gestores existe para avisar de conflictos y para futuros backends.

## 2. Matriz de herramientas por operación

| Operación | Herramienta principal | Alternativa / fallback | Notas |
| --- | --- | --- | --- |
| Escanear redes | `iw dev <iface> scan` | `wpa_cli scan` + `wpa_cli scan_results` | `LC_ALL=C`; timeout 10 s; requiere root o `CAP_NET_ADMIN` |
| Estado de radio | `rfkill list` / `rfkill -J` | — | Distinguir soft/hard block |
| Encender/apagar radio | `rfkill unblock wifi` / `rfkill block wifi` | — | Soft block; hard block no se puede forzar |
| Levantar/bajar interfaz | `ip link set <iface> up/down` | — | Confirmar si hay conexión activa |
| Estado de asociación | `wpa_cli -i <iface> status` | `iw dev <iface> link` | `wpa_state=COMPLETED` indica asociado |
| Escribir red | Configstore → `wpa_supplicant.conf` | — | Bloque gestionado + `wpa_supplicant -t` |
| Aplicar config Wi-Fi | `wpa_cli reconfigure` | `sv restart wpa_supplicant` | Preferir reconfigure |
| Conectar a red guardada | `wpa_cli select_network <id>` / `reassociate` | reconfigure | Esperar `COMPLETED` |
| Desconectar | `wpa_cli disconnect` | — | Luego liberar DHCP |
| Estado del servicio | `sv status wpa_supplicant` | `systemctl is-active` / `rc-service status` | Según init |
| Arrancar/reiniciar servicio | `sv start/restart` | `systemctl` / `rc-service` | Esperar condición real |
| Obtener IP (DHCP) | `dhcpcd <iface>` o servicio `dhcpcd` | `dhcpcd -n <iface>` | Reintentos con backoff |
| Config IP estática | Bloque gestionado en `dhcpcd.conf` | — | Validar con `dhcpcd -t`; aplicar con `dhcpcd -n` o reinicio |
| Rutas y DNS | `ip route`, `/etc/resolv.conf` (vía dhcpcd) | — | Verificar ruta por defecto y `resolv.conf` |
| Hostname | `hostname <n>` + `/etc/hostname` | `hostnamectl set-hostname` | Backup y persistencia |
| Logs del sistema | `vlogger`/`sv` en Void; `journalctl` en systemd | `dmesg` filtrado | Solo lectura, acotado y saneado |
| Diagnóstico de driver | `/sys/class/net/<iface>/device/driver`, `dmesg` | — | `dmesg` requiere permisos |

## 3. Pipeline de conexión y comandos asociados

| Etapa | Qué hace | Comandos / archivos (backend nativo) |
| --- | --- | --- |
| Preflight | Comprueba privilegios, backend, interfaz, radio, driver, servicio, control interface, conflictos | `rfkill list`, `sv status wpa_supplicant`, `iw dev`, lectura de `/sys`, detección de procesos NM/iwd/ConnMan |
| Prepare | Desbloquea radio si procede, levanta enlace, arranca supplicant y espera control interface | `rfkill unblock wifi`, `ip link set <iface> up`, `sv start wpa_supplicant`, comprobación de `/run/wpa_supplicant/<iface>` |
| Authenticate | Valida credenciales, escribe bloque de red, asocia y espera `COMPLETED` | `wpa_passphrase` (si aplica), configstore sobre `wpa_supplicant.conf`, `wpa_supplicant -t`, `wpa_cli reconfigure`/`select_network`/`status` |
| Address | Aplica DHCP o estática | `dhcpcd -n <iface>` o servicio `dhcpcd`; bloque en `dhcpcd.conf`; `ip addr show <iface>` |
| Resolve/Routes | Verifica ruta por defecto y DNS | `ip route show default`, `ip -6 route`, lectura de `/etc/resolv.conf` |
| Verify | Gateway, DNS, HTTP, portal cautivo | ping/ARP al gateway, consulta DNS de `verify_dns_host`, petición HTTP a `verify_http_url` |
| Done | Resultado tipado | — |

Timeouts por defecto: preflight 5 s, prepare 10 s, authenticate 20 s, address 15 s por intento (máx. 3), resolve 5 s, verify 5 s por prueba. Configurables en `Settings`/TOML.

## 4. Archivos de configuración y bloques gestionados

### 4.1 `wpa_supplicant.conf`

- Ruta: la que esté usando el proceso en ejecución (en el sistema de referencia, `/etc/wpa_supplicant/wpa_supplicant-wlp2s0.conf` o la global `/etc/wpa_supplicant/wpa_supplicant.conf`). Se detecta desde el proceso/servicio antes de editar.
- Cada red gestionada por wpa-tui se escribe como bloque `network={ ... }` precedido por un comentario identificador estable `# wpa-tui:<id>`. El id se deriva del SSID (o UUID si hay colisión) y se guarda en `/var/lib/wpa-tui/networks.json`.
- Se conserva el resto del archivo byte a byte (comentarios, bloques ajenos, opciones globales).
- Antes de instalar: copia a temporal en el mismo directorio, validación con `wpa_supplicant -t -c <tmp>` y backup en `/var/lib/wpa-tui/backups/wpa_supplicant/`.
- Permisos: `0600`, propietario `root:root`. Aplicación: `wpa_cli reconfigure`; si falla, reinicio controlado del servicio.
- Seguridades: `key_mgmt NONE` (abierta), `NONE` + `wep_key0`/`wep_tx_keyidx 0` (WEP), `WPA-PSK` (WPA/WPA2), `SAE` (WPA3), `WPA-PSK SAE` (WPA2/WPA3 mixta), `WPA-EAP` (Enterprise: PEAP/TTLS/TLS). PSK de 64 hex o derivada con `wpa_passphrase`.

### 4.2 `dhcpcd.conf`

- Ruta: `/etc/dhcpcd.conf`.
- Bloque gestionado por interfaz delimitado por marcadores:

```
# >>> wpa-tui managed: wlp2s0 >>>
interface wlp2s0
static ip_address=192.168.1.50/24
static routers=192.168.1.1
static domain_name_servers=1.1.1.1 9.9.9.9
# <<< wpa-tui managed: wlp2s0 <<<
```

- Para DHCP no se escribe bloque estático; se asegura que no haya un bloque estático previo de wpa-tui para esa interfaz y que `dhcpcd` gestione la interfaz.
- Validación con `dhcpcd -t` (o comprobación sintáctica si la versión no soporta `-t`) antes de instalar; backup y permisos preservados.
- Aplicación: `dhcpcd -n <iface>` si el servicio está activo; si no, arrancar/reiniciar el servicio. Verificar lease con `ip addr show` y `ip route`.

### 4.3 `/etc/hostname`

- Lectura/escritura atómica con backup; aplicación con `hostname <n>` y persistencia en `/etc/hostname` (o `hostnamectl set-hostname` si systemd está activo).

### 4.4 Estado de wpa-tui

- `/var/lib/wpa-tui/networks.json`: metadatos por perfil (id, SSID, autoconnect, prioridad, última conexión, origen gestionado/ajeno).
- `/var/lib/wpa-tui/backups/`: copias con retención de las últimas 5 por archivo.
- `/run/wpa-tui/lock`: lock de operación mutante.
- `/run/wpa-tui/pending-op.json`: snapshot de operación en curso para recuperación tras cierre inesperado (sin secretos).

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

- Cualquier mutación requiere UID efectivo 0; sin root la app arranca en modo solo lectura.
- Nunca se invoca un shell: todos los comandos usan `argv` explícito, `LC_ALL=C`, timeout y cancelación por grupo de procesos.
- Los secretos se pasan a las herramientas por archivo temporal con permisos `0600` o por stdin cuando la herramienta lo soporte; nunca por `argv` visible en `ps`.
- Los archivos con secretos se escriben con `0600`; los backups también.
- `wpa_cli` se ejecuta contra el control interface detectado (`-p /run/wpa_supplicant -i <iface>`); si el supplicant no expone control interface, se reporta y se usa el fallback de configuración + reinicio.

## 7. Conflictos con otros gestores

Si se detectan `NetworkManager`, `iwd` o `ConnMan` activos (proceso o servicio), Diagnostics lo marca como `E014`. Detenerlos o deshabilitarlos es una remediación **disruptiva** que requiere confirmación explícita y nunca se ejecuta automáticamente en modo `safe-auto`.

## 8. Backends futuros

El contrato `Backend` permite implementar adaptadores para NetworkManager (`nmcli`/D-Bus), iwd (`iwctl`/D-Bus) y ConnMan (`connmanctl`). En v1 solo se implementa el backend nativo; si el usuario fuerza otro backend, se devuelve un error claro de backend no soportado (código de salida 3 o aviso en la TUI) y se documenta su estado en Diagnostics. La UI no cambia: solo consulta `Capabilities`.

## 9. Comprobación de conectividad (salidas de red)

| Prueba | Qué hace | Configurable |
| --- | --- | --- |
| Gateway | ARP/ICMP al gateway de la ruta por defecto | — |
| DNS | Resolución de `verify_dns_host` | Sí (`verify_dns_host`) |
| HTTP | Petición a `verify_http_url` | Sí (`verify_http_url`) |
| Portal cautivo | Analiza redirección/contenido de la respuesta HTTP | Ligado a `verify_internet` |

Con `verify_internet=false` no se realizan DNS de verificación, HTTP ni detección de portal.
