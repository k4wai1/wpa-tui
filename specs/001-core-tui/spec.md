# Spec: Núcleo de la TUI (shell, navegación, estado y accesibilidad)

- **Feature ID**: 001-core-tui
- **Estado**: En revisión
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0
- **Depende de**: —

## Resumen / Contexto

En Void Linux (y Linux en general sin NetworkManager) gestionar Wi-Fi exige combinar `wpa_cli`, `wpa_supplicant`, `dhcpcd`, `rfkill`, `iw` y `sv`, cada uno con su propio formato de salida y sus propios errores. Herramientas como `nmtui` no existen en este stack. El usuario necesita una única interfaz de terminal, limpia y en inglés, que muestre el estado real de la conexión y desde la que se pueda hacer todo sin recordar comandos.

Esta feature define el esqueleto común de la aplicación: arranque, layout, navegación por teclado, cabecera de estado, ayuda, confirmaciones, notificaciones, presentación de errores, temas y accesibilidad. El resto de features (escaneo, conexión, gestión, orquestación, diagnóstico y CLI) se enchufan a esta base sin rediseñar la experiencia.

## Objetivo

Proporcionar el shell interactivo de wpa-tui en Go con una experiencia consistente, en inglés, operable solo con teclado, con estados explícitos y sin bloqueos, de modo que todas las funcionalidades posteriores compartan navegación, presentación de estado y manejo de errores.

## Historias de usuario

- **US-01** — Como usuario, quiero abrir `wpa-tui` y ver de un vistazo el estado del Wi-Fi (interfaz, radio, red conectada, IP, señal) y las secciones disponibles.
  - Dado un sistema con interfaz inalámbrica, cuando lanzo `wpa-tui`, entonces veo la cabecera de estado y las secciones Networks, Saved, Interface, Diagnostics, Logs y Settings.
- **US-02** — Como usuario, quiero navegar y actuar solo con teclado de forma predecible.
  - Dada cualquier pantalla, cuando pulso flechas/`j`/`k`, `Tab`/`Shift+Tab`, `Enter`, `Esc`, entonces el foco y la acción responden de forma consistente y visible.
- **US-03** — Como usuario, quiero descubrir las teclas disponibles sin salir de la aplicación.
  - Dada cualquier pantalla, cuando pulso `?`, entonces se abre una ayuda con las teclas globales y las de la pantalla actual; `Esc` la cierra.
- **US-04** — Como usuario, quiero que las acciones peligrosas me pidan confirmación.
  - Dado que voy a desconectar, olvidar una red o desactivar la radio, cuando pulso la tecla de acción, entonces aparece un diálogo modal con Cancel preseleccionado y Enter no ejecuta la acción hasta elegirla explícitamente.
- **US-05** — Como usuario, quiero ver el progreso de operaciones largas y poder cancelarlas.
  - Dado un escaneo o una conexión en curso, cuando miro la pantalla, entonces veo la etapa actual, un indicador de actividad, el tiempo transcurrido y que `Esc`/`Ctrl+C` cancela; la interfaz sigue respondiendo.
- **US-06** — Como usuario sin root, quiero un mensaje claro que me indique que la aplicación requiere privilegios, sin arrancar ni modificar nada.
  - Dado que ejecuto `wpa-tui` sin privilegios, cuando arranca, entonces se rechaza el arranque con el mensaje `wpa-tui requires root privileges to run. Start it with: sudo wpa-tui`, código de salida `4`, y no se inicia la TUI ni se ejecuta ninguna mutación.
- **US-07** — Como usuario con terminal reducida o sin colores, quiero que la interfaz siga siendo legible.
  - Dado `NO_COLOR=1` o `--no-color`, cuando navego, entonces la interfaz no usa color y el estado se distingue por texto/iconos; dado un terminal de 60×18, la interfaz no se rompe.
- **US-08** — Como usuario, quiero que un error me diga qué pasó, por qué y qué hacer.
  - Dado un fallo de una operación, cuando termina, entonces veo un mensaje en inglés con causa probable, acción sugerida y acceso a Diagnostics/Logs; nunca una traza cruda por defecto.

## Requisitos funcionales

