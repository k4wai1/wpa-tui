# Guía de experiencia de usuario (UX)

Referencia de diseño de la TUI de wpa-tui. **Todo el texto visible de la interfaz está en inglés**; este documento está en español para el equipo.

## 1. Principios de diseño

1. **Claridad antes que densidad**: cada pantalla responde a "¿dónde estoy, qué puedo hacer y qué está pasando?".
2. **Teclado primero**: toda acción se descubre en la barra de ayuda y en `?`; el ratón es opcional.
3. **Sin sorpresas**: las acciones que cambian el estado del sistema muestran confirmación o vista previa; lo destructivo nunca es la opción por defecto.
4. **Transparencia**: el progreso muestra etapas reales y las reparaciones automáticas se ven y se registran.
5. **Errores accionables**: qué pasó, por qué y qué hacer; nunca trazas crudas por defecto.
6. **Accesible**: sin dependencia exclusiva del color; funciona en 16 colores, `NO_COLOR`, modo ASCII y terminales pequeñas.

## 2. Mapa de pantallas

| Sección | Tecla | Propósito | Spec |
| --- | --- | --- | --- |
| **Networks** | `1` | Redes cercanas, radio, escaneo, conectar | 002 |
| **Saved** | `2` | Perfiles guardados: conectar, editar, olvidar, prioridad | 004 |
| **Interface** | `3` | Radio on/off, interfaces, enlace, hostname | 004 |
| **Diagnostics** | `4` | Checks de salud, remediaciones, exportar informe | 006 |
| **Logs** | `5` | Eventos de la app y logs relevantes | 001, 006 |
| **Settings** | `6` | Preferencias de usuario | 007 |

Pantallas y modales superpuestos: ayuda (`?`), confirmación, credenciales, editor de perfil, progreso de conexión, detalle de check, asistente "Why can't I connect?".

## 3. Layout base

Estilo inspirado en las TUI modernas tipo *gophertube* (paleta Slate/Tokyo, sin imágenes ni vistas previas gráficas): barras de acento a la izquierda, pestañas limpias, encabezados de sección con marcador y barra de ayuda fijada a la última fila. Todo sigue siendo texto y funciona con `NO_COLOR`, modo ASCII y 16 colores.

```
  wpa-tui · native · wlp2s0 · Wi-Fi: on
  [CONNECTED] ExampleNetwork · 192.0.2.42 · ▂▄▆█ 78%
  ──────────────────────────────────────────────────────────────────────
  ▌ 1 Networks    2 Saved    3 Interface    4 Diagnostics    5 Logs    6 Settings

  ▌ Networks
  Last scan: 11:42:00 · 4 networks · sort: default

  Network                  Signal Security     Band       State
  ▌ ExampleNetwork          ▁▂▄█   WPA2         2.4 GHz    connected · saved
    Guest                    ▁▂▄_   Open         2.4 GHz    saved

  tab next section · 1-6 sections · Enter Connect · s Sort · ? help
```

- **Cabecera**: backend, interfaz, estado de radio, estado global coloreado (`[CONNECTED]`, `[READ-ONLY]`, etc.), SSID o `Not connected`, IPv4 y señal. A partir de 80×24 incluye una línea de separación inferior; en 60×18 se omite para conservar filas de contenido. No muestra reloj ni `[root]`; el modo solo lectura es un estado interno (la CLI rechaza el arranque sin root).
- **Pestañas**: la activa usa `▌ <n> <Sección>` en negrita con el color de acento; las inactivas van atenuadas. El marcador cambia aunque no haya color (en ASCII usa `>`).
- **Contenido**: cada sección muestra un encabezado `▌ Título`; las listas usan el marcador `▌` (o `>` en ASCII) más texto en negrita para la fila seleccionada, nunca solo color. Los encabezados de tabla van subrayados y con color secundario. Los formularios marcan el campo enfocado con `▌` en la etiqueta y en la línea de entrada.
- **Barra de ayuda contextual**: se fija a la última fila con una fila en blanco encima; teclas en color de acento y descripciones atenuadas, truncando por entradas completas.
- **Toasts**: se apilan sobre la barra de ayuda, con estilo por severidad; los errores permanecen hasta descartarlos.
- **Modales y confirmaciones**: caja con borde redondeado y título en color de acento; la opción segura sigue siendo la preseleccionada y se marca con `>`/estilo, conservando el texto `[ Acción ]`. En terminales de 60×18 el modal tiene prioridad y la barra de ayuda se omite si no cabe.

