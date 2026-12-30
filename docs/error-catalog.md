# Catálogo de errores `WPA-TUI-Exxx`

Fuente de referencia para la UI, el orquestador de conexión, el motor de diagnóstico y los tests. El código del catálogo (`internal/diag/catalog.go`) y este documento deben mantenerse sincronizados (test de sincronía en la spec 006).

## Convenciones

- **Código**: `WPA-TUI-Exxx` con numeración estable; no se reutilizan códigos.
- **Severidad**: `info`, `warning`, `error`, `critical`.
- **Remediaciones**: escalera ordenada de intentos; cada una se clasifica como:
  - `safe`: no interrumpe conexiones ni cambia configuración fuera de lo gestionado; puede aplicarse automáticamente según política.
  - `disruptive`: puede cortar una conexión activa o cambiar servicios del sistema; requiere confirmación explícita (nunca en `safe-auto`).
  - `destructive`: elimina o sobrescribe configuración/estado; requiere confirmación explícita y nunca se aplica automáticamente.
- **Política**: `ask` (por defecto: ofrece `safe` y pregunta por el resto), `safe-auto` (aplica `safe` sin preguntar), `off` (solo informa).
- **Límites**: máximo 2 intentos por remediación y 4 por operación (configurable); backoff entre intentos.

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
| `WPA-TUI-E010` | No default gateway | Rutas | error | Sin ruta por defecto tras DHCP o configuración estática incorrecta | Revisar gateway/IP; reaplicar configuración |
| `WPA-TUI-E011` | DNS failure | DNS | warning | No hay servidores DNS efectivos o no responden | Aplicar DNS del perfil/DHCP; revisar `resolv.conf` |
| `WPA-TUI-E012` | No internet access | Verificación | warning | Conectado al router pero sin salida a internet | Revisar router/ISP; verificar en Diagnostics |
| `WPA-TUI-E013` | Captive portal detected | Verificación | info | La red exige autenticación en página web | Abrir la URL del portal en el navegador |
| `WPA-TUI-E014` | Conflicting network manager | Sistema | warning | NetworkManager/iwd/ConnMan activos gestionan la interfaz | Detener/deshabilitar el gestor en conflicto (confirmación) |
| `WPA-TUI-E015` | Permission denied | Privilegios | error | Operación mutante sin root | Ejecutar con `sudo wpa-tui` |
| `WPA-TUI-E016` | Required tool missing | Sistema | error | Falta una herramienta del backend (`iw`, `wpa_cli`, `dhcpcd`, `rfkill`, `ip`, `sv`…) | Instalar el paquete correspondiente (ver `docs/backends.md`) |
| `WPA-TUI-E017` | Operation timeout | Varias | error | Un comando o etapa superó su timeout | Reintentar; revisar Diagnostics/Logs |
| `WPA-TUI-E018` | Unsupported security | Autenticación | error | Tipo de seguridad no soportado por wpa-tui o por la herramienta | Configurar la red manualmente o actualizar wpa-tui |

## Remediaciones por código

