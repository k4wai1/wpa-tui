# Constitución de wpa-tui

- **Proyecto**: wpa-tui
- **Versión**: 0.1.0
- **Fecha**: 2026-12-30
- **Ámbito**: TUI en Go para gestionar Wi-Fi en Linux (código futuro en `cmd/` e `internal/`, specs en `specs/`, documentación en `docs/`).

Esta constitución define los principios no negociables del proyecto. Toda spec, plan, tarea y revisión debe poder verificarse contra ellos. Si una norma entra en conflicto con la constitución, prevalece la constitución y se enmienda el documento afectado o la propia constitución.

## Principios

### I. TUI primero, teclado primero, interfaz en inglés

wpa-tui es una aplicación de terminal interactiva, limpia e intuitiva, pensada para usarse sin memorizar comandos.

- Todo el texto visible de la interfaz (etiquetas, mensajes, errores, ayuda, confirmaciones) está en **inglés**; la documentación del repositorio está en **español**.
- Toda acción es alcanzable solo con teclado; el ratón es opcional y nunca el único camino.
- Las teclas relevantes se muestran en pantalla (barra de ayuda contextual) y existe una ayuda global (`?`).
- Cada pantalla tiene estados explícitos de carga, vacío, error y éxito con una acción sugerida.
- La interfaz nunca muestra trazas crudas ni mensajes de error de herramientas del sistema sin traducir; `--debug` puede revelar detalle técnico.
- Verificación: recorrer todas las pantallas y acciones solo con teclado; revisar que no haya texto en español en la UI ni texto en inglés en la documentación salvo términos técnicos.

### II. Todo cambio nace de una spec (SDD)

El proyecto sigue Spec-Driven Development:

1. **Constitución**: principios no negociables (este documento).
2. **Spec**: problema, historias de usuario, requisitos funcionales `FR-xxx`, requisitos no funcionales `NFR-xxx`, criterios de aceptación, fuera de alcance y preguntas abiertas.
3. **Plan**: decisiones técnicas con alternativas consideradas, estructura de archivos, contratos, riesgos y fases.
4. **Tasks**: tareas por fases con checkboxes (`- [ ] T001 [P] ...`), dependencias, política de paralelización y trazabilidad.
5. **Implementación**: solo lo especificado; si aparece algo nuevo, primero se actualiza la spec.
6. **Verificación**: tests automáticos y QA manual anotado en `tasks.md`.

- Cada feature vive en `specs/NNN-nombre/` con `spec.md`, `plan.md` y `tasks.md`.
- Los requisitos no se borran: si cambian, se editan y se anota el motivo en la spec.
- Verificación: no hay cambios de comportamiento sin una spec que los respalde y tareas que los tracen.

### III. Backend nativo de Void Linux con abstracción de backend

La UI nunca ejecuta comandos del sistema ni lee archivos de configuración del sistema directamente.

- Toda interacción con el sistema pasa por la interfaz `Backend` (detección, capacidades, interfaces, escaneo, radio, perfiles, conexión, configuración, servicios, diagnóstico).
- La primera implementación es el backend **nativo** para Void Linux: `runit` (`sv`) + `wpa_supplicant` + `dhcpcd` + `iw` + `rfkill` + `ip`, con soporte de detección de init (`runit`, `systemd`, `OpenRC`) y sin depender de NetworkManager.
- El diseño admite backends futuros (NetworkManager, iwd, ConnMan) sin reescribir la UI; las acciones no soportadas por un backend se deshabilitan o se explican según `Capabilities`.
- Verificación: buscar en `internal/ui` y `internal/app` referencias a `exec.Command`, `os/exec`, rutas de `/etc` o nombres de binarios del sistema; deben ser cero fuera del backend.

### IV. Orquestación completa y auto-recuperación

La aplicación gestiona **todo** el ciclo de vida de una conexión Wi-Fi, no solo lanza comandos sueltos.

- Pipeline de conexión con etapas explícitas y observables: preflight → preparación (rfkill, link, servicio) → autenticación → direccionamiento (DHCP/estática) → rutas/DNS → verificación → resultado.
- Ante un fallo conocido, la aplicación aplica una escalera de remediación automática documentada en `docs/error-catalog.md`, con límite de intentos y registro visible de cada intento.
- Las acciones disruptivas o destructivas (detener un gestor de red en conflicto, recargar driver, desconectar una red activa, olvidar una red, desactivar la radio, sobrescribir configuración) requieren confirmación explícita salvo que el usuario haya configurado lo contrario para las no destructivas.
- Toda operación que modifique el sistema es idempotente, atómica y con rollback: nunca se deja la interfaz o la configuración en un estado a medias.
- Cancelar una operación en curso no corrompe el estado previo.
- Verificación: probar con backend falso un fallo en cada etapa; comprobar que hay remediación o error accionable, que se registra el intento y que el estado previo se restaura al cancelar o fallar.

### V. Seguridad, privilegios mínimos y privacidad

