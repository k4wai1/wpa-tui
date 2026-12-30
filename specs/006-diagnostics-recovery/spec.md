# Spec: Diagnóstico, catálogo de errores y auto-recuperación

- **Feature ID**: 006-diagnostics-recovery
- **Estado**: En revisión
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0
- **Depende de**: 001-core-tui, 005-system-orchestration

## Resumen / Contexto

El usuario ha pedido explícitamente que la aplicación gestione todo el proceso de conexión y que, si cada paso falla, haya configuración extra y ayuda para resolverlo. En Wi-Fi los fallos se reparten por capas (radio, driver/firmware, servicio, configuración, autenticación, DHCP, rutas, DNS, internet, portal cautivo, conflictos con otros gestores) y las herramientas del sistema devuelven mensajes crípticos y dispersos.

Esta feature define el motor de diagnóstico, el catálogo de errores `WPA-TUI-Exxx`, las escaleras de remediación automática con su política de seguridad, la pantalla **Diagnostics**, el asistente de fallos y la exportación de informes redactados.

## Objetivo

Detectar, explicar y —cuando sea seguro— reparar automáticamente los fallos de Wi-Fi más comunes, y ofrecer al usuario un diagnóstico claro y accionable con evidencia y pasos siguientes cuando la reparación automática no sea posible o requiera su decisión.

## Historias de usuario

- **US-01** — Como usuario, quiero ver el estado de salud de mi Wi-Fi en una sola pantalla.
  - Dado que abro Diagnostics, cuando se ejecutan los checks, entonces veo cada comprobación con estado pass/warn/fail/skip, explicación y acción disponible.
- **US-02** — Como usuario, quiero que un fallo durante la conexión me diga qué pasó y qué se intentó reparar.
  - Dado que falla la etapa `Address`, cuando termina el flujo, entonces veo el código `WPA-TUI-E009`, la causa, las reparaciones intentadas, la acción sugerida y el botón/acción para abrir Diagnostics.
- **US-03** — Como usuario, quiero que lo que se puede arreglar solo se arregle solo.
  - Dado que `rfkill` bloquea por software la radio, cuando inicio una conexión con política `safe-auto` o `ask`, entonces se ofrece o aplica el desbloqueo y se registra como reparación.
- **US-04** — Como usuario, quiero decidir antes de acciones peligrosas.
  - Dado que hay que detener un NetworkManager en conflicto o recargar un driver, cuando el motor lo detecta, entonces me pide confirmación explícita explicando el impacto.
- **US-05** — Como usuario, quiero exportar un informe para pedir ayuda.
  - Dado Diagnostics, cuando elijo `Export report`, entonces se guarda un informe en texto/JSON sin contraseñas ni secretos y se muestra la ruta.
- **US-06** — Como usuario, quiero revisar los logs relevantes desde la aplicación.
  - Dado la pantalla Logs, cuando filtro por nivel o activo el seguimiento, entonces veo los eventos de la app y las últimas líneas relevantes del sistema (saneadas).
- **US-07** — Como usuario, quiero un asistente "Why can't I connect?" desde una red o desde Diagnostics.
  - Dado una red seleccionada, cuando elijo la ayuda de conexión, entonces se ejecutan checks rápidos y se proponen pasos concretos ordenados por probabilidad.
- **US-08** — Como usuario, quiero recuperarme de una operación interrumpida.
  - Dado que la aplicación se cerró a mitad de una operación, cuando vuelvo a abrirla, entonces detecta el snapshot pendiente y ofrece restaurarlo.

## Requisitos funcionales

