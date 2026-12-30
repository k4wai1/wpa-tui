# Paridad con nmtui y extras de wpa-tui

`nmtui` (NetworkManager TUI) es la referencia mínima de funcionalidad solicitada. Este documento mapea cada capacidad de nmtui a los requisitos de wpa-tui y lista lo que wpa-tui añade.

## 1. Capacidades de nmtui

nmtui organiza su interfaz en tres acciones principales:

1. **Edit a connection**: crear, editar y borrar conexiones (Wi-Fi, Ethernet, VLAN, bridge, bond, team, VPN, etc.) con configuración de IPv4/IPv6 (auto/manual/disabled, direcciones, gateway, DNS, dominios de búsqueda, rutas), autoconect, prioridad, MAC/MTU y seguridad Wi-Fi (WPA/WPA2/WPA3/WEP/802.1X).
2. **Activate a connection**: activar o desactivar una conexión guardada.
3. **Set system hostname**: cambiar el hostname del sistema.
4. **Wi-Fi on/off** (cuando hay adaptador Wi-Fi) y selección de red/SSID al activar.

## 2. Matriz de paridad

| Capacidad nmtui | wpa-tui | Dónde | Requisitos |
| --- | --- | --- | --- |
| Listar redes Wi-Fi y conectarse a una | Sí | Networks | 002 FR-001..FR-016; 003 FR-001..FR-025 |
| Introducir contraseña y seguridad de red (WPA/WPA2/WPA3/WEP/abierta) | Sí | Networks → flujo de conexión | 003 FR-005..FR-007 |
| Conectar a red oculta | Sí | Networks → `Connect to hidden network…` | 002 FR-013; 003 US-11 |
| Desconectar / desactivar conexión activa | Sí | Networks / Saved → `Disconnect`/`Deactivate` | 003 FR-019; 004 FR-002 |
| Activar una conexión guardada | Sí | Saved → `Connect`/`Activate` | 003 FR-020; 004 FR-002 |
| Listar conexiones guardadas | Sí | Saved | 004 FR-001 |
| Crear/editar conexión Wi-Fi (SSID, seguridad, contraseña) | Sí | Saved → Edit | 004 FR-003, FR-004 |
| Borrar/olvidar conexión | Sí | Saved → Forget | 004 FR-008 |
| Autoconnect por conexión | Sí | Saved / editor | 004 FR-003, FR-009 |
| Prioridad entre conexiones | Sí | Saved (`Move up/down`) | 004 FR-009 |
| IPv4: Auto (DHCP), Manual (IP/prefijo/gateway), Disabled | Sí | Editor / Advanced settings | 004 FR-003, FR-004; 003 FR-009 |
| DNS y dominios de búsqueda | Sí | Editor / Advanced settings | 004 FR-003, FR-004 |
| Rutas estáticas | Sí | Editor / Advanced settings | 004 FR-003, FR-004 |
| IPv6: Auto, Manual, Link-Local, Disabled | Sí | Editor / Advanced settings | 004 FR-003 |
| MTU y MAC (clonar/aleatorizar) | Sí | Editor | 004 FR-003, FR-004 |
| Wi-Fi on/off | Sí | Interface (`rfkill`) | 004 FR-010, FR-011 |
| Levantar/bajar interfaz | Sí | Interface | 004 FR-010 |
| Cambiar hostname del sistema | Sí | Interface | 004 FR-012 |
| Ver estado de conexión (SSID, IP, señal) | Sí | Cabecera + Networks/Interface | 001 FR-002; 002 FR-001 |
| 802.1X/Enterprise | Básico (PEAP/TTLS/TLS) | Editor / flujo de conexión | 003 FR-005; 004 FR-003 |
| Conexiones Ethernet | No en v1 (fuera de alcance) | — | 004 "Fuera de alcance" |
| VLAN, bridge, bond, team, VPN | No en v1 (fuera de alcance) | — | 004 "Fuera de alcance" |
| Importar conexiones existentes de NetworkManager | No aplica (stack nativo); se listan los bloques existentes de `wpa_supplicant.conf` | Saved | 004 FR-007 |

