# Spec: CLI, configuración, ajustes y empaquetado

- **Feature ID**: 007-cli-config-settings
- **Estado**: En revisión
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0
- **Depende de**: 001-core-tui, 005-system-orchestration

## Resumen / Contexto

wpa-tui necesita una invocación predecible (flags, variables de entorno, archivo de configuración), una pantalla de ajustes para preferencias del usuario, rutas claras para configuración y estado, y reglas de compilación/distribución (binario estático, versionado, licencia). Sin esto, cada feature improvisaría dónde guardar preferencias, cómo preceder flags y entorno o cómo reportar versión y errores de uso.

Esta feature define la superficie de línea de comandos, el esquema y la precedencia de configuración, la pantalla **Settings**, las rutas XDG/sistema, la política de privacidad, los códigos de salida y el contrato de build/empaquetado.

## Objetivo

Definir de forma completa y verificable cómo se invoca, configura, versiona y compila wpa-tui, con una experiencia de configuración coherente y segura.

## Historias de usuario

- **US-01** — Como usuario, quiero consultar la ayuda y la versión desde la terminal.
  - Dado `wpa-tui --help` o `--version`, cuando lo ejecuto, entonces obtengo la lista de flags con descripción en inglés y la versión con commit y fecha de build.
- **US-02** — Como usuario, quiero forzar un backend, una interfaz o un archivo de configuración concreto.
  - Dado `--backend native --interface wlp2s0 --config /tmp/wpa-tui.toml`, cuando arranco, entonces se usan esos valores y un valor inválido produce un error claro con código de salida de uso.
- **US-03** — Como usuario, quiero ajustar preferencias desde la propia aplicación.
  - Dado Settings, cuando cambio tema, intervalo de escaneo, política de auto-reparación o endpoints de verificación, entonces se guardan y se aplican sin reiniciar la app.
- **US-04** — Como usuario, quiero exportar un diagnóstico sin abrir la interfaz.
  - Dado `wpa-tui --export-diagnostics /tmp/report.txt`, cuando termino, entonces se escribe el informe redactado y el proceso sale con 0.
- **US-05** — Como usuario, quiero que los flags inválidos o la falta de backend tengan códigos de salida claros y mensajes útiles.
  - Dado `wpa-tui --backend inventado`, cuando ejecuto, entonces veo el error y el proceso sale con código 2.
- **US-06** — Como usuario, quiero saber qué datos salen de mi equipo.
  - Dado la documentación de privacidad y `--help`, cuando leo, entonces sé que no hay telemetría y cuáles son las únicas comprobaciones de red opcionales.
- **US-07** — Como empaquetador o desarrollador, quiero compilar un binario estático reproducible para amd64 y arm64.
  - Dado el repositorio, cuando ejecuto los comandos documentados, entonces obtengo `wpa-tui` estático con versión inyectada.

## Requisitos funcionales