- **FR-001**: Existe un motor de diagnóstico con checks registrados e independientes: privilegios, backend disponible, init system, radio (`rfkill`), interfaz inalámbrica presente, enlace up, driver cargado (`/sys/class/net/<iface>/device/driver`), errores de firmware/driver (`dmesg` filtrado si hay permisos), binarios requeridos y versiones, servicio `wpa_supplicant` y control interface, servicio `dhcpcd`, validez de configuración, gestores en conflicto (NetworkManager, iwd, ConnMan activos), estado de asociación (`iw dev <iface> link`), dirección IP y rutas, DNS efectivo, alcance del gateway, resolución DNS, conectividad HTTP y portal cautivo.
- **FR-002**: Cada check devuelve `id`, `title`, `status` (`pass`, `warn`, `fail`, `skip`), `detail`, `remediation` (si existe) y `requiresConfirmation` (bool). Un check que no puede ejecutarse por falta de permisos devuelve `skip` con explicación.
- **FR-003**: El catálogo de errores `WPA-TUI-Exxx` es único y está documentado en `docs/error-catalog.md`; como mínimo: `E001` radio bloqueada por software, `E002` radio bloqueada por hardware, `E003` sin interfaz inalámbrica, `E004` driver/firmware no disponible, `E005` servicio `wpa_supplicant` no disponible, `E006` configuración inválida, `E007` autenticación fallida (credenciales), `E008` red no encontrada/fuera de rango, `E009` timeout de DHCP, `E010` sin gateway/ruta por defecto, `E011` fallo de DNS, `E012` sin acceso a internet, `E013` portal cautivo detectado, `E014` gestor de red en conflicto, `E015` permiso denegado, `E016` herramienta requerida ausente, `E017` timeout de operación, `E018` seguridad no soportada, `E019` snapshot de operación pendiente inválido o corrupto (añadido en la iteración de recuperación al arranque; no tiene remediación automática).
- **FR-004**: Cada código tiene: título en inglés, causa probable, acción sugerida para el usuario, severidad y una escalera ordenada de remediaciones automáticas (0..n) con su clasificación (`safe`, `disruptive`, `destructive`) y máximo de intentos.
- **FR-005**: Las remediaciones `safe` (por ejemplo, desbloquear radio por software, arrancar un servicio detenido, reintentar DHCP, aplicar DNS del perfil, regenerar configuración desde backup) pueden aplicarse automáticamente según la política configurada; las `disruptive` y `destructive` (detener otro gestor de red, recargar driver, reiniciar un servicio con conexión activa, borrar configuración) requieren confirmación explícita del usuario y nunca se ejecutan con política `safe-auto`.
- **FR-006**: La política de auto-reparación es configurable: `ask` (por defecto: ofrece las `safe` y pregunta por el resto), `safe-auto` (aplica `safe` sin preguntar, pregunta por el resto) y `off` (solo informa). Toda remediación aplicada o rechazada se registra en el log y en el progreso de la operación.
- **FR-007**: Las remediaciones tienen límite de intentos (por defecto 2 por remediación y 4 por operación) y backoff; si se agotan, el error final incluye qué se intentó y qué no.
- **FR-008**: La pantalla **Diagnostics** ejecuta los checks de forma asíncrona, muestra el resultado agrupado por capas, permite `r` para repetir, abrir el detalle de cada check, ejecutar su remediación si existe, copiar el informe al portapapeles si el terminal lo soporta y exportar el informe.
- **FR-009**: La exportación de informe (`Export report` o flag `--export-diagnostics <ruta>`) genera texto legible y/o JSON con: versión de wpa-tui, kernel, distro, init, backend y capacidades, presencia/versión de herramientas, estado de servicios, resultados de checks, últimos eventos redactados y configuración redactada; excluye contraseñas, PSK, claves y contenido de certificados.
- **FR-010**: La pantalla **Logs** muestra el buffer de la aplicación con filtro por nivel (`debug`, `info`, `warn`, `error`), búsqueda simple y opción de seguir (`f`); puede incluir una sección de logs del sistema relevante (`wpa_supplicant`, `dhcpcd`, `dmesg`) si son legibles, saneada y acotada.
- **FR-011**: El asistente **Why can't I connect?** está disponible desde Networks (sobre una red seleccionada), desde Saved y desde Diagnostics; ejecuta los checks relevantes al contexto y presenta una lista priorizada de causas probables con acciones.
- **FR-012**: Al arrancar, antes de mostrar la UI, se inspecciona una vez `pending-op.json` y `snapshots/<id>/` (en `$XDG_STATE_HOME/wpa-tui/`, fallback `~/.local/state/wpa-tui/`) bajo el lock exclusivo `/run/wpa-tui/lock`, con timeout y cancelación por contexto. La inspección **no aplica nada**: (a) operación completada → no-op y limpieza del manifiesto; (b) operación en curso con snapshot válido → se **ofrece** restaurar mediante un modal de confirmación explícita (Restore / Decline / Details) que muestra operación, fecha/hora, severidad (`disruptive` para restaurar snapshot, `safe` para la remediación segura), archivos afectados legibles y sin secretos; no se restaura nada hasta que el usuario elige Restore; (c) snapshot corrupto, ausente o que no coincide con el manifiesto → error normalizado `WPA-TUI-E019`, aviso no bloqueante, `pending-op.json` intacto y sin mutación; (d) operación sin snapshot → se **ofrece** igualmente la remediación segura del catálogo (`E006` índice 1, clasificación `safe`) con confirmación explícita, y no se aplica sola. **Decline** no aplica nada y conserva `pending-op.json` y el snapshot intactos; la operación se vuelve a ofrecer en el siguiente arranque. El lock se libera antes de arrancar la TUI. En modo no interactivo (`--no-tui`, pipes, CI o sin TTY) no se ofrece, aplica ni limpia nada: solo se reporta la existencia de la operación pendiente por `stderr` sin secretos y sin bloquear el arranque. Mientras exista una operación pendiente sin resolver (ofrecida, rechazada o inválida), una nueva operación de conexión no puede empezar y se bloquea con un mensaje claro.
- **FR-013**: Toda remediación se ejecuta a través del `Backend` y respeta el bloqueo exclusivo y la idempotencia de 005; el resultado se refleja en la UI y en el log.
- **FR-014**: Los checks y remediaciones son rápidos y cancelables; Diagnostics muestra progreso por check y no bloquea la UI.
- **FR-015**: Los mensajes de error mostrados al usuario incluyen siempre el código (`WPA-TUI-E009`), título, causa y acción; el detalle técnico solo se muestra con `--debug` o en la vista de detalle.
- **FR-016**: Existe una operación de diagnóstico rápido (para el asistente) y otra completa (para Diagnostics); los resultados completos se pueden volver a ejecutar.

