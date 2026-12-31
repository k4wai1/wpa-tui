# Spec: Flujo de conexión orquestado y verificado

- **Feature ID**: 003-connection-flow
- **Estado**: En revisión
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0
- **Depende de**: 001-core-tui, 002-wifi-scanning, 004-network-management (perfiles), 005-system-orchestration, 006-diagnostics-recovery (remediación)

## Resumen / Contexto

Conectar a una red Wi-Fi en Void Linux no es un solo comando: hay que comprobar la radio, levantar la interfaz, asegurar `wpa_supplicant`, escribir la configuración de red, autenticar, obtener dirección con `dhcpcd` (o aplicar configuración estática), resolver DNS y verificar que hay conectividad real. Cada paso puede fallar por motivos distintos (radio bloqueada, servicio parado, contraseña incorrecta, DHCP sin respuesta, DNS roto, portal cautivo) y el usuario suele quedarse con un mensaje críptico a medias.

Esta feature define el flujo guiado de conexión que lo gestiona **todo**, muestra cada etapa con transparencia, reintenta y repara automáticamente lo que sabe reparar, pide credenciales cuando hace falta, verifica la conectividad y deja el sistema en un estado limpio si algo falla o se cancela.

## Objetivo

Conectar (y desconectar) de forma fiable y comprensible a cualquier red Wi-Fi soportada mediante un pipeline de etapas observable, con validación de credenciales, persistencia de perfil, verificación de conectividad, remediación automática de fallos conocidos y rollback garantizado.

## Historias de usuario

- **US-01** — Como usuario, quiero conectar a una red abierta sin que se me pida nada más que confirmar.
  - Dado una red `Open` seleccionada en Networks, cuando elijo `Connect`, entonces veo el progreso por etapas y al terminar `Connected` con IP y verificación de internet.
- **US-02** — Como usuario, quiero introducir la contraseña de forma segura y ver si la he escrito bien.
  - Dado una red WPA2, cuando elijo `Connect`, entonces se pide la contraseña oculta con opción de mostrarla, y si es incorrecta se me vuelve a pedir sin abandonar el flujo.
- **US-03** — Como usuario, quiero conectar a redes WPA3 y WPA2/WPA3 sin configurar nada a mano.
  - Dado una red WPA3-SAE o WPA2/WPA3, cuando introduzco la contraseña correcta, entonces se genera la configuración adecuada (`key_mgmt SAE` o `WPA-PSK SAE`) y se conecta.
- **US-04** — Como usuario, quiero que la aplicación arregle sola lo que pueda cuando un paso falla.
  - Dado que `wpa_supplicant` no está corriendo, cuando inicio una conexión, entonces la aplicación lo arranca, lo registra en el progreso y continúa sin que yo haga nada.
- **US-05** — Como usuario, quiero saber exactamente en qué paso falló y qué puedo hacer.
  - Dado que el DHCP no responde tras los reintentos, cuando la conexión falla, entonces veo la etapa `Address` marcada como fallida, la causa, las reparaciones intentadas, la acción sugerida y un acceso a Diagnostics.
- **US-06** — Como usuario, quiero cancelar una conexión a medias sin dejar el sistema peor.
  - Dado una conexión en curso, cuando pulso `Esc`/`Ctrl+C` y confirmo, entonces se revierte la configuración y el estado de conexión previo.
- **US-07** — Como usuario, quiero conectar a una red guardada con una sola acción.
  - Dado un perfil guardado con credenciales válidas, cuando elijo `Connect` desde Saved o Networks, entonces se conecta sin volver a pedir la contraseña.
- **US-08** — Como usuario, quiero saber si hay internet real o solo conexión al router.
  - Dado que la asociación y el DHCP funcionan, cuando termina la verificación, entonces veo `Connected` si hay internet, o un aviso claro `No internet access` / `Captive portal detected` con su explicación.
- **US-09** — Como usuario, quiero desconectarme de forma limpia.
  - Dado que estoy conectado, cuando elijo `Disconnect` y confirmo, entonces se desautentica, se libera el DHCP y la interfaz queda sin conexión, conservando el perfil guardado.
