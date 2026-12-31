# Spec: Descubrimiento y escaneo de redes Wi-Fi

- **Feature ID**: 002-wifi-scanning
- **Estado**: En revisión
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0
- **Depende de**: 001-core-tui, 005-system-orchestration (contrato de backend)

## Resumen / Contexto

Para elegir una red el usuario necesita ver las redes cercanas con información suficiente (nombre, seguridad, señal, banda, si ya está guardada o conectada) y que la lista se mantenga actualizada sin bloquear la interfaz. En Void Linux el escaneo se obtiene con `iw dev <iface> scan` (requiere privilegios) o con `wpa_cli scan`/`scan_results` cuando el control interface de `wpa_supplicant` está disponible; las redes ocultas y las guardadas fuera de rango también deben ser gestionables.

Esta feature define la pantalla **Networks** y el contrato de escaneo del backend, incluida la gestión del estado de la radio (`rfkill`), la selección de interfaz y el refresco en vivo.

## Objetivo

Descubrir y presentar las redes Wi-Fi disponibles de forma precisa, comprensible y actualizada, permitiendo seleccionar cualquier red (incluidas ocultas y guardadas fuera de rango) como punto de partida del flujo de conexión.

## Historias de usuario

- **US-01** — Como usuario, quiero abrir Networks y ver las redes cercanas ordenadas de forma útil.
  - Dado que hay redes visibles y la radio está encendida, cuando entro en Networks, entonces veo una lista con SSID, seguridad, señal, banda y marcas de guardada/conectada.
- **US-02** — Como usuario, quiero que la lista se actualice sin perder el contexto.
  - Dado que estoy en Networks, cuando pasa el intervalo de refresco o pulso `r`, entonces se lanza un escaneo en segundo plano, se conserva la lista anterior con un indicador y se sustituye al terminar.
- **US-03** — Como usuario, quiero distinguir una red abierta de una protegida y saber si ya la tengo guardada.
  - Dado una red con seguridad WPA2 y un perfil guardado para ese SSID, cuando la veo en la lista, entonces muestra `WPA2`, el icono de señal y la marca `saved`; si estoy conectado a ella muestra `connected`.
- **US-04** — Como usuario, quiero conectarme a una red oculta que no aparece en la lista.
  - Dado el menú de Networks, cuando elijo `Connect to hidden network…`, entonces se abre el flujo de conexión pidiendo el SSID (y seguridad/credenciales según 003).
- **US-05** — Como usuario, quiero saber por qué no aparece ninguna red.
  - Dado que la radio está bloqueada por software, cuando entro en Networks, entonces veo un banner que explica el bloqueo y ofrece la acción para desbloquearla (con confirmación); si está bloqueada por hardware, explica que debe activarse físicamente.
- **US-06** — Como usuario con varias interfaces Wi-Fi, quiero elegir cuál escanear.
  - Dado que hay más de una interfaz inalámbrica, cuando pulso la tecla de interfaz, entonces puedo cambiar la interfaz activa y la lista se actualiza para ella.
- **US-07** — Como usuario sin root, quiero un mensaje claro de que la aplicación requiere privilegios.
  - Dado que ejecuto sin privilegios y el escaneo falla por permisos, cuando se intenta, entonces veo una explicación clara y no un error crudo.
- **US-08** — Como usuario, quiero filtrar la lista cuando hay muchas redes.
  - Dado una lista larga, cuando pulso `/` y escribo, entonces la lista se filtra por SSID y puedo limpiar el filtro con `Esc`.

## Requisitos funcionales