- Las operaciones de mutación requieren UID efectivo 0. Sin privilegios, wpa-tui arranca en **modo solo lectura**: muestra estado y diagnósticos, deshabilita mutaciones con una explicación clara y sugiere `sudo wpa-tui`. No escala privilegios por sí mismo (sin `sudo`/polkit invocados internamente en v1).
- Las contraseñas, PSK, claves privadas y secretos de 802.1X nunca se escriben en logs, informes de diagnóstico, argumentos de línea de comandos, mensajes de error ni capturas.
- La configuración del sistema se escribe de forma atómica (temporal en el mismo directorio, `fsync`, `rename`), con permisos `0600` cuando contiene secretos y copia de seguridad previa.
- Nunca se ejecuta un shell intermedio: los comandos se invocan con `argv` explícito y sin interpolación.
- Sin telemetría, sin analytics y sin peticiones de red no documentadas. Las únicas salidas de red son las comprobaciones de conectividad y portal cautivo descritas en la spec 003.
- Verificación: tests de redacción de secretos; revisión de que ningún `exec.Command` use `sh -c`; comprobar permisos de los archivos generados.

### VI. Go estático y dependencias mínimas

- Un único binario en Go, sin daemon, sin CGO (`CGO_ENABLED=0`), para `linux/amd64` y `linux/arm64`.
- Dependencias de terceros acotadas a la pila TUI: `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/bubbles` y `github.com/charmbracelet/lipgloss` (y sus dependencias transitivas). Cualquier otra requiere justificación en la spec/plan y aprobación explícita.
- Herramientas del sistema permitidas en runtime (backend nativo): `iw`, `wpa_supplicant`, `wpa_cli`, `wpa_passphrase`, `dhcpcd`, `rfkill`, `ip`, `sv`/`systemctl`/`rc-service` y `hostname`/`hostnamectl` según el init.
- Sin frameworks web, sin bases de datos, sin archivos binarios de estado.
- Verificación: `go.mod` solo contiene dependencias permitidas; `CGO_ENABLED=0 go build` produce un binario estático (`file`/`ldd`).

### VII. Experiencia limpia, accesible y en inglés

- Diseño visual sobrio y coherente: cabecera de estado persistente, secciones claras, foco siempre visible, sin animaciones innecesarias ni parpadeo.
- El significado nunca depende solo del color: se acompaña de iconos/texto (`[ok]`, `[!]`, `[x]` o equivalentes ASCII).
- Se respetan `NO_COLOR`, `--no-color` y un modo ASCII; la interfaz funciona en consolas de 16 colores y en `kmscon`/TTY.
- La interfaz se adapta a terminales desde 80×24 y degrada con elegancia hasta 60×18.
- Toda operación larga muestra progreso, tiempo transcurrido y permite cancelar; la UI nunca se bloquea esperando a un comando del sistema.
- Verificación: probar en 80×24, 60×18, 120×40, `TERM=xterm-256color` y `TERM=linux`; revisar foco y contraste; comprobar que `NO_COLOR=1` elimina el color.

### VIII. Testabilidad y observabilidad acotada

- Todo el comportamiento depende de interfaces sustituibles: runner de comandos, reloj, backend. Los tests unitarios no tocan la red real ni el sistema real.
- Los parsers de salidas del sistema (`iw`, `wpa_cli`, `rfkill`, `ip`, `sv`) se prueban con fixtures reales saneados en `testdata/fixtures/`.
- Las vistas y transiciones de estado tienen tests y archivos dorados (golden) para detectar regresiones visuales.
- El log de la aplicación es un buffer en memoria acotado (máximo 500 entradas) con redacción de secretos; el archivo de log es opcional y también acotado/rotado.
- Los diagnósticos exportables son reproducibles, legibles y están redactados.
- Verificación: `go test ./...` en verde sin privilegios ni red; golden files actualizados solo con justificación en la spec.

### IX. Documentación viva

- `README.md`, `AGENTS.md`, `docs/` y las specs se mantienen sincronizados con el código.
- Cada requisito de una spec es trazable a tareas y, cuando exista implementación, a tests.
- Los catálogos operativos (`docs/backends.md`, `docs/error-catalog.md`, `docs/ux-guide.md`, `docs/nmtui-parity.md`) son la referencia para implementar y ampliar la aplicación.

## Enmiendas

- **v0.1.0 (2026-12-30)** — Versión inicial. Define los nueve principios, el alcance Void/runit + `wpa_supplicant` + `dhcpcd` como backend nativo y la estructura SDD en `.specify/` y `specs/`.

## Gobernanza

- **Ubicación de la constitución**: `.specify/memory/constitution.md`.
- **Plantillas**: `.specify/templates/spec-template.md`, `plan-template.md`, `tasks-template.md`.
- **Specs**: `specs/NNN-nombre/` (numeración correlativa de tres dígitos y nombre en kebab-case). Cada spec referencia la versión de la constitución con la que se redactó.
- **Enmiendas**: cualquier cambio en esta constitución requiere una justificación escrita (motivo, impacto en specs existentes, versión y fecha nuevas), actualizar el encabezado y revisar las specs afectadas. Los cambios incompatibles suben la versión mayor; los añadidos compatibles, la menor; las aclaraciones, el parche.
- **Cumplimiento**: una tarea no se da por terminada si incumple algún principio. Las excepciones deben documentarse en la spec y aprobarse explícitamente en la enmienda correspondiente.
- **Revisión**: antes de cerrar una feature se comprueba el checklist de `AGENTS.md` y se anota el QA manual en `tasks.md`.
