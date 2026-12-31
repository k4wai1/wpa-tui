# Spec: Gestión de perfiles, interfaces y hostname

- **Feature ID**: 004-network-management
- **Estado**: En revisión
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0
- **Depende de**: 001-core-tui, 005-system-orchestration

## Resumen / Contexto

`nmtui` permite editar conexiones (SSID, seguridad, IPv4/IPv6, DNS, rutas, autoconect), activar/desactivar conexiones, encender/apagar el Wi-Fi y cambiar el hostname del sistema. En el stack nativo de Void esos datos viven repartidos entre `wpa_supplicant.conf`, `dhcpcd.conf`, `rfkill`, `ip` y `/etc/hostname`. Editarlos a mano es propenso a errores y no hay forma cómoda de olvidar una red, priorizar perfiles o cambiar entre IP dinámica y estática.

Esta feature define la pantalla **Saved** (perfiles), la pantalla **Interface** (radio, enlace, interfaz y hostname) y la edición segura de configuración, preservando siempre lo que wpa-tui no gestiona.

## Objetivo

Ofrecer paridad funcional con `nmtui` en gestión de conexiones Wi-Fi, configuración de interfaz e hostname, con edición validada, escritura atómica, backups y sin destruir configuración ajena del usuario.

## Historias de usuario

- **US-01** — Como usuario, quiero ver mis redes guardadas y actuar sobre ellas.
  - Dado que existen perfiles guardados, cuando abro Saved, entonces veo SSID, seguridad, autoconnect, prioridad y si está conectada o fuera de rango, con acciones Connect, Edit y Forget.
- **US-02** — Como usuario, quiero editar la configuración de una red guardada sin tocar archivos a mano.
  - Dado un perfil, cuando pulso `e`, entonces se abre un formulario con SSID, seguridad, contraseña, autoconnect, prioridad, IPv4, IPv6, DNS, dominios, rutas, MTU y MAC, con validación en vivo.
- **US-03** — Como usuario, quiero olvidar una red que ya no uso.
  - Dado un perfil guardado, cuando elijo `Forget` y confirmo, entonces se elimina de la configuración y, si estaba conectada, se desconecta primero.
- **US-04** — Como usuario, quiero priorizar mis redes para que se conecte a la que prefiero.
  - Dado varios perfiles con autoconnect, cuando cambio su prioridad, entonces el orden se persiste y se usa al reconectar.
- **US-05** — Como usuario, quiero encender o apagar el Wi-Fi desde la aplicación.
  - Dado la pantalla Interface, cuando pulso la acción de radio y confirmo, entonces se aplica `rfkill block/unblock` y el estado se refleja en toda la UI.
- **US-06** — Como usuario, quiero cambiar el hostname del sistema como en nmtui.
  - Dado la pantalla Interface, cuando edito el hostname y lo confirmo, entonces se valida, se aplica y se persiste en `/etc/hostname`.
- **US-07** — Como usuario, quiero configurar IP estática, DNS o IPv6 en un perfil.
  - Dado el editor, cuando elijo IPv4 manual con dirección/prefijo/gateway/DNS, entonces los valores se validan y se escriben en la configuración gestionada de `dhcpcd`.
- **US-08** — Como usuario, quiero que la aplicación no rompa mi configuración existente.
  - Dado un `wpa_supplicant.conf` o `dhcpcd.conf` con bloques escritos a mano, cuando edito o elimino un perfil, entonces los bloques ajenos permanecen intactos byte a byte.
- **US-09** — Como usuario, quiero activar o desactivar una conexión guardada (paridad con Activate/Deactivate de nmtui).
  - Dado Saved, cuando elijo `Deactivate` sobre la conexión activa y confirmo, entonces se desconecta; cuando elijo `Activate` sobre otra, entonces se inicia el flujo de conexión de 003.

## Requisitos funcionales