| Código | # | Remediación | Clase | Confirmación | Condición / notas |
| --- | --- | --- | --- | --- | --- |
| `E001` | 1 | `rfkill unblock wifi` y reintentar | safe | No en `safe-auto`; sí en `ask` si se ofrece | Solo soft-block |
| `E002` | — | Ninguna automática | — | — | Explicar interruptor físico/BIOS |
| `E003` | — | Abrir Diagnostics | — | — | No hay acción automática útil |
| `E004` | 1 | Comprobar módulo/driver y sugerir paquete de firmware | — | — | Solo diagnóstico; no recarga driver automáticamente |
| `E004` | 2 | Recargar driver (`modprobe -r` + `modprobe`) | disruptive | Sí | Solo si el usuario lo confirma explícitamente |
| `E005` | 1 | `sv start wpa_supplicant` (o `systemctl`/`rc-service`) | safe | No | Esperar control interface real |
| `E005` | 2 | `sv restart wpa_supplicant` | disruptive | Sí | Solo si está activo pero no responde |
| `E005` | 3 | Verificar configuración de `ctrl_interface`/`-M` y avisar | — | — | Si falta, explicar y usar fallback |
| `E006` | 1 | Restaurar último backup válido de la configuración | disruptive | Sí | Restaura archivo completo desde backup |
| `E006` | 2 | Regenerar bloque gestionado desde `networks.json` | safe | No | Solo bloques de wpa-tui |
| `E007` | 1 | Volver a pedir credenciales (máx. 3 intentos manuales) | safe | No | No reintentar con la misma contraseña automáticamente |
| `E007` | 2 | Verificar tipo de seguridad detectado vs configurado | safe | No | Ajustar `key_mgmt` si procede |
| `E008` | 1 | Re-escanear y reintentar si aparece | safe | No | Si no aparece, informar `out of range` |
| `E009` | 1 | `dhcpcd -n <iface>` (renovar) | safe | No | Reintento con backoff |
| `E009` | 2 | `sv restart dhcpcd` | disruptive | Sí | Si el servicio está activo pero no responde |
| `E009` | 3 | Liberar y renovar lease (`dhcpcd -k` + `dhcpcd`) | disruptive | Sí | Evitar si hay otra interfaz dependiendo del servicio |
| `E009` | 4 | Ofrecer configurar IP estática | — | — | Acción guiada al editor |
| `E010` | 1 | Reaplicar configuración de interfaz/rutas | safe | No | Desde perfil o DHCP |
| `E010` | 2 | Verificar gateway configurado | — | — | Si es inválido, abrir editor |
| `E011` | 1 | Aplicar DNS del perfil o del DHCP a `resolv.conf` | safe | No | Respetar `dhcpcd` como gestor de `resolv.conf` |
| `E011` | 2 | Probar DNS alternativo configurado por el usuario | safe | No | Solo si el usuario lo definió |
| `E012` | 1 | Repetir verificación | safe | No | Una vez |
| `E012` | 2 | Abrir Diagnostics | — | — | Sin cambios de configuración automáticos |
| `E013` | 1 | Mostrar URL del portal y sugerir abrir navegador | — | — | No automatiza login |
| `E014` | 1 | Detener/deshabilitar el gestor en conflicto | disruptive | Sí | Nunca automático; explicar impacto |
| `E015` | 1 | Mostrar instrucción `sudo wpa-tui` | — | — | No escalar privilegios internamente |
| `E016` | 1 | Mostrar paquete a instalar y abrir Diagnostics | — | — | No instalar paquetes automáticamente |
| `E017` | 1 | Reintentar la etapa/comando una vez | safe | No | Respetar límites |
| `E017` | 2 | Aumentar timeout en Settings (sugerencia) | — | — | Solo si es recurrente |
| `E018` | 1 | Explicar limitación y ofrecer edición manual | — | — | Sin remediación automática |

## Flujo de presentación al usuario

1. Se muestra `[WPA-TUI-Exxx] <Title>` + causa + acción sugerida.
2. Si hay remediaciones aplicables, se muestran como acciones (`Enter` para aplicar, `Esc` para cerrar).
3. Si se aplica una remediación, se registra en el progreso y en Logs con su clase y resultado.
4. Si se agotan los intentos, el error final indica qué se intentó y enlaza a Diagnostics y Logs.
5. Con `--debug` se añade el detalle técnico (stderr saneado, código de salida, comando sin secretos).

## Ejemplos de mensaje

```
[WPA-TUI-E007] Authentication failed
The password for "Diaz" was rejected by the network.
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
- Cambiar una remediación o su clase requiere actualizar este documento y el test de sincronía.
- Los códigos no se eliminan; si dejan de usarse se marcan como obsoletos.