- **FR-001**: El binario `wpa-tui` arranca en modo TUI a pantalla completa y al salir (normal, error o señal) restaura el terminal (cursor, modo alternativo, eco, modo raw).
- **FR-002**: Existe una cabecera de estado persistente con: backend activo, interfaz seleccionada, estado de la radio (on/off/blocked), estado de conexión (SSID o `Not connected`), dirección IPv4 (o `—`) y calidad de señal cuando hay conexión.
- **FR-003**: La navegación principal ofrece las secciones **Networks**, **Saved**, **Interface**, **Diagnostics**, **Logs** y **Settings**, accesibles con atajos globales y visibles en la barra de pestañas o menú.
- **FR-004**: Teclas globales consistentes: flechas y `j`/`k` para moverse, `Enter` para seleccionar/confirmar, `Esc` para volver/cancelar, `Tab`/`Shift+Tab` para cambiar de panel o sección, `/` para filtrar cuando la pantalla lo admita, `r` para refrescar, `?` para ayuda, `q` para salir, `Ctrl+C` para cancelar la operación en curso o salir si no hay ninguna.
- **FR-005**: Las acciones disruptivas o destructivas abren un diálogo modal de confirmación con `Cancel` preseleccionado, texto explícito de la consecuencia y confirmación solo tras mover el foco a la acción.
- **FR-006**: Las operaciones largas se ejecutan de forma asíncrona y muestran una vista de progreso con etapa actual, subestado, indicador de actividad, tiempo transcurrido y opción de cancelar; la UI no se bloquea ni deja de atender teclas.
- **FR-007**: El sistema de notificaciones (toasts) muestra mensajes de severidad info/success/warning/error; los de error permanecen hasta ser descartados y ofrecen abrir Diagnostics o Logs.
- **FR-008**: La presentación de errores usa un catálogo de códigos `WPA-TUI-Exxx` con mensaje en inglés, causa probable y acción sugerida; con `--debug` se muestra el detalle técnico adicional.
- **FR-009**: La interfaz se adapta a terminales desde 80×24 y degrada hasta 60×18 sin romper bordes ni ocultar la acción principal; en tamaños menores muestra un aviso de tamaño mínimo.
- **FR-010**: Temas `auto`, `dark` y `light`; se respetan `NO_COLOR` y `--no-color`; existe modo ASCII (`--ascii` o configuración) que sustituye glifos Unicode por equivalentes ASCII.
- **FR-011**: La información nunca depende solo del color: los estados usan etiquetas/iconos además del color, y el foco es siempre visible en todos los controles.
- **FR-012**: Existe una máquina de estados global (`idle`, `scanning`, `connecting`, `connected`, `disconnected`, `error`, `read-only`) reflejada en la cabecera; las operaciones mutantes se serializan (como máximo una en curso) y las acciones en conflicto se deshabilitan o encolan según la spec. El estado `read-only` solo puede darse en el modelo interno (por ejemplo con un backend inyectado en tests); la CLI no arranca la TUI sin UID efectivo 0 (FR-019).
- **FR-013**: La pantalla **Logs** muestra el buffer en memoria de eventos de la aplicación (máximo 500 entradas) con nivel, hora y mensaje; permite filtrar por nivel y limpiar la vista.
- **FR-014**: Todo el texto de la interfaz está en inglés y usa la terminología del glosario de `docs/ux-guide.md`.
- **FR-015**: Cada pantalla define y muestra estados de carga, vacío y error con una acción sugerida (por ejemplo `Press r to rescan`).
- **FR-016**: El arranque y cada cambio de estado importante actualizan la cabecera y los datos visibles sin reiniciar la aplicación.
- **FR-017**: El layout incluye una barra de ayuda contextual en la parte inferior con las teclas relevantes de la pantalla o del diálogo activo.
- **FR-018**: En modo solo lectura se muestra un banner persistente y las teclas de mutación responden con una notificación informativa, sin ejecutar nada. La CLI rechaza el arranque sin root antes de construir el backend o la TUI (ver FR-019 y spec 005 FR-006).
- **FR-019**: Sin UID efectivo 0, `wpa-tui` no inicia la TUI ni el backend interactivo: escribe en `stderr` `wpa-tui requires root privileges to run. Start it with: sudo wpa-tui` y sale con código `4`. `--help`, `--version` y `--export-diagnostics` (solo lectura) siguen disponibles sin root; `--no-tui` también exige root. No se invoca `sudo`, `pkexec`, `doas` ni polkit.
- **FR-019**: Los diálogos modales capturan el foco y las teclas; `Esc` los cierra sin efecto salvo en diálogos de progreso, donde equivale a cancelar.
- **FR-020**: La aplicación se niega a ejecutarse si no hay ningún backend disponible y muestra un error accionable; si hay backend pero no interfaz inalámbrica, arranca mostrando el estado `No wireless interface`.

