# Spec: Orquestación del sistema (backend, servicios, privilegios y configuración)

- **Feature ID**: 005-system-orchestration
- **Estado**: En revisión
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0
- **Depende de**: 001-core-tui

## Resumen / Contexto

wpa-tui debe funcionar sobre un sistema real heterogéneo: en el objetivo principal Void Linux con `runit`, `wpa_supplicant`, `dhcpcd`, `iw`, `rfkill`, `ip` y `sv`; potencialmente en sistemas con `systemd` u `OpenRC` y, en el futuro, con NetworkManager, iwd o ConnMan. La UI no puede saber nada de comandos, rutas ni servicios. Hace falta una capa de orquestación que detecte el entorno, exponga capacidades, ejecute comandos sin shell, gestione privilegios y bloqueos, controle servicios con espera de disponibilidad, escriba configuración de forma atómica y registre todo de forma segura.

Esta feature define el contrato `Backend`, la implementación nativa de referencia y las reglas operativas que usan todas las demás features.

## Objetivo

Proveer una capa de orquestación segura, idempotente, observable y testeable que aísle a la UI del sistema operativo y permita ejecutar todas las operaciones de red con garantías de atomicidad, rollback, privilegios mínimos y ausencia de fugas de secretos.

## Historias de usuario

- **US-01** — Como usuario, quiero que la aplicación detecte sola el entorno y me diga qué backend y capacidades tiene.
  - Dado un Void con `wpa_supplicant` y `dhcpcd`, cuando arranco, entonces el backend nativo se selecciona automáticamente y las capacidades reflejan lo disponible.
- **US-02** — Como usuario, quiero que las herramientas que faltan se reporten con claridad.
  - Dado que falta `iw`, cuando arranco, entonces se indica en Diagnostics y el escaneo usa `wpa_cli` si está disponible o muestra el error accionable correspondiente.
- **US-03** — Como usuario, quiero que si un servicio está parado la aplicación lo arranque cuando hace falta.
  - Dado `wpa_supplicant` detenido, cuando inicio una conexión, entonces se arranca, se espera a que el control interface responda y se continúa.
- **US-04** — Como usuario, quiero que los cambios de configuración sean seguros y reversibles.
  - Dado un cambio en `dhcpcd.conf`, cuando se aplica, entonces se escribe de forma atómica, se valida, se hace backup y se puede restaurar.
- **US-05** — Como usuario, quiero que dos operaciones no se pisen.
  - Dado que hay una conexión en curso, cuando intento otra mutación, entonces queda bloqueada o encolada según la spec, nunca ejecutada en paralelo.
- **US-06** — Como usuario sin root, quiero que la aplicación nunca intente escalar privilegios por su cuenta.
  - Dado UID ≠ 0, cuando uso la aplicación, entonces solo se ejecutan operaciones de lectura y se indica cómo obtener permisos.
- **US-07** — Como usuario, quiero que la aplicación funcione igual en `runit` y, si algún día uso `systemd`, que no haya que reescribirla.
  - Dado un sistema con `systemd`, cuando se usa el backend nativo, entonces las operaciones de servicio usan `systemctl` con la misma semántica.

## Requisitos funcionales

