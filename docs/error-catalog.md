# Catálogo de errores `WPA-TUI-Exxx`

Fuente de referencia para la UI, el orquestador de conexión, el motor de diagnóstico y los tests. El catálogo declarado está en `internal/diag/catalog.go`; este documento debe mantenerse sincronizado con él. Los tests de `internal/diag/catalog_test.go` validan códigos, metadatos y clasificación, pero no se ha localizado un test que compare automáticamente este Markdown con el catálogo Go.

## Convenciones

- **Código**: `WPA-TUI-Exxx` con numeración estable; no se reutilizan códigos.
- **Severidad**: `info`, `warning`, `error`, `critical`.
- **Remediaciones**: escalera ordenada de intentos; cada una se clasifica como:
  - `safe`: no interrumpe conexiones ni cambia configuración fuera de lo gestionado; puede aplicarse automáticamente según política.
  - `disruptive`: puede cortar una conexión activa o cambiar servicios del sistema; requiere confirmación explícita.
  - `destructive`: elimina o sobrescribe configuración/estado; requiere confirmación explícita y nunca se aplica automáticamente.
- **Política implementada en `diag.Remediator`**: `ask` requiere confirmación para todas las remediaciones; `safe-auto` aplica las `safe` sin preguntar y solicita confirmación para `disruptive`/`destructive`; `off` no aplica ninguna. La spec 006 también contiene formulaciones sobre `safe-auto` que deben armonizarse con este comportamiento antes de cerrar la feature.
- **Límites**: los defaults son 2 intentos por remediación y 4 por operación, con backoff; `MaxAttempts` de cada entrada acota el intento cuando es válido. El catálogo Go no contiene remediaciones `destructive`, aunque el motor las contempla para specs sintéticas.

## Catálogo

| Código | Nombre | Capa | Severidad | Causa probable | Acción sugerida |
| --- | --- | --- | --- | --- | --- |
| `WPA-TUI-E001` | Radio soft-blocked | Radio | error | `rfkill` bloquea la radio por software | Desbloquear la radio y reintentar |
| `WPA-TUI-E002` | Radio hard-blocked | Radio | error | Interruptor físico/BIOS desactiva el Wi-Fi | Activar el Wi-Fi físicamente o en BIOS/UEFI |
| `WPA-TUI-E003` | No wireless interface | Interfaz | critical | No hay adaptador Wi-Fi o el driver no cargó | Comprobar hardware/driver en Diagnostics |
| `WPA-TUI-E004` | Driver or firmware unavailable | Interfaz | error | Driver no cargado o firmware ausente | Revisar `dmesg`; instalar firmware (`linux-firmware`) |
| `WPA-TUI-E005` | Supplicant unavailable | Servicio | error | `wpa_supplicant` no está corriendo o no expone control interface | Arrancar/reiniciar el servicio y verificar socket |
| `WPA-TUI-E006` | Invalid configuration | Configuración | error | Archivo de configuración inválido o campo inválido | Corregir el campo o restaurar backup |
| `WPA-TUI-E007` | Authentication failed | Autenticación | error | Contraseña/credenciales incorrectas o incompatibilidad de seguridad | Reintroducir la contraseña; verificar tipo de seguridad |
| `WPA-TUI-E008` | Network not found | Autenticación | warning | La red está fuera de rango o el SSID no coincide | Reintentar escaneo; comprobar SSID/oculta |
| `WPA-TUI-E009` | DHCP timeout | Direccionamiento | error | El servidor DHCP no responde o el rango está agotado | Reintentar DHCP; revisar router; usar IP estática |
| `WPA-TUI-E010` | No default gateway | Rutas | error | Sin ruta por defecto tras DHCP o configuración estática incorrecta; también al cambiar de SSID si la interfaz conservaba la concesión/ruta de la red anterior o si `dhcpcd` aún no había aplicado la nueva ruta | Revisar gateway/IP; aplicar la remediación (libera y renueva `dhcpcd` y reintenta `Resolve`) |
| `WPA-TUI-E011` | DNS failure | DNS | warning | No hay servidores DNS efectivos o no responden | Aplicar DNS del perfil/DHCP; revisar `resolv.conf` |
| `WPA-TUI-E012` | No internet access | Verificación | warning | Conectado al router pero sin salida a internet | Revisar router/ISP; verificar en Diagnostics |
| `WPA-TUI-E013` | Captive portal detected | Verificación | info | La red exige autenticación en página web | Abrir la URL del portal en el navegador |
| `WPA-TUI-E014` | Conflicting network manager | Sistema | warning | NetworkManager/iwd/ConnMan activos gestionan la interfaz | Detener/deshabilitar el gestor en conflicto (confirmación) |
| `WPA-TUI-E015` | Permission denied | Privilegios | error | Operación mutante sin root o arranque sin privilegios | Ejecutar con `sudo wpa-tui` |
| `WPA-TUI-E016` | Required tool missing | Sistema | error | Falta una herramienta del backend (`iw`, `wpa_cli`, `dhcpcd`, `rfkill`, `ip`, `sv`…) | Instalar el paquete correspondiente (ver `docs/backends.md`) |
| `WPA-TUI-E017` | Operation timeout | Varias | error | Un comando o etapa superó su timeout | Reintentar; revisar Diagnostics/Logs |
| `WPA-TUI-E018` | Unsupported security | Autenticación | error | Tipo de seguridad no soportado por wpa-tui o por la herramienta | Configurar la red manualmente o actualizar wpa-tui |
| `WPA-TUI-E019` | Pending operation snapshot invalid | Recuperación | error | El snapshot de la operación pendiente está corrupto, incompleto o no coincide con `pending-op.json` | Revisar el snapshot en el directorio de estado o restaurar la configuración manualmente; `pending-op.json` se conserva para revisión |