### 3.1 Estados globales

| Estado | Indicador en cabecera | Comportamiento |
| --- | --- | --- |
| `idle` | Sin spinner | Navegación normal |
| `scanning` | `Scanning…` | Lista previa visible; se puede cancelar |
| `connecting` | `Connecting to <SSID>…` | Progreso; resto de mutaciones bloqueadas |
| `connected` | `Connected: <SSID> · <IP> · señal` | Acciones de desconexión disponibles |
| `disconnected` | `Not connected` | Acciones de conexión disponibles |
| `no-internet` / `no-dns` / `no-gateway` | Aviso junto a `Connected` | Enlace a Diagnostics |
| `captive-portal` | `Captive portal` | Aviso con URL del portal |
| `read-only` | Solo interno (tests/backends inyectados): banner `Read-only mode — run with sudo to make changes`. La CLI rechaza el arranque sin root con mensaje en `stderr` y código `4` | Sin root la TUI no arranca |

## 4. Keybindings

### 4.1 Globales

| Tecla | Acción |
| --- | --- |
| `↑`/`↓` o `k`/`j` | Mover selección / foco |
| `←`/`→` o `h`/`l` | Cambiar panel o valor en formularios |
| `Tab` / `Shift+Tab` | Siguiente / anterior panel o campo |
| `Enter` | Seleccionar, confirmar campo o activar acción |
| `Esc` | Volver, cerrar modal, limpiar filtro, cancelar operación |
| `1`–`6` | Ir a Networks, Saved, Interface, Diagnostics, Logs, Settings |
| `/` | Filtrar en pantallas que lo admiten |
| `r` | Refrescar / repetir la acción de lectura de la pantalla |
| `?` | Ayuda contextual |
| `q` | Salir (si hay operación en curso, pide confirmación) |
| `Ctrl+C` | Cancelar operación en curso o salir si no hay ninguna |

### 4.2 Por pantalla

| Pantalla | Tecla | Acción |
| --- | --- | --- |
| Networks | `Enter` | Conectar a la red seleccionada o abrir menú de acciones |
| Networks | `s` | Ciclar orden (señal, nombre, seguridad) |
| Networks | `i` | Cambiar interfaz inalámbrica (si hay varias) |
| Networks | `h` | Conectar a red oculta (`Connect to hidden network…`) |
| Networks | `d` | Desconectar la red activa (con confirmación) |
| Networks | `w` | Asistente "Why can't I connect?" sobre la red seleccionada |
| Saved | `Enter` | Conectar al perfil |
| Saved | `e` | Editar perfil |
| Saved | `d` | Olvidar perfil (con confirmación) |
| Saved | `a` | Alternar autoconnect |
| Saved | `K`/`J` | Subir/bajar prioridad |
| Interface | `w` | Encender/apagar Wi-Fi (confirmación) |
| Interface | `u`/`d` | Levantar/bajar enlace (confirmación si hay conexión) |
| Interface | `e` | Editar hostname |
| Interface | `i` | Seleccionar interfaz activa |
| Diagnostics | `r` | Repetir todos los checks |
| Diagnostics | `Enter` | Ver detalle del check / ejecutar remediación |
| Diagnostics | `x` | Exportar informe (cableado en `main`; pendiente de QA) |
| Diagnostics | `w` | Abrir el asistente de conexión |
| Logs | `f` | Activar/desactivar seguimiento |
| Logs | `l` | Ciclar nivel mínimo (`debug`/`info`/`warn`/`error`) |
| Logs | `c` | Limpiar la vista |
| Logs | `/` | Filtrar eventos por texto |
| Settings | `Enter`/`Space` | Cambiar valor / abrir editor |
| Settings | `R` | Restaurar valores por defecto (confirmación) |

> Los atajos se revisan contra la implementación actual. En el asistente de conexión, `Ctrl+A` abre **Advanced settings** y `Ctrl+R` muestra/oculta los campos secretos; `Tab` navega por los campos. La detección OSC 11, la acción `Connect` del asistente y la edición de BSSID siguen pendientes. Los mockups de este documento son referencias de diseño, no salida garantizada de la TUI actual.

### 4.3 Diálogos modales