- **FR-001**: Existe una interfaz `Backend` única que cubre: detección y capacidades; interfaces y estado; radio; escaneo; perfiles (listar, leer, guardar, borrar, reordenar); conexión y desconexión; configuración de interfaz (IPv4/IPv6/DNS/rutas/MTU/MAC); hostname; estado y control de servicios; backups y restauración; diagnósticos y logs propios. La UI solo depende de esta interfaz.
- **FR-002**: La selección de backend sigue el orden: flag `--backend` → variable `WPA_TUI_BACKEND` → archivo de configuración → autodetección. La autodetección en v1 elige el backend nativo si existen las herramientas mínimas (`wpa_supplicant` o `wpa_cli`, `dhcpcd` o configuración estática, `ip`, `rfkill`); si no, informa de backend no disponible con lista de faltantes.
- **FR-003**: Existe un tipo `Capabilities` que declara soporte para: escaneo, WPA3-SAE, Enterprise, IPv4 estática, IPv6, hostname, control de radio, control de servicios, backup/restore, portal cautivo. La UI deshabilita u oculta acciones no soportadas y explica por qué.
- **FR-004**: El backend nativo usa las herramientas del sistema por ruta resuelta en `PATH` (o rutas absolutas conocidas) y falla con error accionable si falta una herramienta requerida para la operación solicitada; nunca asume que existe.
- **FR-005**: Toda ejecución de comandos se hace con `argv` explícito (sin shell), entorno controlado (`LC_ALL=C`, `LANG=C`), timeout por comando, captura separada de stdout/stderr, código de salida y cancelación por contexto que termina el grupo de procesos.
- **FR-006**: El modelo de privilegios exige UID efectivo 0. Sin root, `wpa-tui` no arranca la TUI ni el backend interactivo: muestra en `stderr` `wpa-tui requires root privileges to run. Start it with: sudo wpa-tui` y sale con código `4`; no invoca `sudo`, `pkexec`, `doas` ni polkit. La única ruta sin root es la exportación de diagnóstico de solo lectura (`--export-diagnostics`), y `--help`/`--version`.
- **FR-007**: Existe un bloqueo exclusivo para operaciones mutantes (archivo de lock en `/run/wpa-tui/lock`, con PID y detección de locks obsoletos) y serialización en proceso; las operaciones de lectura pueden ejecutarse en paralelo si no interfieren.
- **FR-008**: La detección de init system se hace por presencia de directorios/estructura (`/run/runit` o servicio `sv` para runit; `/run/systemd/system` para systemd; `/run/openrc` para OpenRC). El control de servicios expone `Status`, `Start`, `Stop`, `Restart` y `WaitReady` con la misma semántica en los tres.
- **FR-009**: En runit se usa `sv status/start/stop/restart` sobre `/var/service/<servicio>`; en systemd `systemctl is-active/start/stop/restart`; en OpenRC `rc-service <servicio> status/start/stop/restart`. `WaitReady` comprueba la condición real (p. ej. socket de control de `wpa_supplicant` o lease de `dhcpcd`), no solo el estado del servicio.
- **FR-010**: Las operaciones de servicio registran el estado previo y solo se reinicia un servicio cuando la operación lo requiere o la configuración no se puede aplicar en caliente; el reinicio innecesario está prohibido.
- **FR-011**: La escritura de archivos de configuración es atómica: temporal en el mismo directorio, `fsync`, `rename`, preservando permisos (`0600` si hay secretos), con backup previo en `/var/lib/wpa-tui/backups/<archivo>/<timestamp>` y retención de las últimas 5 copias.
- **FR-012**: Antes de instalar una configuración se valida con la herramienta correspondiente cuando existe (`wpa_supplicant -t -c <tmp>`, `dhcpcd -T -f <tmp>` o equivalente) y con validación sintáctica propia; si falla, no se instala nada.
- **FR-013**: La configuración de `wpa_supplicant` se aplica preferentemente con `wpa_cli reconfigure` sobre el control interface (`/run/wpa_supplicant` o el detectado); si no está disponible o falla, se reinicia el servicio. `update_config` no se usa como fuente de verdad.
- **FR-014**: La configuración de `dhcpcd` se aplica por interfaz mediante bloque gestionado y `dhcpcd -n <iface>` o reinicio del servicio según el caso, verificando después que el proceso está activo y sirve a la interfaz.
- **FR-015**: El backend nativo detecta el control interface de `wpa_supplicant` (`-p`/`-i`) y el socket real en `/run/wpa_supplicant`; si `wpa_supplicant` no se ejecuta con `-M` o sin `ctrl_interface`, lo reporta y aplica el fallback de configuración + reinicio.
- **FR-016**: El estado persistente de recuperación (`pending-op.json` y `snapshots/`) vive en `$XDG_STATE_HOME/wpa-tui/` con fallback a `~/.local/state/wpa-tui/`, resuelto con el entorno inyectado (`config.DefaultStateDir`). `/var/lib/wpa-tui/` conserva metadatos (`networks.json`) y backups, y `/run/wpa-tui/` el lock y archivos temporales de runtime. Los permisos son `0700`/`0600` para root.
- **FR-017**: El runner de comandos es una interfaz sustituible (`Runner`) con implementación real y fake para tests; los tests no ejecutan comandos reales.
- **FR-018**: Existe un registro de eventos de aplicación en memoria (buffer acotado, compartido con 001) con redacción obligatoria de secretos antes de escribir cualquier entrada; el log a archivo es opcional y usa la misma redacción.
- **FR-019**: Todas las operaciones mutantes son idempotentes: consultan el estado actual y no hacen nada si el estado deseado ya se cumple.
- **FR-020**: Existe una operación de restauración de backup por archivo y una operación de rollback a un snapshot de configuración tomado al inicio de una operación compuesta. Un snapshot pendiente de una operación interrumpida se **ofrece** al usuario al arrancar y solo se restaura tras confirmación explícita (spec 006 FR-012); Decline conserva el snapshot y `pending-op.json`. `CompletePending` forma parte del contrato `Backend` (no opcional) para que una operación exitosa marque el pendiente como completado y el siguiente arranque no ofrezca ni restaure nada; si falla, el pipeline revierte. Mientras haya un pendiente sin resolver, no se inicia una nueva conexión.
- **FR-021**: Los errores del backend se normalizan a códigos `WPA-TUI-Exxx` (catálogo en `docs/error-catalog.md`) con causa, acción y detalle técnico; se preserva el stderr saneado para `--debug` y Diagnostics.
- **FR-022**: El backend expone una operación de "vista previa de cambios" que devuelve las diferencias de configuración que se aplicarían sin escribir nada.

## Requisitos no funcionales