- **FR-001**: Flags de línea de comandos: `--backend <auto|native|networkmanager|iwd|connman>`, `--interface <name>`, `--config <path>`, `--no-color`, `--ascii`, `--debug`, `--log-file <path>`, `--export-diagnostics <path>`, `--no-tui`, `--help`/`-h` y `--version`/`-v`. `--no-tui` (o la ausencia de TTY en stdin/stdout) no inicia la TUI ni muta estado: reporta por `stderr` una operación pendiente de recuperación, sin secretos, y sale con 0. Un flag desconocido o con valor inválido produce error de uso con código 2 y no arranca la TUI.
- **FR-002**: `--help` muestra uso, flags, variables de entorno reconocidas, rutas de configuración y atajos básicos, en inglés y sin secretos; `--version` muestra versión semántica, commit y fecha de build inyectados en compilación.
- **FR-003**: `--export-diagnostics <path>` ejecuta el diagnóstico completo (spec 006), escribe el informe redactado y sale con 0 si se generó; no requiere TUI ni terminal interactiva; en modo no root ejecuta solo los checks posibles y lo indica. Como ruta no interactiva, reporta por `stderr` si existe una operación pendiente de recuperación sin ofrecerla, aplicarla ni limpiarla (spec 006 FR-012).
- **FR-004**: Precedencia de configuración: flags de línea de comandos > variables de entorno > archivo de configuración > valores por defecto. Variables reconocidas: `NO_COLOR` (estándar), `WPA_TUI_BACKEND`, `WPA_TUI_INTERFACE`, `WPA_TUI_CONFIG`, `WPA_TUI_DEBUG`.
- **FR-005**: Archivo de configuración en `$XDG_CONFIG_HOME/wpa-tui/config.toml` (por defecto `~/.config/wpa-tui/config.toml`; para root, el XDG de root o `/root/.config/wpa-tui/config.toml`), formato TOML con esquema estricto documentado; claves desconocidas se ignoran con aviso en el log; valores inválidos usan el default con aviso y se muestran en Diagnostics; archivo ausente es válido (solo defaults).
- **FR-006**: Claves de configuración (mínimo): `theme` (`auto|dark|light`, default `auto`), `color` (`auto|always|never`, default `auto`), `ascii` (`auto|always|never`, default `auto`), `scan_interval_seconds` (5–60, default 10), `auto_repair` (`ask|safe-auto|off`, default `ask`), `confirm_destructive` (bool, default `true`), `show_config_preview` (bool, default `true`), `verify_dns_host` (string, default `example.com`), `verify_http_url` (string, default `http://connectivitycheck.gstatic.com/generate_204`), `verify_internet` (bool, default `true`), `timeouts` (por etapa/comando con defaults de 002/003/005), `log_level` (`debug|info|warn|error`, default `info`), `log_file` (string, vacío por defecto).
- **FR-007**: La pantalla **Settings** permite editar todas las preferencias de usuario de FR-006 con controles de teclado (selectores, toggles, campos de texto con validación), mostrar sus valores actuales y defaults, y restaurar los valores por defecto con confirmación; los cambios se guardan de forma atómica y se aplican sin reiniciar la aplicación (o se indica si requieren reinicio).
- **FR-008**: Los ajustes que implican peticiones de red (`verify_internet`, `verify_dns_host`, `verify_http_url`) muestran una explicación clara de qué se contacta y permiten desactivarlos; con `verify_internet=false` no se realizan peticiones HTTP externas ni resolución de nombres de verificación.
- **FR-009**: Rutas del sistema: configuración de usuario en XDG; estado y backups de root en `/var/lib/wpa-tui/`; runtime y lock en `/run/wpa-tui/`; log opcional en la ruta configurada (por defecto vacío). La aplicación crea los directorios con permisos `0700` si faltan y tiene privilegios.
- **FR-010**: Códigos de salida: `0` éxito, `1` error genérico, `2` error de uso (flag inválido), `3` backend no disponible, `4` permiso denegado, `5` operación cancelada por el usuario, `6` error de configuración inválida, `7` error de diagnóstico/exportación. Documentados en `--help` o README.
- **FR-011**: Privacidad: sin telemetría, sin analytics, sin envío de informes; las únicas salidas de red son las verificaciones de conectividad/portal descritas y configurables; el README y `docs/architecture.md` listan todas las conexiones salientes posibles.
- **FR-012**: Seguridad: nunca se aceptan contraseñas por argv ni por variables de entorno; `--debug` no desactiva la redacción de secretos; los archivos de configuración de usuario se crean con permisos seguros (`0600` si el usuario lo prefiere o `0644` al no contener secretos, documentado).
- **FR-013**: Build: `CGO_ENABLED=0`, `go build -trimpath -ldflags "-s -w -X main.version=... -X main.commit=... -X main.date=..." -o wpa-tui ./cmd/wpa-tui`; objetivos `linux/amd64` y `linux/arm64`; `go.mod` fija versión de Go (≥ 1.26) y dependencias permitidas por la constitución.
- **FR-014**: Licencia GPL-3.0-or-later en `LICENSE`; README y AGENTS documentan autoría (`k4wai1`), comandos de build/test y estructura de documentación.
- **FR-015**: La aplicación captura `SIGINT`, `SIGTERM`, `SIGHUP` y `SIGQUIT` para restaurar el terminal y registrar un error saneado; un pánico muestra un mensaje accionable sin volcar secretos.
- **FR-016**: Existe validación de configuración al arrancar y en Settings; los errores indican la clave y el valor esperado en inglés.
- **FR-017**: El flag `--interface` preselecciona la interfaz en todas las pantallas; si el nombre no existe, se muestra un error con la lista de interfaces disponibles y código de salida 2 en modo no interactivo o banner en la TUI.

