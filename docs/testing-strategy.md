# Estrategia de pruebas

Referencia de verificación para todas las specs. `go.mod` ya existe y hay implementación Go con tests unitarios, de integración y golden en varios paquetes. La presencia de estos archivos no demuestra que la suite completa pase, que se alcance la cobertura objetivo o que el QA PTY/hardware esté realizado; la validación final corresponde al coordinador.

## 1. Pirámide de pruebas

| Nivel | Qué cubre | Herramientas | Dónde |
| --- | --- | --- | --- |
| Unitario puro | Parsers (`iw`, `wpa_cli`, `rfkill`, `ip`, `dhcpcd -U`, `wpa_supplicant.conf`, `dhcpcd.conf`), validadores, catálogo de errores, config/TOML, redacción de secretos, modelos | `go test`, `testdata/fixtures/` | `internal/backend/parse`, `internal/config`, `internal/diag`, `internal/logging` |
| Unitario con fakes | Runner fake, backend fake, reloj fake; pipeline de conexión, remediación, coordinador de operaciones, detección de init/capacidades | `go test` | `internal/connect`, `internal/diag`, `internal/backend/native`, `internal/app` |
| Vistas / golden | Renderizado de cabecera, listas, modales, progreso, Diagnostics, Settings, editor, estados vacíos/error en varios tamaños y modos de color | golden files + `go test` | `internal/ui`, `internal/app/screens` |
| Integración de componentes | Flujos completos con backend fake (conectar, fallar, cancelar, editar perfil, diagnosticar, exportar) | `go test` | `internal/app`, `internal/connect`, `internal/diag` |
| Integración PTY | Arranque real del binario en un pseudo-terminal, teclas, redimensionado, restauración del terminal | test con PTY (sin red) | `cmd/wpa-tui` o `tests/pty` |
| QA manual | Hardware y sistema real (Void/runit, `wpa_supplicant`, `dhcpcd`, `iw`, `rfkill`) | checklist por spec | anotado en `tasks.md` |

## 2. Reglas de aislamiento

- Como regla obligatoria, los tests no deben ejecutar comandos reales del sistema ni tocar `/etc`, `/var/lib` o `/run` reales. Deben inyectar `Runner`/`Backend` fake, directorios temporales (`t.TempDir()`) y reloj fake. `runner_exec_test.go` reejecuta únicamente el binario de test como proceso auxiliar; no invoca herramientas de red del anfitrión. Esta regla y su cumplimiento en toda la suite deben verificarse en la revisión final.
- Como regla obligatoria, los tests no deben acceder a la red real; gateway/DNS/HTTP/portal se simulan con backend fake o funciones inyectadas. No se ha ejecutado una validación final que certifique el aislamiento de toda la suite.
- Los fixtures son salidas reales **saneadas** (sin SSID personales, BSSID reales ni contraseñas) o sintéticas fieles al formato.
- Los tests no requieren root ni `CAP_NET_ADMIN`; el modo root se simula con un inyector de UID efectivo.
- Los golden files se actualizan solo con justificación en la spec/PR y revisando el diff.

## 3. Fixtures previstos y estado actual

| Fixture | Contenido | Spec |
| --- | --- | --- |
| `iw-scan.txt` | Salida de `iw dev <iface> scan` con 2.4/5 GHz, WPA2, WPA3, WPA2/WPA3, WEP, abierta, oculta, SSID con espacios/UTF-8/control | 002 |
| `wpa_cli-scan-results.txt` | Salida de `wpa_cli scan_results` con flags de seguridad | 002 |
| `rfkill-list.txt` | Estados on/off/soft/hard blocked | 002 |
| `wpa_cli-status.txt` | Estados `DISCONNECTED`, `SCANNING`, `ASSOCIATING`, `4WAY_HANDSHAKE`, `COMPLETED` | 003 |
| `dhcpcd-log.txt` | Log de intentos DHCP correctos y fallidos | 003 |
| `wpa_supplicant.conf.sample` / `.mixed` | Bloques gestionados y ajenos, enterprise, comentarios | 003, 004 |
| `dhcpcd.conf.mixed` | Bloque gestionado por interfaz y configuración ajena | 004 |
| `networks.json.sample` | Metadatos de perfiles | 004 |
| `sv-status.txt`, `systemctl-show.txt`, `rc-service-status.txt` | Estados de servicio por init | 005 |
| `dhcpcd-status.txt` | Salida sintética de `dhcpcd -U` con direcciones de documentación; presente y cubierta por `internal/backend/parse/dhcpcd_test.go`. La tarea de `tasks.md` sigue sin marcar hasta validación del coordinador. | 005 |
| `dmesg-wifi-errors.txt` | Errores típicos de firmware/driver | 006 |
| `iw-link.txt`, `ip-route.txt`, `resolv.conf.sample` | Estado de red para checks | 006 |