- **FR-001**: La pantalla **Networks** lista las redes detectadas con: SSID (o `(hidden)` si está vacío), seguridad normalizada (`Open`, `WEP`, `WPA`, `WPA2`, `WPA3`, `WPA2/WPA3`, `Enterprise`), señal en dBm y como porcentaje/barras, banda (`2.4 GHz`, `5 GHz`, `6 GHz`), canal, marca `saved` si existe perfil y marca `connected` si es la red activa. La clasificación solo asigna `WEP` si hay `Privacy` sin ningún IE WPA/RSN; un bloque con `RSN` (aunque falte `Authentication suites`) es `WPA2`, y `WPA` sin RSN es `WPA`.
- **FR-002**: Las redes se agrupan por SSID mostrando la BSSID con mejor señal; la vista de detalle de una red permite ver todas las BSSID/bandas detectadas para ese SSID.
- **FR-003**: El orden por defecto es: red conectada primero, luego redes guardadas, luego por señal descendente; `s` cicla el criterio de orden (señal, nombre, seguridad) y la elección se recuerda durante la sesión.
- **FR-004**: El escaneo se obtiene a través del backend (nativo: `iw dev <iface> scan` como fuente principal y `wpa_cli scan_results` como alternativa si el control interface está disponible); la UI no invoca comandos.
- **FR-005**: Los perfiles guardados que no aparecen en el escaneo se muestran igualmente en la lista marcados como `out of range`, siempre que la radio esté encendida y la interfaz activa.
- **FR-006**: El escaneo nunca bloquea la UI: se muestra la lista previa con un indicador de escaneo; si el escaneo falla se conserva la última lista válida y se notifica el error con acción sugerida.
- **FR-007**: Existe refresco automático mientras la pantalla Networks está enfocada y la radio encendida, con intervalo configurable (por defecto 10 s, rango 5–60 s); el refresco se pausa durante una conexión o diálogo modal y se reanuda al volver.
- **FR-008**: `r` fuerza un escaneo manual; `/` activa un filtro incremental por SSID; `Esc` limpia el filtro antes de salir de la pantalla.
- **FR-009**: La pantalla muestra el estado de la radio (`on`, `off`, `soft-blocked`, `hard-blocked`); si está apagada o bloqueada por software ofrece activarla/desbloquearla mediante acción confirmada; si está bloqueada por hardware lo explica sin ofrecer una acción inútil.
- **FR-010**: Si hay varias interfaces inalámbricas, la cabecera o la propia pantalla permiten elegir la interfaz activa; el cambio se refleja en la cabecera global y reinicia el escaneo de esa interfaz.
- **FR-011**: Si no hay interfaces inalámbricas, la pantalla muestra el estado vacío `No wireless interface detected` con una explicación y acceso a Diagnostics.
- **FR-012**: Si la lista está vacía tras un escaneo correcto, se muestra `No networks found` con la acción `Press r to rescan`.
- **FR-013**: `Connect to hidden network…` está siempre disponible en Networks y abre el flujo de conexión de 003 con el SSID editable.
- **FR-014**: Las entradas con SSID vacío, caracteres de control, ANSI o Unicode no imprimibles se sanean para mostrarse de forma segura en el terminal (sin secuencias de escape ejecutables).
- **FR-015**: La selección de una red abre la acción de conexión de 003 (o un menú con `Connect`, `View details`, `Forget` si está guardada); no se inicia ninguna conexión sin confirmación del usuario en el paso correspondiente.
- **FR-016**: La pantalla muestra la hora del último escaneo correcto y el número de redes encontradas.
- **FR-017**: El escaneo respeta un timeout configurable (por defecto 10 s) y se puede cancelar desde la UI sin dejar procesos huérfanos.

## Requisitos no funcionales

- **NFR-001**: Un escaneo típico completa en ≤ 5 s y nunca supera el timeout configurado.
- **NFR-002**: El intervalo de refresco mínimo es 5 s para no saturar el adaptador ni lanzar procesos en exceso.
- **NFR-003**: Los parsers de `iw` y `wpa_cli` son independientes del locale (`LC_ALL=C`) y se prueban con fixtures reales saneados.
- **NFR-004**: La memoria de la lista está acotada (máximo 200 redes tras agrupar); redes adicionales se descartan con un aviso.
- **NFR-005**: La señal se muestra con un mapeo documentado y estable dBm → porcentaje/barras; nunca se inventan valores si el dato falta.
- **NFR-006**: El escaneo no cambia el estado de la conexión activa ni interrumpe una conexión en curso.
- **NFR-007**: Sin root la TUI no arranca (spec 001 FR-019); el escaneo requiere root o `CAP_NET_ADMIN` y no se ofrece como modo de solo lectura desde la CLI. El estado interno `read-only` de las pantallas sigue cubierto por tests.

## Fuera de alcance

- WPS, modo monitor, captura de paquetes, análisis de canales/ruido o roaming.
- Detalles de 802.1X más allá de la etiqueta `Enterprise` (los campos se editan en 004 y se usan en 003).
- Escaneo en segundo plano cuando la aplicación no está en la pantalla Networks (no hay daemon).
- Ordenación personalizable persistente más allá de la sesión.

## Criterios de aceptación

- [ ] La lista muestra SSID, seguridad, señal, banda, `saved` y `connected` correctamente con fixtures de `iw` y `wpa_cli`.
- [ ] El refresco automático y manual no bloquea la UI ni pierde la lista previa si falla.
- [ ] Radio bloqueada por software/hardware y ausencia de interfaz muestran los estados y acciones definidos.
- [ ] Red oculta accesible desde `Connect to hidden network…`.
- [ ] SSIDs con espacios, emojis, caracteres de control o intentos de escape ANSI se muestran de forma segura.
- [ ] Cambio de interfaz y filtro funcionan solo con teclado.
- [ ] QA manual anotado con al menos 2 redes reales (2.4 GHz y 5 GHz) y una oculta.

## Preguntas abiertas y decisiones

- [ ] **BSSID concreta**: el modelo `Profile` y el backend nativo ya admiten `BSSID`, pero la vista de detalle y el editor no permiten seleccionarla. La propuesta sigue abierta hasta completar esa integración.
- [ ] **Fallback de escaneo**: se adopta `iw` como fuente principal y `wpa_cli scan`/`scan_results` como alternativa, visible en Diagnostics cuando falta una herramienta. Limitación conocida: `Interfaces` todavía ejecuta `iw dev`, por lo que el fallback no hace que el flujo completo funcione sin `iw`; debe corregirse antes de dar la spec por implementada.

## Estado de implementación (2026-12-30)

Están implementados los modelos, agrupación/orden/filtro y saneado, parsers de `iw`/`wpa_cli`/`rfkill`, escaneo nativo con fallback, radio, backend fake, la pantalla Networks y el refresco automático pausable, con archivos de pruebas unitarias, de pantalla, native y fake. Permanece **En revisión**: `Interfaces` todavía ejecuta `iw dev`, por lo que el flujo completo no funciona sin `iw` aunque `Scan` tenga fallback; la BSSID no se puede fijar desde la UI y la suite final y el QA con hardware real están pendientes de validación del coordinador.