## Requisitos no funcionales

- **NFR-001**: Primer fotograma en ≤ 500 ms en hardware modesto; el arranque no espera a comandos de red lentos (se muestran estados de carga).
- **NFR-002**: La respuesta a teclas es < 50 ms; ningún comando del sistema se ejecuta en el hilo de la UI.
- **NFR-003**: Consumo típico ≤ 64 MB RSS y CPU en reposo ≈ 0 % (sin timers de refresco cuando la pantalla activa no lo requiere).
- **NFR-004**: Binario estático `CGO_ENABLED=0`; funciona en terminales de 16 colores, 256 colores y truecolor, y en `TERM=linux` y `kmscon`.
- **NFR-005**: Sin telemetría ni peticiones de red propias en esta feature.
- **NFR-006**: Ningún secreto aparece en pantalla, logs ni notificaciones (la presentación de credenciales se define en 003).
- **NFR-007**: Tests unitarios de modelo/teclas/estado y golden files de las vistas principales; cobertura objetivo ≥ 80 % en `internal/app` e `internal/ui`.
- **NFR-008**: La UI no importa `os/exec` ni accede directamente a `/etc`, `/sys` o `/proc`; todo llega por el backend.

## Fuera de alcance

- Operaciones reales de escaneo, conexión, edición o diagnóstico (specs 002–006).
- Localización a otros idiomas distintos del inglés en la UI.
- Soporte de ratón como mecanismo principal o imprescindible.
- Interfaz gráfica, web o modo daemon.
- Personalización de keybindings por el usuario en v1 (se valora en una spec futura).

## Criterios de aceptación

- [ ] `wpa-tui` arranca, muestra cabecera y secciones, y sale limpiamente restaurando el terminal.
- [ ] Todas las secciones y diálogos se manejan solo con teclado y el foco es siempre visible.
- [ ] `?` abre la ayuda contextual en cada pantalla y `Esc` la cierra.
- [ ] Una operación simulada de 10 s mantiene la UI respondiendo, muestra progreso y se cancela con `Esc` sin corromper estado.
- [ ] `NO_COLOR=1`, `--no-color` y `--ascii` producen salida legible sin depender del color.
- [ ] La interfaz funciona a 80×24, 60×18 y 120×40; por debajo de 60×18 muestra aviso.
- [ ] Sin root se rechaza el arranque con mensaje en `stderr` y código `4`, sin iniciar TUI ni backend interactivo; `--export-diagnostics` sigue funcionando.
- [ ] QA manual anotado (terminal, tamaño, `TERM`, resultado).

## Preguntas abiertas y decisiones

- [ ] **Secciones directas**: se adopta la propuesta de `1`–`6` además de `Tab`/`Shift+Tab`; está implementada en `internal/app/keys.go` y `internal/app/update.go`.
- [ ] **Fondo del terminal**: `internal/ui.ResolveTheme` admite `DarkBG` y usa `dark` como fallback, pero no existe todavía una consulta OSC 11 cableada al arranque. La propuesta queda pendiente de integración y QA en terminales reales.

## Estado de implementación (2026-12-30)

Existe una primera implementación del módulo Go, el entrypoint, el modelo raíz y su reducción de mensajes, el coordinador de operaciones, los componentes de UI, las seis pantallas, los temas y el logging redactado, con pruebas unitarias y golden. La spec permanece **En revisión** porque la integración completa debe pasar la suite y QA PTY/terminal; no se han medido los objetivos de rendimiento y la detección OSC 11 está incompleta. Los criterios de aceptación no se marcan como cumplidos por esta revisión documental.