- **US-10** — Como usuario, quiero configurar IP estática, DNS o IPv6 en el momento de conectar si lo necesito.
  - Dado el flujo de conexión, cuando elijo `Advanced settings` antes de conectar, entonces puedo configurar IPv4/IPv6/DNS/rutas y esos valores se guardan en el perfil y se aplican.
- **US-11** — Como usuario, quiero conectar a una red oculta introduciendo su SSID.
  - Dado `Connect to hidden network…`, cuando introduzco SSID, seguridad y credenciales, entonces el flujo se ejecuta igual que con una red visible.

## Requisitos funcionales

- **FR-001**: Antes de conectar se ejecuta un **preflight** que comprueba: privilegios (root), backend disponible, interfaz inalámbrica presente y seleccionada, estado de `rfkill`, driver/firmware cargados, estado del servicio `wpa_supplicant`, disponibilidad del control interface y posible gestor de red en conflicto (NetworkManager/iwd/ConnMan activos). Los resultados se muestran en la etapa `Preflight`.
- **FR-002**: El pipeline de conexión tiene etapas explícitas y ordenadas: **Preflight → Prepare → Authenticate → Address → Resolve/Routes → Verify → Done**. Cada etapa tiene estado (`pending`, `running`, `ok`, `warn`, `failed`, `skipped`, `repaired`), mensaje y detalle técnico opcional.
- **FR-003**: **Prepare** desbloquea la radio por software si es necesario (según política de auto-reparación), levanta la interfaz (`ip link set <iface> up`), arranca `wpa_supplicant` si no está activo y espera a que el control interface esté listo.
- **FR-004**: **Authenticate** valida las credenciales según el tipo de seguridad antes de escribir nada y luego aplica la configuración: añade/actualiza el bloque de red en `wpa_supplicant.conf` (o lo hace mediante el backend) y solicita la asociación; espera al estado `COMPLETED` con timeout y reintentos.
- **FR-005**: Seguridades soportadas: `Open`, `WEP` (clave de 40/104 bits en hex o ASCII), `WPA/WPA2-PSK` (frase de 8–63 caracteres o PSK de 64 hex; se prefiere hash PSK con `wpa_passphrase` cuando aplica), `WPA3-SAE`, `WPA2/WPA3` mixta y `Enterprise` 802.1X (PEAP, TTLS y TLS con identidad, contraseña o rutas de certificados). La matriz exacta y sus campos se documentan en `docs/backends.md`.
- **FR-006**: La entrada de contraseña es oculta por defecto, con tecla para mostrar/ocultar temporalmente, validación en vivo del formato y mensajes en inglés; nunca se muestra en logs, progreso, diagnósticos ni historial.
- **FR-007**: Si la autenticación falla por credenciales (estado `4WAY_HANDSHAKE`/`AUTHENTICATION`/reason code de clave incorrecta), se ofrece volver a introducir la contraseña sin salir del flujo, con un máximo de 3 intentos manuales antes de cancelar y revertir.
- **FR-008**: Si el perfil no existe, se guarda por defecto al conectar con `autoconnect` activado y prioridad por defecto; si el usuario lo desactiva en el paso de credenciales, no se guarda. Un perfil existente para el mismo SSID se actualiza conservando su configuración avanzada salvo que el usuario la cambie en `Advanced settings`.
- **FR-009**: **Advanced settings** dentro del flujo permite configurar IPv4 (DHCP/manual/disabled, dirección, prefijo, gateway, DNS, dominios de búsqueda, rutas), IPv6 (auto/manual/link-local/disabled) y MTU antes de conectar, con la misma validación que el editor de perfiles de 004.
- **FR-010**: **Address** aplica DHCP con `dhcpcd` (reintentos con backoff y timeout configurable) o la configuración estática del perfil; si DHCP falla se reintenta según la escalera de remediación (reiniciar `dhcpcd`, renovar concesión, liberar y renovar) antes de fallar. Si la interfaz ya tiene dirección al configurar (por ejemplo al cambiar de SSID), se libera la concesión anterior con `dhcpcd -k <iface>` (best effort) y se ejecuta siempre `dhcpcd -n <iface>` aunque el bloque gestionado de `dhcpcd.conf` no haya cambiado, para evitar IP/ruta/DNS obsoletos.
- **FR-011**: **Resolve/Routes** comprueba que existe ruta por defecto y servidores DNS efectivos (DHCP o estáticos); espera hasta `min(2 s, DHCPTimeout)` a que aparezca la ruta por defecto tras el DHCP antes de reportar `WPA-TUI-E010`; si no hay DNS, intenta aplicar los del perfil o los de `dhcpcd` y avisa si persiste. Las remediaciones usan la interfaz activa del socket de control de `wpa_supplicant` como objetivo.
- **FR-012**: **Verify** comprueba, en este orden: alcance del gateway (ARP/ICMP), resolución DNS de un nombre configurable y una petición HTTP(S) a una URL configurable; clasifica el resultado como `Connected`, `No internet access`, `No DNS`, `No gateway` o `Captive portal detected`. Si la verificación de internet está desactivada en ajustes, las dos últimas pruebas se omiten y se indica.
- **FR-013**: La detección de portal cautivo se basa en la respuesta HTTP a la URL de verificación (redirección o contenido inesperado) y, si se detecta, se muestra un aviso con la URL del portal y la sugerencia de abrirla en el navegador.
- **FR-014**: La vista de progreso muestra todas las etapas con su estado en tiempo real, la etapa actual destacada, el tiempo transcurrido, el registro de reparaciones automáticas y la tecla para cancelar; es desplazable si no cabe en pantalla.
- **FR-015**: Cada etapa tiene timeout configurable con valores por defecto: preflight 5 s, prepare 10 s, authenticate 20 s, address 15 s por intento (máximo 3), resolve/routes 5 s, verify 5 s por prueba.
- **FR-016**: Ante un fallo en una etapa, se aplica la escalera de remediación documentada en `docs/error-catalog.md` (spec 006) respetando la política de auto-reparación: las reparaciones seguras se aplican automáticamente y las disruptivas/destructivas requieren confirmación; cada intento se registra y se refleja en la UI.
- **FR-017**: Cancelar la conexión (o un fallo no recuperable) ejecuta un rollback: restaura la configuración previa de `wpa_supplicant`/`dhcpcd` (desde backup atómico), detiene lo que se haya arrancado solo para esta operación y restaura la conexión previa si la había. Si el proceso muere antes de completar el rollback, el siguiente arranque no restaura en silencio: ofrece el snapshot pendiente con confirmación explícita (spec 006 FR-012) y conserva el estado si el usuario rechaza. Al completar una conexión con éxito el pipeline invoca `CompletePending` (contrato `Backend`, spec 005 FR-020); si falla, se revierte.
- **FR-018**: Conectar a otra red estando conectado primero desconecta limpiamente la actual solo después de que las credenciales de la nueva sean válidas y la asociación esté a punto de intentarse; si se cancela antes, la conexión actual no se toca.
- **FR-019**: **Disconnect** desautentica (`wpa_cli disconnect` o equivalente), libera el DHCP de la interfaz, baja el enlace si el perfil lo indica y verifica que no queda conexión; pide confirmación y conserva el perfil guardado.
- **FR-020**: Conectar a un perfil guardado no vuelve a pedir contraseña salvo que falle la autenticación; si el perfil está marcado `out of range`, se informa antes de intentar.
- **FR-021**: Al arrancar la aplicación se detecta el estado real (conectado, interfaz activa, perfil en uso) y se refleja en la cabecera y en las pantallas sin lanzar una conexión.
- **FR-022**: Solo puede haber una operación de conexión/desconexión en curso; las acciones en conflicto se deshabilitan mientras dura.
- **FR-023**: Todos los mensajes de error del flujo usan el catálogo `WPA-TUI-Exxx` con causa y acción sugerida; el detalle técnico solo se muestra con `--debug` o en Diagnostics.
- **FR-024**: El resultado final de la conexión (etapas, tiempos, reparaciones, verificación) queda disponible en la pantalla Logs y en Diagnostics para su consulta posterior.
- **FR-025**: Si el usuario no tiene privilegios, la CLI rechaza el arranque antes de iniciar la TUI con `wpa-tui requires root privileges to run. Start it with: sudo wpa-tui` y código `4` (spec 001 FR-019); el flujo de conexión no se inicia y no se ejecuta ninguna mutación. El bloqueo interno de `startConnect` en modo solo lectura se conserva para tests y backends inyectados.