## Requisitos no funcionales

- **NFR-001**: El parseo de flags y la carga de configuración completan en < 20 ms.
- **NFR-002**: El binario estático no enlaza libc dinámica (`CGO_ENABLED=0`) y funciona en un Void Linux base con las herramientas listadas en `docs/backends.md`.
- **NFR-003**: Tests de precedencia flags > entorno > archivo > defaults y de todos los códigos de salida.
- **NFR-004**: Ningún secreto en argv, entorno, archivo de usuario, logs o `--help`.
- **NFR-005**: Versionado semántico; `--version` siempre refleja el build real (test de inyección con ldflags).
- **NFR-006**: La documentación de privacidad y flags se mantiene sincronizada con la implementación (test de `--help` contra lista de flags esperada o revisión documentada).

## Fuera de alcance

- Subcomandos no interactivos para conectar/desconectar o salida JSON de estado (futura spec si se pide).
- Localización de la interfaz a otros idiomas.
- Empaquetado en repositorios de distros (plantilla de `xbps` para Void como tarea futura documentada, no en v1).
- Actualización automática del binario.
- Perfiles de configuración múltiples.

## Criterios de aceptación

- [ ] Todos los flags y variables de entorno funcionan con la precedencia definida y tienen tests.
- [ ] `--help` y `--version` muestran la información esperada sin abrir la TUI.
- [ ] `--export-diagnostics` genera informe redactado y devuelve el código correcto.
- [ ] Settings edita, valida, persiste y restaura defaults; los cambios aplicables se aplican sin reiniciar.
- [ ] Códigos de salida `0`–`7` probados.
- [ ] Build estático amd64 y arm64 verificado; `--version` inyectada correctamente.
- [ ] Configuración TOML inválida produce avisos y fallback a defaults sin romper el arranque.
- [ ] QA manual de flags, Settings y exportación en Void.

## Preguntas abiertas y decisiones

- [ ] **Log opcional**: `log_file` y `--log-file` están vacíos por defecto; se activan desde flag, entorno, TOML o Settings.
- [ ] **Backends no nativos**: se aceptan `networkmanager`, `iwd` y `connman` en el parser y devuelven un error claro de backend no implementado con código de salida `3`.
- [ ] **Endpoints**: se mantienen los defaults de ejemplo `example.com` y `http://connectivitycheck.gstatic.com/generate_204`, configurables y desactivables, documentados en privacidad.

## Estado de implementación (2026-12-30)

Existen flags y ayuda, precedencia flags > entorno > TOML > defaults, parser/escritor TOML propio, guardado atómico, versión inyectable, códigos `0`–`7`, exportación CLI y modelo Settings con pruebas. Permanece **En revisión**: Settings no expone todos los timeouts/preferencias y la exportación desde la TUI está cableada en `main` pero pendiente de validación. La implementación actual de `main.go` pasa `config.DefaultConfigPath(env)` a la TUI cuando no hay flag/entorno, con test asociado, y `options.go` lista `WPA_TUI_LOG_FILE`/`WPA_TUI_LOG_LEVEL` en la ayuda, también con test. Faltan la verificación final de builds amd64/arm64 y QA en Void. El parser trata muchas líneas malformadas como avisos, pero el comportamiento completo ante TOML corrupto debe revisarse antes de afirmar el fallback exigido.