- **Confirmación**: título, consecuencia explícita, dos opciones (`Cancel` preseleccionado y la acción); `Esc` cancela; `Tab`/flechas mueven el foco; `Enter` solo actúa sobre la opción enfocada. El componente compartido es `internal/ui.ConfirmDialog`; la confirmación de remediaciones disruptivas/destructivas del pipeline y la oferta de restauración lo usan ambos.
- **Restauración de operación pendiente (al arrancar)**: modal `Restore interrupted operation?` con:
  - Resumen visible: operación, fecha/hora UTC de inicio, severidad (`disruptive` si se restaura un snapshot; `safe` si es la remediación `E006/1` sin snapshot), archivos afectados como rutas legibles (nunca contenido ni secretos) y acción propuesta.
  - Acciones: **Decline** (foco por defecto; no muta nada, conserva `pending-op.json` y el snapshot y la oferta se repite en el siguiente arranque), **Restore** (confirmación explícita; aplica el snapshot o la remediación segura y limpia el pendiente) y **Details** / **Hide details** (explicación ampliada).
  - Teclado: `Tab`/flechas mueven el foco; `Enter` activa la opción enfocada; `Esc` equivale a Decline; `?` abre la ayuda contextual y al cerrarla (`Esc`/`Enter`) vuelve a la oferta sin resolverla.
  - Accesibilidad: sin dependencia del color (el foco se marca con `>` y el texto indica severidad y acción); a 80×24 se muestra completo; a 60×18 el cuerpo se ajusta con wrap y la barra de ayuda se mantiene. Mientras haya una oferta pendiente (visible o rechazada) o un manifiesto inválido (`WPA-TUI-E019`), intentar conectar muestra `Pending operation unresolved` y no inicia el pipeline.
- **Credenciales**: campos ocultos con `Ctrl+R` para revelar/ocultar; validación al confirmar; `Tab` entre campos; `Ctrl+A` abre Advanced settings; `Enter` confirma si es válido; `Esc` cancela el flujo. El reintento automático mediante `CredentialRetry` no está cableado en `startConnect`, aunque el pipeline y la pantalla tienen lógica de reintento.
- **Progreso**: lista de etapas con estado, spinner, tiempo transcurrido, reparaciones; `Esc`/`Ctrl+C` solicita cancelar (confirmación si ya se ha mutado configuración).
- **Diff/vista previa**: muestra cambios en archivos del sistema antes de aplicar; `Enter` aplica, `Esc` cancela.

## 5. Terminología (glosario inglés)

| Término UI | Significado |
| --- | --- |
| `Backend` | Implementación del sistema que usa wpa-tui (p. ej. `native`) |
| `Interface` | Interfaz inalámbrica del sistema (p. ej. `wlp2s0`) |
| `Radio` | Estado del adaptador Wi-Fi (`Wi-Fi: on/off/blocked`) |
| `Soft-blocked` / `Hard-blocked` | Bloqueo por software (`rfkill`) o por interruptor/BIOS |
| `Network` | Red Wi-Fi detectada (SSID) |
| `Saved network` / `Profile` | Red guardada con su configuración |
| `Out of range` | Perfil guardado que no aparece en el último escaneo |
| `Connect` / `Disconnect` | Iniciar o terminar la conexión activa |
| `Forget` | Eliminar un perfil guardado |
| `Autoconnect` | Intentar conectar automáticamente cuando esté disponible |
| `Priority` | Orden de preferencia entre perfiles (mayor = antes) |
| `Advanced settings` | IPv4/IPv6/DNS/rutas/MTU/MAC en el flujo de conexión |
| `Stage` | Etapa del pipeline de conexión |
| `Auto-repair` | Remediación automática de un fallo conocido |
| `Read-only mode` | Estado interno sin root en tests; en la CLI sin root se rechaza el arranque |
| `Captive portal` | Red que requiere autenticación en una página web |

## 6. Tono y estilo de los mensajes

- Frases cortas, en inglés, en presente e imperativo para acciones: `Press r to rescan`, `Run with sudo to make changes`.
- Los errores incluyen código, título, causa y acción:
  `[WPA-TUI-E009] DHCP timeout — The network did not assign an address. Try again or check the router.`
- No usar jerga innecesaria (`supplicant`, `4-way handshake`) en el mensaje principal; si es útil, va en el detalle técnico/Logs.
- No usar signos de exclamación, mayúsculas gritadas ni emojis; iconos ASCII o Unicode sobrios (`[ok]`, `[!]`, `[x]`, `?`).