## 3. Extras de wpa-tui sobre nmtui

| Extra | Descripción | Spec |
| --- | --- | --- |
| Orquestación completa de la conexión | Preflight, preparación de radio/enlace/servicio, autenticación, DHCP/estática, rutas/DNS y verificación en un pipeline visible | 003 |
| Auto-reparación | Remediciones automáticas para fallos conocidos con política `ask`/`safe-auto`/`off` y registro visible | 006 |
| Diagnóstico integrado | Pantalla Diagnostics con checks por capa, detalle, remediaciones y exportación redactada | 006 |
| Asistente "Why can't I connect?" | Causas priorizadas y acciones por red/interfaz | 006 |
| Verificación de internet y portal cautivo | Distingue conectado al router de internet real y detecta portales | 003 FR-012, FR-013 |
| Rollback garantizado | Cancelar o fallar restaura configuración y conexión previa | 003 FR-017; 005 FR-011, FR-020 |
| Escritura atómica con backups y bloques gestionados | Nunca destruye configuración ajena de `wpa_supplicant.conf`/`dhcpcd.conf` | 004 FR-005..FR-007; 005 FR-011, FR-012 |
| Vista previa de cambios (diff) | Muestra qué archivos cambiarían antes de aplicar | 004 FR-014; 005 FR-022 |
| Modo solo lectura sin root | Estado y diagnóstico sin privilegios, con explicación | 001 FR-018; 005 FR-006 |
| Backend nativo Void/runit | Funciona sin NetworkManager (`wpa_supplicant` + `dhcpcd` + `runit`) | 005; `docs/backends.md` |
| Detección de conflictos | Avisa si NetworkManager/iwd/ConnMan están activos | 006 FR-001, E014 |
| Logs integrados y redactados | Buffer de eventos y logs del sistema relevantes, sin secretos | 001 FR-013; 006 FR-010 |
| Accesibilidad y terminales limitadas | `NO_COLOR`, modo ASCII, 16 colores, 60×18 | 001 FR-009..FR-011 |
| Exportación de diagnóstico | Informe texto/JSON seguro para compartir | 006 FR-009 |
| Multi-interfaz | Selección de interfaz activa y estado por interfaz | 002 FR-010; 004 FR-010, FR-013 |

## 4. Diferencias de enfoque

- **Stack**: nmtui depende de NetworkManager; wpa-tui nace para el stack nativo de Void (`wpa_supplicant` + `dhcpcd` + `runit`) y abstrae el backend para otros gestores en el futuro.
- **Alcance de dispositivos**: nmtui cubre muchos tipos de conexión; wpa-tui v1 se centra en Wi-Fi con profundidad (orquestación, diagnóstico, recuperación). Ethernet/VPN/etc. quedan fuera de alcance en v1.
- **Privilegios**: nmtui suele usar polkit/D-Bus; wpa-tui v1 exige root para mutar y ofrece modo solo lectura sin root, sin escalada interna.
- **Interacción**: nmtui usa formularios clásicos; wpa-tui añade progreso por etapas, vista previa de cambios, auto-reparación y asistente de fallos.

## 5. Criterio de "mínimo comparable"

Se considera cumplida la paridad mínima cuando, en QA manual, un usuario puede hacer todo lo siguiente **sin salir de wpa-tui ni editar archivos a mano**:

1. Ver redes y conectarse a una red abierta, WPA2 y WPA3 (o WPA2/WPA3).
2. Introducir mal la contraseña, corregirla y conectar.
3. Desconectarse y volver a conectarse desde Saved.
4. Editar IPv4/IPv6/DNS/rutas/MTU/MAC de un perfil y aplicarlo.
5. Olvidar un perfil y cambiar la prioridad/autoconnect de otro.
6. Apagar y encender el Wi-Fi y levantar/bajar la interfaz.
7. Cambiar el hostname del sistema.
8. Ver el estado (SSID, IP, señal) y el diagnóstico si algo falla.