## Requisitos no funcionales

- **NFR-001**: Una conexión típica correcta termina en ≤ 15 s; el peor caso acotado por los timeouts suma ≤ 90 s y siempre es cancelable.
- **NFR-002**: Ningún secreto (contraseña, PSK, clave WEP, contraseña 802.1X) aparece en logs, UI persistida, diagnósticos, argv de procesos ni mensajes de error.
- **NFR-003**: Las escrituras de configuración son atómicas con backup y permisos `0600`; un fallo a mitad de escritura no deja el archivo corrupto.
- **NFR-004**: El rollback deja el sistema en el estado previo verificable (misma conexión activa o ninguna, misma configuración).
- **NFR-005**: La UI permanece receptiva durante todo el flujo; el progreso se actualiza al menos en cada cambio de etapa o subestado.
- **NFR-006**: Los tests usan backend falso y runner de comandos falso; no tocan red ni archivos del sistema reales.
- **NFR-007**: El flujo funciona igual en `runit` (objetivo principal) y en `systemd`/`OpenRC` a través de la abstracción de servicios de 005.

## Fuera de alcance

- VPN, modo AP/hotspot, Wi-Fi Direct/P2P, WPS, roaming automático entre BSSID.
- Compartir contraseña por QR o importar desde otros gestores.
- Configuración de proxy del sistema.
- Conexión a Ethernet (nmtui lo soporta; wpa-tui se centra en Wi-Fi en v1; se valora en spec futura).
- Interfaz no interactiva por línea de comandos para conectar (futura spec de CLI si se pide).