## Requisitos no funcionales

- **NFR-001**: La batería completa de checks termina en ≤ 5 s en un sistema normal (checks en paralelo cuando sea posible) y nunca supera 15 s.
- **NFR-002**: Ningún informe, log o mensaje de error contiene secretos; se aplica la redacción de 005 y hay tests dedicados.
- **NFR-003**: Ninguna remediación `disruptive`/`destructive` se ejecuta sin confirmación salvo política explícita del usuario que lo permita (y las `destructive` nunca se permiten automáticamente).
- **NFR-004**: Los checks no modifican el estado del sistema; solo las remediaciones lo hacen.
- **NFR-005**: Los tests simulan cada escenario con backend/runner fake y fixtures; no dependen de red real ni de `dmesg` real.
- **NFR-006**: El informe exportado es determinista en formato (orden estable de secciones) y seguro para compartir.

## Fuera de alcance

- Telemetría o envío automático de informes.
- Análisis de espectro, interferencias o rendimiento.
- Reparación automática de firmware ausente (solo diagnóstico y guía de instalación del paquete).
- Soporte de otros gestores de red más allá de detectarlos y avisar del conflicto.

## Criterios de aceptación

- [ ] Cada código `E001`–`E019` tiene entrada en `docs/error-catalog.md`, test de clasificación y, si aplica, remediación probada con backend falso.
- [ ] `E019` se devuelve con snapshot corrupto/inválido y `pending-op.json` permanece intacto (test).
- [ ] La política `ask`/`safe-auto`/`off` se respeta en todos los escenarios (test).
- [ ] Las remediaciones `disruptive`/`destructive` nunca se ejecutan sin confirmación (test).
- [ ] Diagnostics muestra todos los checks con estados y detalles; `r` repite; detalle y exportación funcionan.
- [ ] El informe exportado no contiene secretos (test con configuración que incluya PSK/contraseñas).
- [ ] El asistente "Why can't I connect?" produce causas priorizadas y acciones para escenarios simulados.
- [ ] La recuperación de snapshot pendiente se ofrece al arrancar y no se aplica hasta confirmación explícita; Decline conserva manifiesto y snapshot; el modo no interactivo reporta sin mutar; el lock queda libre antes de la TUI; una operación pendiente sin resolver bloquea nuevas conexiones (tests).
- [ ] `CompletePending` forma parte del contrato `Backend`; un error al completar revierte la operación y un completado correcto impide que el siguiente arranque ofrezca o restaure el snapshot (tests).
- [ ] QA manual en Void con radio bloqueada, servicio parado, contraseña mala y sin root.

## Preguntas abiertas y decisiones