## 4. Escenarios obligatorios (backend falso)

### 4.1 Conexión (003)

- Éxito: abierta, WPA2, WPA3, WPA2/WPA3, WEP, Enterprise básico.
- Fallo en cada etapa: preflight (sin root, sin interfaz, radio bloqueada, servicio caído, conflicto), prepare (fallo al arrancar servicio), authenticate (contraseña incorrecta, timeout, AP no encontrado, seguridad no soportada), address (DHCP timeout, IP estática inválida), resolve (sin gateway, DNS caído), verify (sin internet, portal cautivo).
- Cancelación en cada etapa con rollback verificado (snapshot de archivos y estado).
- Reintento de credenciales: 1 y 2 fallos, acierto al tercero; agotamiento de intentos.
- Conexión a otra red estando conectado: cancelar antes de asociar no debe tocar la conexión actual.

### 4.2 Escaneo y radio (002)

- Lista con duplicados por SSID, agrupación y orden.
- Radio soft/hard blocked, sin interfaz, sin root, timeout, fallo de `iw` con fallback a `wpa_cli`.
- SSID con caracteres de control/ANSI/UTF-8.
- Refresco pausado durante conexión/modal y reanudado después.

### 4.3 Perfiles y configuración (004)

- Round-trip byte a byte de bloques ajenos en `wpa_supplicant.conf` y `dhcpcd.conf`.
- Validación de todos los campos; guardado bloqueado si hay errores.
- Prioridad, autoconnect, forget con y sin conexión activa.
- Fallo de validación con herramienta → rollback sin instalar.
- Fallo de recarga de servicio → restauración de backup.

### 4.4 Orquestación (005)

- Runner: sin shell, entorno `LC_ALL=C`, timeout, cancelación, stderr y códigos de salida.
- Lock exclusivo, lock obsoleto, liberación.
- Detección de init y capacidades con matriz de herramientas presentes/ausentes.
- `WaitReady` con condición real simulada (socket/lease) y falso positivo evitado.

### 4.5 Diagnóstico y remediación (006)

- Cada código `E001`–`E018`: metadatos completos, remediaciones clasificadas y test de clasificación.
- Políticas `ask`/`safe-auto`/`off`: nunca se ejecuta una remediación `disruptive`/`destructive` sin confirmación; `destructive` nunca automática.
- Límites de intentos y backoff.
- Informe exportado sin secretos (configuración con PSK/contraseñas/certificados).
- Asistente con escenarios simulados.
- Snapshot pendiente al arrancar.

### 4.5.1 Recuperación ofrecida, bloqueo y cierre de operación

- Crash a mitad de operación + oferta al arrancar: `InspectOnStartup` devuelve oferta sin llamar a `RestoreSnapshot`/`ApplyRemedy`; `Apply` tras aceptación restaura y limpia; `Decline` no muta y re-oferta en el siguiente arranque.
- Oferta sin snapshot: remediación `safe` `E006/1` solo se aplica tras aceptación; si falla, el manifiesto se conserva para reintentar.
- Snapshot corrupto/inválido: `WPA-TUI-E019`, manifiesto intacto, sin mutación.
- Lock real (`FileLocker` en `t.TempDir()`): se libera al volver de la inspección y antes de arrancar la TUI; `Apply` concurrente se serializa (una restauración y un no-op).
- No interactivo (`--no-tui` o sin TTY): reporte por `stderr` sin secretos, sin mutación y sin ofrecer; manifiesto inválido reportado como `E019` con archivo intacto.
- Bloqueo de conexión: con `PendingRecovery` activo (ofrecida, rechazada o inválida), `startConnect` devuelve `WPA-TUI-E006` y no crea operación; tras resolverlo se permite.
- `CompletePending` (contrato `Backend`): éxito del pipeline lo invoca; error dispara rollback; native/fake lo implementan y tras completar, el siguiente arranque no ofrece ni revierte.
- Permisos: `pending-op.json` `0600`, directorio `0700`, snapshot `0600`/`0700`; el manifiesto y la oferta no contienen `psk` ni secretos.

### 4.6 TUI (001) y CLI (007)

- Navegación con teclado, foco, modales, confirmación segura, ayuda contextual.
- Cancelación con `Esc`/`Ctrl+C` y vuelta a `idle`.
- `NO_COLOR`, `--no-color`, `--ascii`, temas, tamaños 80×24 / 60×18 / 120×40.
- Modo solo lectura: ninguna tecla de mutación invoca al backend.
- Flags, precedencia, TOML inválido, códigos de salida `0`–`7`, `--help`, `--version`, `--export-diagnostics`.