- **FR-001**: La pantalla **Saved** lista los perfiles de `wpa_supplicant.conf` (y los metadatos de `wpa-tui`): SSID, seguridad, `autoconnect`, prioridad, estado (`connected`, `in range`, `out of range`, `disabled`) y última conexión si se conoce.
- **FR-002**: Acciones sobre un perfil: `Connect` (delega en 003), `Edit` (`e`), `Forget` (`d`/acción con confirmación), `Toggle autoconnect` y `Move up`/`Move down` para prioridad; todas disponibles solo con teclado y visibles en la barra de ayuda.
- **FR-003**: El editor de perfil (`Edit`) incluye: SSID (solo lectura si el perfil ya existe, o renombrado controlado que crea/elimina bloques de forma consistente), seguridad (`Open`, `WEP`, `WPA/WPA2-PSK`, `WPA3-SAE`, `WPA2/WPA3`, `Enterprise`), contraseña/credenciales, `autoconnect`, prioridad, IPv4 (`Auto/DHCP`, `Manual`, `Disabled`), dirección IPv4/prefijo, gateway, DNS, dominios de búsqueda, rutas estáticas, IPv6 (`Auto`, `Manual`, `Link-Local`, `Disabled`), dirección IPv6/prefijo, gateway IPv6, DNS IPv6, MTU y MAC (clonada o aleatoria).
- **FR-004**: Validación antes de aplicar: SSID 1–32 bytes; clave WEP válida (5/13 ASCII o 10/26 hex); frase WPA 8–63 caracteres o 64 hex; dirección IPv4 válida con prefijo 0–32; gateway dentro de la subred; DNS IPv4/IPv6 válidos; dominio de búsqueda válido; rutas `destino/prefijo vía gateway` coherentes; MTU en rango 576–9000; MAC con formato `xx:xx:xx:xx:xx:xx`; hostname RFC 1123 (1–63 por etiqueta, 253 total). Los errores se muestran junto al campo en inglés.
- **FR-005**: La configuración de `wpa_supplicant` se escribe en bloques gestionados por wpa-tui con un identificador estable (`# wpa-tui:<id>`), de forma atómica, con permisos `0600`, backup previo y validación con `wpa_supplicant -t -c <tmp>` antes de instalar; tras instalar se aplica con `wpa_cli reconfigure` o reinicio controlado del servicio.
- **FR-006**: La configuración de `dhcpcd` para cada interfaz se escribe en un bloque gestionado delimitado por marcadores (`# >>> wpa-tui managed: <iface> >>>` / `# <<< wpa-tui managed: <iface> <<<`), sin tocar el resto del archivo; se valida con `dhcpcd -T` (o comprobación sintáctica equivalente) antes de instalar.
- **FR-007**: Los bloques de red y opciones de `wpa_supplicant.conf`/`dhcpcd.conf` que no estén dentro de bloques gestionados por wpa-tui nunca se modifican ni se reformatean; los perfiles ajenos se listan como guardados y se pueden editar solo si se convierten en gestionados con confirmación explícita (indicando el cambio). Al listar perfiles ajenos, la seguridad se infiere de `key_mgmt`, `psk`, `proto` y `wep_key0`: `psk` sin `key_mgmt` es WPA-PSK (WPA2 salvo `proto=WPA`), `proto=RSN` es WPA2 y solo `wep_key0` implica WEP; no se muestra `Open` si hay `psk`.
- **FR-008**: `Forget` pide confirmación; si el perfil es la conexión activa, desconecta primero (con confirmación) y luego elimina el bloque y sus metadatos; si falla la escritura, no se elimina nada (rollback).
- **FR-009**: La prioridad y `autoconnect` se persisten en los metadatos de wpa-tui (`/var/lib/wpa-tui/networks.json` o equivalente documentado) y se reflejan en la configuración cuando aplique; `Move up`/`Move down` reordenan la lista.
- **FR-010**: La pantalla **Interface** muestra: interfaces inalámbricas (nombre, MAC, driver, estado del enlace, IPs, conexión activa), estado de la radio (`on`, `off`, `soft-blocked`, `hard-blocked`), y acciones `Turn Wi-Fi off/on` (según estado) y `Bring interface up/down` con confirmación cuando hay conexión activa.
- **FR-011**: La radio se controla con `rfkill block/unblock` (backend nativo) y el estado se refresca en toda la UI; un bloqueo por hardware se explica y no se intenta desbloquear.
- **FR-012**: La pantalla Interface permite ver y editar el **hostname** del sistema: muestra el actual, valida con FR-004, aplica con `hostname`/`hostnamectl` según init y persiste en `/etc/hostname` de forma atómica con backup; requiere confirmación.
- **FR-013**: Si hay varias interfaces, Interface permite seleccionar la interfaz activa de la aplicación (la misma que usa la cabecera y Networks).
- **FR-014**: El editor muestra una vista previa de los cambios de configuración (diff legible) antes de aplicar cuando la operación modifica archivos del sistema, salvo que el usuario desactive la confirmación de vista previa en ajustes.
- **FR-015**: Todas las mutaciones comprueban primero el estado actual (idempotencia): aplicar un valor ya vigente no reescribe ni reinicia nada.
- **FR-016**: Sin root la TUI no arranca (spec 001 FR-019). El estado interno de solo lectura mantiene las pantallas consultables y deshabilita las acciones de mutación con explicación para tests y backends inyectados.
- **FR-017**: Tras aplicar cambios que lo requieran se recarga o reinicia el servicio correspondiente y se verifica que la configuración sigue siendo válida; si el servicio no arranca, se restaura el backup y se notifica el error.
- **FR-018**: La pantalla Saved muestra estados vacío (`No saved networks`), de carga y de error con acciones sugeridas.