- [ ] **`dmesg`**: existe clasificación de fixtures, pero no un check de `dmesg` registrado en el motor. La propuesta de devolver `skip` sin permisos queda pendiente de implementación; actualmente no se lee `dmesg`.
- [ ] **Formato de exportación**: texto legible por defecto; JSON con `--export-diagnostics-json` o con destino `.json`, ambos redactados.
- [ ] **Acción Connect del asistente**: el asistente prioriza causas y muestra acciones, pero Enter solo produce un toast informativo; no inicia el flujo de conexión. La propuesta sigue pendiente.
- [x] **Ruta de snapshots (decisión, 2026-12-30)**: `pending-op.json` y `snapshots/<id>/` se guardan juntos en `$XDG_STATE_HOME/wpa-tui/` (fallback `~/.local/state/wpa-tui/`), resueltos por `config.DefaultStateDir(env)` e inyectables. Motivo: requisito de la iteración; separar el estado de recuperación y poder inyectar la ruta en tests. Impacto: `internal/recovery`, `cmd/wpa-tui`, `docs/architecture.md`, `docs/backends.md`.
- [x] **Semántica de «se ofrece restaurar» (decisión revisada, 2026-12-30)**: se revierte la interpretación automática de la iteración anterior. La TUI es una extensión de los comandos de administración y no debe mutar configuración sin que el usuario lo vea y lo decida (principios 4 y 5). Ahora `InspectOnStartup` solo prepara una oferta; `Apply` se ejecuta únicamente tras pulsar Restore en el modal (patrón de confirmación compartido con las remediaciones disruptivas/destructivas) y `Decline` no muta nada, conserva `pending-op.json` y el snapshot, y la oferta reaparece en el siguiente arranque. Motivo: corregir la revisión anterior; FR-012/US-08 dicen «se ofrece restaurar». Impacto: `internal/recovery`, `internal/app`, `cmd/wpa-tui`, docs.
- [x] **Operación sin snapshot (decisión revisada, 2026-12-30)**: se ofrece la remediación `E006` índice 1 (regenerar bloques gestionados), clasificada `safe`; solo se aplica si el usuario acepta Restore. Al aplicarse se marca la operación como `non_restorable`, se registra y se limpia `pending-op.json`; ninguna remediación disruptiva/destructiva se ejecuta sin confirmación. Motivo: cumplir la clasificación `safe` y la nueva semántica de oferta. Impacto: `internal/recovery`.
- [x] **Modo no interactivo (decisión, 2026-12-30)**: `--no-tui` o la ausencia de TTY (stdin/stdout no terminal) no ofrecen, aplican ni limpian nada; reportan la operación pendiente por `stderr` sin secretos y terminan con éxito sin bloquear. No se añade subcomando CLI de recuperación en esta iteración (implicaría rediseñar el parseo de flags y la spec 007); queda anotado como pendiente con la propuesta `wpa-tui recovery status|restore|decline` sobre el mismo `Store`. Motivo: alcance acotado y principio de no mutar en no interactivo.
- [x] **Bloqueo de operaciones concurrentes (decisión, 2026-12-30)**: mientras `PendingRecovery` esté activo (oferta visible, rechazada o manifiesto/snapshot inválido), `startConnect` devuelve `WPA-TUI-E006` «Pending operation unresolved» con acción clara y no inicia el pipeline; al aceptar Restore y completarse con éxito se limpia el estado y se desbloquea. Motivo: evitar que una conexión nueva pise el estado pendiente. Impacto: `internal/app`, docs.

## Estado de implementación (2026-12-30)

Están implementados el catálogo `E001`–`E019`, motor con paralelismo acotado, políticas de remediación, informes texto/JSON redactados, asistente, helpers de snapshot y los modelos de Diagnostics/Logs/Assistant, con pruebas unitarias y de pantallas. La recuperación al arranque está implementada en `internal/recovery` (`LoadPendingOp`/`SavePendingOp` atómicos con permisos `0600`; `InspectOnStartup` que solo lee y limpia operaciones completadas; `Apply` bajo el lock exclusivo solo tras aceptación; `Decline` sin mutación que conserva manifiesto y snapshot; casos completada/oferta/corrupta `E019`/sin snapshot con remediación `safe`), con `pending-op.json` y `snapshots/` en `$XDG_STATE_HOME/wpa-tui/` (fallback `~/.local/state/wpa-tui/`). `cmd/wpa-tui` inspecciona una vez antes de la UI, libera el lock antes de arrancarla y muestra el modal de oferta; `--no-tui` y las rutas sin TTY reportan sin mutar; `PendingRecovery` bloquea nuevas conexiones; `CompletePending` es parte del contrato `Backend` y el pipeline lo invoca al completar con éxito (un fallo revierte). Sigue **En revisión**: `FullChecks` agrupa 10 checks en lugar de exponer todos los checks independientes exigidos; no hay check `dmesg` registrado (solo clasificadores puros y fixtures), logs del sistema ni copia al portapapeles; varias remediaciones nativas devuelven `unsupported`; la política implementada pide confirmación para remediaciones disruptivas incluso con `safe-auto`, formulaciones de la spec que deben armonizarse; `ExportReport` sí se asigna en `main` mediante `interactiveReportExporter`, pero la exportación TUI y su QA deben validarse; y falta QA real. La suite final no se da por validada en esta revisión documental.