## Remediaciones declaradas y soporte nativo

La columna «Remediación declarada» resume `ErrorSpec.Remedies` en `internal/diag/catalog.go`; no implica que el backend nativo pueda ejecutarla. «Soporte nativo observado» indica el comportamiento de `internal/backend/native/diagnose.go`. Las remediaciones disruptivas/destructivas siempre necesitan confirmación en el motor actual, también con `safe-auto`.

| Código | Remediación declarada (índice base 0) | Clase / intentos | Soporte nativo observado |
| --- | --- | --- | --- |
| `E001` | Desbloquear radio con `rfkill` y reintentar (0) | safe / 2 | Implementada mediante `SetRadio(true)` |
| `E002` | Ninguna | — | Solo explicación de bloqueo físico |
| `E003` | Ninguna | — | Solo diagnóstico |
| `E004` | Recargar módulo de driver (0) | disruptive / 1 | **No implementada**: devuelve `unsupported remedy`; recarga manual |
| `E005` | Arrancar supplicant (0); reiniciar supplicant (1) | safe / 2; disruptive / 1 | Implementadas con control de servicio y `WaitReady` |
| `E006` | Restaurar último backup (0); regenerar bloque gestionado (1) | disruptive / 1; safe / 2 | Implementadas para WPA; la regeneración reutiliza perfiles gestionados |
| `E007` | Reintroducir credenciales (0); verificar seguridad (1) | safe / 3; safe / 1 | **Requieren contexto de conexión**; el backend nativo devuelve error si se invocan sin él |
| `E008` | Re-escanear y reintentar (0) | safe / 2 | **Requiere SSID y solicitud original**; no está implementada como operación nativa autónoma |
| `E009` | Renovar DHCP (0); reiniciar servicio (1); liberar y renovar (2) | safe / 2; disruptive / 1; disruptive / 1 | Implementadas mediante `ConfigureAddress`, control de servicio y `dhcpcd -k` |
| `E010` | Reaplicar interfaz/rutas (0) | safe / 2 | Implementada mediante `reapplyAddress` y `Resolve`: usa la interfaz activa, libera la concesión previa si existe, reejecuta `dhcpcd -n` y espera la ruta por defecto |
| `E011` | Aplicar DNS de perfil/DHCP (0); probar DNS alternativo (1) | safe / 2; safe / 1 | (0) implementada mediante `reapplyAddress`; (1) **no implementada sin DNS alternativo del usuario** |
| `E012` | Repetir verificación (0) | safe / 1 | Implementada mediante `Verify` |
| `E013` | Ninguna | — | Mostrar URL y sugerir navegador; no automatiza login |
| `E014` | Detener/deshabilitar gestor en conflicto (0) | disruptive / 1 | **No implementada** como operación nativa única; devuelve `unsupported remedy` |
| `E015` | Ninguna | — | Mostrar instrucción de privilegios; no hay escalada interna |
| `E016` | Ninguna | — | Mostrar herramienta/paquete; no instala paquetes |
| `E017` | Reintentar etapa/comando (0) | safe / 1 | **Requiere contexto original**; no implementada como reintento nativo autónomo |
| `E018` | Ninguna | — | Explicar limitación y edición manual |
| `E019` | Ninguna | — | `internal/recovery` devuelve el error normalizado y conserva `pending-op.json` para revisión manual; no borra el snapshot |

## Nota operativa sobre `E010` al cambiar de red

Al conectar a un SSID distinto, la interfaz puede conservar todavía la IP, la ruta por defecto o el DNS de la red anterior. El backend libera esa concesión (`dhcpcd -k <iface>`, best effort) antes de reejecutar `dhcpcd -n <iface>`, aunque el bloque gestionado de `/etc/dhcpcd.conf` sea idéntico. Además, `Resolve/Routes` sondea la ruta por defecto durante un máximo de `min(2 s, DHCPTimeout)` para no reportar un `E010` transitorio mientras `dhcpcd` termina de aplicar la nueva configuración. Si el modal de remediación aparece, aplicar «Reapply interface and route configuration» repite ese ciclo sobre la interfaz activa.

## Flujo de presentación al usuario

1. Se muestra `[WPA-TUI-Exxx] <Title>` + causa + acción sugerida.
2. Si hay remediaciones aplicables, se muestran como acciones (`Enter` para aplicar, `Esc` para cerrar).
3. Si se aplica una remediación, se registra en el progreso y en Logs con su clase y resultado.
4. Si se agotan los intentos, el error final indica qué se intentó y enlaza a Diagnostics y Logs.
5. Con `--debug` se añade el detalle técnico (stderr saneado, código de salida, comando sin secretos).

## Ejemplos de mensaje

```
[WPA-TUI-E007] Authentication failed
The password for "ExampleNetwork" was rejected by the network.
Action: Check the password and try again.
```

```
[WPA-TUI-E009] DHCP timeout
The network did not assign an IP address after 3 attempts.
Tried: renew lease, restart dhcpcd, release and renew.
Action: Try again, check the router, or configure a static IP.
```

## Mantenimiento

- Añadir un código nuevo implica: entrada en este catálogo, tipo en `internal/diag/catalog.go`, test de clasificación y, si aplica, remediación en `remediate.go` y en `specs/006-diagnostics-recovery/`.
- Cambiar una remediación o su clase requiere actualizar este documento, el catálogo Go y sus tests; también debe revisarse el soporte real de `native.ApplyRemedy`.
- Los códigos no se eliminan; si dejan de usarse se marcan como obsoletos.