## Requisitos no funcionales

- **NFR-001**: Editar y guardar un perfil completa en ≤ 2 s más el tiempo de recarga del servicio.
- **NFR-002**: Las escrituras son atómicas, con backup rotado (últimas 5 copias por archivo) y permisos `0600` para archivos con secretos.
- **NFR-003**: Los parsers/escritores de `wpa_supplicant.conf` y `dhcpcd.conf` preservan comentarios, orden y bloques ajenos (probado con fixtures y comparación byte a byte).
- **NFR-004**: Ningún secreto se muestra salvo en el campo de contraseña del editor, oculto por defecto con revelado temporal, y nunca se registra en logs.
- **NFR-005**: Los tests usan archivos temporales y fixtures; nunca tocan `/etc` real.
- **NFR-006**: La UI no bloquea durante la recarga del servicio; muestra estado y permite cancelar la espera.

## Fuera de alcance

- Ethernet, VLAN, bridges, bonds, equipos, VPN y demás tipos de conexión de nmtui (Wi-Fi es el foco de v1; se valora en spec futura).
- Configuración de proxy, `resolved`/systemd-resolved, `systemd-networkd`.
- Edición de perfiles 802.1X con todos los métodos EAP (se soporta el subconjunto de 003/005 documentado).
- Gestión de múltiples hostnames o dominios de búsqueda globales fuera del perfil.
- Historial de conexiones detallado.

## Criterios de aceptación

- [ ] Crear, editar, priorizar, desactivar autoconnect y olvidar perfiles con backend falso y archivos fixture preservando bloques ajenos byte a byte.
- [ ] Validaciones de todos los campos con mensajes en inglés y bloqueo de guardado si hay errores.
- [ ] Vista previa/diff y confirmación antes de escribir; rollback si falla la recarga del servicio.
- [ ] Radio on/off, interfaz up/down y hostname funcionan con backend falso y con el backend nativo en QA.
- [ ] `wpa_supplicant -t`/`dhcpcd -T` (o equivalente) se ejecutan sobre el archivo temporal antes de instalar.
- [ ] Modo solo lectura deshabilita todas las mutaciones.
- [ ] QA manual real: editar un perfil, cambiar hostname y volver al original, apagar/encender radio; anotar resultados.

## Preguntas abiertas y decisiones

- [ ] **Metadatos**: se confirma `/var/lib/wpa-tui/networks.json`, con objeto JSON `{"networks": {...}}`, escritura atómica `0600` y secretos eliminados al persistir. Es estado mutable del sistema: la aplicación no lo elimina al cerrar y debe conservarse al desinstalar salvo limpieza administrativa explícita.
- [ ] **Forget de perfiles ajenos**: la propuesta de permitirlo con confirmación reforzada no es la implementada actualmente; `DeleteProfile` rechaza perfiles no gestionados. Debe decidirse si se mantiene esta restricción más segura o se implementa la propuesta.
- [ ] **Prioridad**: se confirma entero `0`–`100`, default `0`, y orden descendente (mayor primero) en validación, metadatos y listado.

## Estado de implementación (2026-12-30)

Existen modelos, parsers/escritores con preservación de contenido ajeno, validadores, `ProfileStore`, backend nativo de perfiles/interfaz/hostname y editores Saved/Interface con campos IPv4/IPv6, DNS, dominios, rutas, MTU, MAC y Enterprise, además de archivos de tests nativos. El backend nativo detecta la ruta de `wpa_supplicant.conf` desde el `cmdline` de `wpa_supplicant` usando `Options.ProcDir` inyectable (`native/wpa_path.go` y `wpa_path_test.go`), con fallback a la ruta global; la selección por interfaz ante múltiples procesos sigue pendiente. Sigue **En revisión**: BSSID no es editable en el formulario, el borrado de perfiles ajenos difiere de la propuesta abierta, la suite final debe validarse y no se ha ejecutado QA sobre archivos, radio, enlace o hostname reales.