## 7. Señalización visual y accesibilidad

- **Estados**: icono/texto + color; nunca solo color.
  - `pass`: `[ok]` verde (o sin color en `NO_COLOR`)
  - `warn`: `[!]` amarillo
  - `fail`: `[x]` rojo
  - `skip`: `[-]` gris
  - `running`: spinner + texto
- **Foco**: siempre visible (borde, fondo invertido o marcador `>`), independiente del color.
- **Contraste**: paletas dark y light con contraste suficiente en terminales de 16 colores. `ResolveTheme` admite `DarkBG` y fallback a `dark`, pero la detección OSC 11 no está cableada al arranque en la implementación revisada; no debe afirmarse que `auto` detecta el fondo todavía.
- **Movimiento**: sin animaciones decorativas; spinner sobrio; respetar `--ascii` y `NO_COLOR`.
- **Tamaños**: óptimo ≥ 80×24; funcional hasta 60×18; por debajo, aviso `Terminal too small (minimum 60×18)`.
- **Lectura lineal**: orden de tabulación coherente con el orden visual; los modales capturan el foco.

## 8. Mockups de referencia

### 8.1 Networks (conectado, con radio on)

```
 Net        Signal  Security     Band      State
 ExampleNetwork       ▂▄▆█    WPA2         2.4 GHz   connected · saved
 Office-5G  ▂▄▆_    WPA3         5 GHz
 Guest      ▂▄__    Open         2.4 GHz   saved
 Cafe       ▂___    WPA2/WPA3    5 GHz
 (hidden)   ▂▄__    WPA2         2.4 GHz   out of range
```

### 8.2 Progreso de conexión

```
 Connecting to "ExampleNetwork"
 ─────────────────────────────────────────────────────────────
 [ok]      Preflight        root · wlp2s0 · radio on · service running
 [ok]      Prepare          interface up
 [repaired] Prepare         started wpa_supplicant (auto-repair 1/1)
 [ok]      Authenticate     associated (WPA2-PSK)
 [ok]      Address          DHCP 192.0.2.42/24 via 192.0.2.1
 [ok]      Resolve/Routes   gateway and DNS ready
 [..]      Verify           checking internet access…
 ─────────────────────────────────────────────────────────────
 Elapsed 4.2s · Esc cancel
```

### 8.3 Error accionable

```
 [WPA-TUI-E009] DHCP timeout
 The network did not assign an IP address after 3 attempts.
 Tried: restart dhcpcd, renew lease, release and renew.
 Press Enter to open Diagnostics · L to view Logs · Esc to close
```

### 8.4 Confirmación

```
 ┌ Forget "ExampleNetwork"? ─────────────────────────────┐
 │ This removes the saved profile and its       │
 │ credentials. You can reconnect by entering   │
 │ the password again.                          │
 │                                              │
 │        [ Cancel ]    ( Forget network )      │
 └──────────────────────────────────────────────┘
```

## 9. Estados vacíos y de error

| Pantalla | Vacío | Error |
| --- | --- | --- |
| Networks | `No networks found` · `Press r to rescan` | Último error + `Press r to retry` + `Open Diagnostics` |
| Saved | `No saved networks` · `Connect to a network to save it` | `Could not read configuration` + `Open Diagnostics` |
| Diagnostics | — | Check fallido con detalle y acción |
| Logs | `No events yet` | — |
| Settings | — | Error de validación junto al campo |

## 10. Estado de implementación y QA

La guía describe tanto la experiencia objetivo como la implementación en integración. En la revisión actual existen las seis secciones, refresco automático pausable, formularios avanzados y exportación TUI cableada, pero no se declara cumplida la spec completa: OSC 11 no está conectado al arranque, BSSID no es editable, el asistente no inicia `Connect`, faltan checks/logs del sistema y la restauración de snapshot no se ofrece al arrancar. No se ha ejecutado QA PTY/terminal ni QA manual aislado; **No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.**

## 11. Referencias

- `specs/001-core-tui/spec.md` — requisitos de shell, navegación y accesibilidad.
- `docs/nmtui-parity.md` — qué acciones debe cubrir la UI para igualar a nmtui.
- `docs/error-catalog.md` — mensajes de error y acciones.