## 5. Golden files

- Se generan/actualizan con mecanismo explícito y se revisan a mano: `UPDATE_GOLDEN=1` en `internal/ui` y `internal/app/screens`, y `-update` en `internal/app/view_test.go`.
- Cada golden cubre un estado concreto y un tamaño; se evita un único golden gigante.
- Incluyen cabecera, ayuda contextual, modal, progreso, resultado, Diagnostics, Logs, Settings, editor y estados vacíos/error.
- Se comparan tal cual (sin normalizar espacios) para detectar regresiones de layout.

## 6. QA manual en hardware real

Checklist mínimo por release (anotar en `tasks.md` de la spec correspondiente: entorno, kernel, terminal, resultado):

| # | Escenario | Esperado |
| --- | --- | --- |
| 1 | Conectar a red WPA2 | Pipeline completo → `Connected` con IP y verificación |
| 2 | Conectar a red WPA3 (si hay AP) | `Connected` con `key_mgmt SAE` |
| 3 | Conectar a red abierta | `Connected` sin pedir credenciales |
| 4 | Conectar a red oculta | Flujo con SSID editable y conexión correcta |
| 5 | Contraseña incorrecta | Error `E007`, reintento sin salir del flujo |
| 6 | `rfkill block wifi` y conectar | `E001` con remediación de desbloqueo |
| 7 | `sv stop wpa_supplicant` y conectar | `E005` con arranque automático del servicio |
| 8 | Cancelar conexión a mitad | Rollback y estado previo intacto |
| 9 | Desconectar | Sin asociación ni IP; perfil conservado |
| 10 | Editar perfil con IP estática y DNS | Se aplica y se conserva el resto de `dhcpcd.conf` |
| 11 | Olvidar perfil | Bloque eliminado; bloques ajenos intactos |
| 12 | Cambiar hostname y restaurar | Cambio aplicado y persistido; restauración correcta |
| 13 | Apagar/encender radio | Estado reflejado en toda la UI |
| 14 | Sin root | Modo solo lectura, sin mutaciones |
| 15 | `NO_COLOR=1`, `--ascii`, 60×18 | Legible y funcional |
| 16 | Exportar diagnóstico | Informe generado sin secretos |
| 17 | Diagnóstico completo | Checks y estados correctos; `r` repite |
| 18 | Recuperación tras cierre inesperado (crash + oferta) | Al reabrir aparece el modal de oferta sin mutar nada; Restore restaura y limpia; Decline conserva manifiesto/snapshot y se vuelve a ofrecer en el siguiente arranque; `--no-tui` reporta por `stderr` sin mutar |

## 7. Gates automáticos (`go.mod` existente; validación final pendiente)

```sh
gofmt -l .
go vet ./...
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go build -trimpath -o /tmp/opencode/wpa-tui ./cmd/wpa-tui
```

- Cobertura objetivo: ≥ 80 % en `internal/app`, `internal/ui`, `internal/connect`, `internal/diag`, `internal/config` y `internal/backend/native` (parsers/writers).
- `git diff --check` limpio.
- Revisión estática: `internal/ui` y `internal/app` sin `os/exec` ni rutas `/etc`, `/sys`, `/proc`.
- Escaneo de secretos en el repo (cero contraseñas, tokens o datos personales reales en fixtures/docs).

### Estado de automatización observado (2026-12-30)

- Existen tests en `internal/app`, `internal/app/screens`, `internal/ui`, `internal/connect`, `internal/diag`, `internal/config`, `internal/backend`, `internal/backend/native` y `internal/backend/fake`, además de numerosos goldens en `internal/*/testdata`.
- Medición local de esta revisión (2026-12-30, `CGO_ENABLED=0 go test -coverprofile=... ./...`): cobertura total 80.8 %; `internal/app` 92.2 %, `internal/ui` 95.0 %, `internal/connect` 82.5 %, `internal/diag` 86.2 %, `internal/config` 88.9 % y `internal/backend/native` 81.9 %. Los paquetes objetivo alcanzan el 80 % localmente; la validación final y el cierre de tareas corresponden al coordinador.
- No se marca ninguna tarea de `tasks.md` como completada por esta revisión documental. La suite local pasa en verde, pero la validación final del coordinador sigue pendiente.
- No se ha localizado una suite PTY en `cmd/wpa-tui` o `tests/pty`; el QA PTY/terminal y el QA manual aislado siguen pendientes. **No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.**