## Criterios de aceptación

- [ ] Conectar a red abierta, WPA2, WPA3 y WPA2/WPA3 con backend falso recorre todas las etapas y termina en `Connected`.
- [ ] Contraseña incorrecta vuelve a pedirla sin salir del flujo y sin dejar configuración parcial.
- [ ] Fallo simulado en cada etapa produce el error y la remediación esperados según `docs/error-catalog.md`.
- [ ] Cancelar en cualquier etapa restaura el estado previo (test de rollback).
- [ ] La verificación distingue `Connected`, `No internet access`, `No DNS`, `No gateway` y `Captive portal detected`.
- [ ] Ningún test ni log contiene secretos en claro.
- [ ] QA manual real: conectar a red WPA2, a red WPA3 (si hay AP), a red abierta, fallar con contraseña mala y desconectar; anotar resultados.

## Preguntas abiertas y decisiones

- [ ] **802.1X**: el validador, el escritor nativo, el asistente de conexión y el editor de perfiles ya incluyen campos PEAP/TTLS/TLS (identidad, certificados y clave privada). La propuesta está implementada en esos puntos, pero su integración extremo a extremo y el QA con una red Enterprise real siguen pendientes de validación.
- [ ] **Endpoints de verificación**: se confirman `http://connectivitycheck.gstatic.com/generate_204` y `example.com` como defaults configurables; `verify_internet=false` omite DNS/HTTP/portal.
- [ ] **Guardado de redes nuevas**: se confirma el guardado por defecto con el campo visible `Save Profile` y opción de desactivarlo en el asistente.

## Estado de implementación (2026-12-30)

El pipeline, sus eventos, timeouts, reintentos, credenciales redactadas, remediación y rollback tienen implementación y pruebas automatizadas; también existen backend nativo de conexión/verificación con archivos de tests, SSID oculto editable, Advanced settings, campos Enterprise/TLS y vistas de credenciales/progreso/resultado. La spec sigue **En revisión** porque el hook `CredentialRetry` no se asigna en `startConnect`, la integración root y la suite final deben validarse y falta QA real. La restauración nativa de snapshot restaura archivos, pero no reactiva por sí sola una conexión previa; por tanto, el rollback completo tampoco se declara cumplido.