- **NFR-001**: Ningún comando del sistema se ejecuta con shell ni con interpolación de cadenas; revisión automática/test que lo verifica.
- **NFR-002**: Ninguna contraseña, PSK, clave WEP o secreto 802.1X aparece en argv de procesos, logs, errores o archivos con permisos incorrectos.
- **NFR-003**: Los timeouts por defecto de comandos son 10 s (escaneo y DHCP según 002/003) y configurables; ningún comando puede colgar la aplicación.
- **NFR-004**: Los archivos gestionados conservan permisos y propietario originales (root:root) y las copias de seguridad son `0600`.
- **NFR-005**: El binario no depende de librerías dinámicas (`CGO_ENABLED=0`) y solo usa las herramientas del sistema documentadas en `docs/backends.md`.
- **NFR-006**: Cobertura de tests ≥ 80 % en `internal/backend/native` (parsers, writers, runner fake) y 100 % de los códigos de error del catálogo con al menos un test de clasificación.

## Fuera de alcance

- Implementación real de backends NetworkManager, iwd o ConnMan en v1 (solo contrato y detección con aviso de no soportado).
- Helper privilegiado con polkit o setuid; integración D-Bus.
- Gestión de Ethernet, VPN, bridges o firewall.
- Soporte de sistemas no Linux.

## Criterios de aceptación

- [ ] La UI no contiene `os/exec` ni rutas del sistema; todo pasa por `Backend` (test/revisión estática).
- [ ] El runner real ejecuta con `argv`, `LC_ALL=C`, timeout y cancelación; el fake permite simular código de salida, stderr y lentitud.
- [ ] Escritura atómica + backup + validación + rollback probados con archivos temporales y fixtures.
- [ ] Detección de init y de control interface cubierta con fixtures/entorno simulado.
- [ ] Lock exclusivo impide operaciones mutantes concurrentes y detecta locks obsoletos.
- [ ] Sin root se rechaza el arranque (código `4`) y `--export-diagnostics` funciona en solo lectura (test).
- [ ] Redacción de secretos verificada en logs y errores.
- [ ] QA manual en Void/runit con `wpa_supplicant` y `dhcpcd` reales.

## Preguntas abiertas y decisiones

- [ ] **Ruta de `wpa_supplicant.conf`**: la implementación actual incluye `native/wpa_path.go`, que inspecciona el `cmdline` de procesos `wpa_supplicant` en `Options.ProcDir` (default `/proc`) para detectar `-c`/`-c<path>`, con fallback a `/etc/wpa_supplicant/wpa_supplicant.conf` y respeto a una ruta explícita. Existen `wpa_path_test.go` con `proc` inyectado; la detección por interfaz, la selección entre múltiples procesos y el QA en un host real siguen pendientes de validación.
- [ ] **Servicios**: se implementa la misma abstracción para runit, systemd y OpenRC en `native/service.go` (`sv`, `systemctl`, `rc-service`) con `WaitReady`. OpenRC queda como mejor esfuerzo hasta QA; la decisión no implica validación en hosts reales.
- [x] **Rollback ofrecido y `CompletePending` obligatorio (decisión revisada, 2026-12-30)**: se revierte la restauración automática del arranque; el snapshot pendiente se ofrece con confirmación explícita y `Decline` conserva el estado. `CompletePending` pasa de interfaz opcional a método obligatorio del contrato `Backend` (implementado por native y fake; los fakes de test lo implementan) para que una conexión exitosa no deje `pending-op.json` vivo. Motivo: corrección de la revisión anterior y principio rector de no mutar sin decisión del usuario; el contrato solo tiene implementadores en este repositorio. Impacto: `internal/backend`, `internal/connect`, `internal/recovery`, `internal/app`, `cmd/wpa-tui`.
- [x] **Estado mutable (decisión, 2026-12-30)**: el estado persistente de recuperación (`pending-op.json` y `snapshots/<id>/`) se mueve a `$XDG_STATE_HOME/wpa-tui/` con fallback `~/.local/state/wpa-tui/`, según requisito de la iteración y `config.DefaultStateDir(env)` inyectable. `/var/lib/wpa-tui/` mantiene `networks.json` y `backups/`; `/run/wpa-tui/` mantiene el lock. Motivo: separar el estado de recuperación por usuario del estado del sistema y hacerlo testeable sin leer el entorno del proceso. Impacto: `StateStore.PendingDir`, `native.Options.RecoveryDir`, `internal/recovery` y la documentación de arquitectura/backends.

## Estado de implementación (2026-12-30)

Existen el contrato `Backend`, modelos, runner real/fake, backend nativo y fake, detección, servicios para tres init, `ConfigStore`, `FileLocker`, `StateStore`, normalización de errores y numerosos archivos de tests native/fake. El almacenamiento de `pending-op.json` y snapshots se delegó en `internal/recovery.Store`; `native.Options.RecoveryDir` recibe la ruta XDG resuelta en `cmd/wpa-tui` y `StateStore.PendingDir` permite inyectarla en tests. La detección de la ruta WPA desde un `proc` inyectado (`native/wpa_path.go`/`wpa_path_test.go`), el fixture `testdata/fixtures/dhcpcd-status.txt` y su parser (`internal/backend/parse/dhcpcd.go`) con tests están implementados; la medición local de cobertura supera el 80 % en los paquetes objetivo, pero el cierre final corresponde al coordinador. Permanece **En revisión**: la integración/validación final y el QA en Void/runit/systemd/OpenRC siguen pendientes.
