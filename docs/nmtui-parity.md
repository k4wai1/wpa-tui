# Paridad con nmtui y extras de wpa-tui

`nmtui` (NetworkManager TUI) es la referencia mínima de funcionalidad solicitada. Este documento mapea cada capacidad a los requisitos de wpa-tui y distingue la implementación observada del cumplimiento pendiente. **La paridad no está declarada completada**: las specs siguen En revisión y falta QA manual aislado. No ejecutado para no alterar la red, el hostname, la configuración o los servicios del sistema anfitrión; requiere QA manual aislado.

## 1. Capacidades de nmtui

nmtui organiza su interfaz en tres acciones principales:

1. **Edit a connection**: crear, editar y borrar conexiones (Wi-Fi, Ethernet, VLAN, bridge, bond, team, VPN, etc.) con configuración de IPv4/IPv6 (auto/manual/disabled, direcciones, gateway, DNS, dominios de búsqueda, rutas), autoconect, prioridad, MAC/MTU y seguridad Wi-Fi (WPA/WPA2/WPA3/WEP/802.1X).
2. **Activate a connection**: activar o desactivar una conexión guardada.
3. **Set system hostname**: cambiar el hostname del sistema.
4. **Wi-Fi on/off** (cuando hay adaptador Wi-Fi) y selección de red/SSID al activar.

## 2. Matriz de paridad

| Capacidad nmtui | Estado en la revisión actual | Dónde / limitación | Requisitos |
| --- | --- | --- | --- |
| Listar redes Wi-Fi y conectarse a una | Parcial; código y tests presentes, QA pendiente | Networks; `Interfaces` aún requiere `iw` y falta validación final | 002 FR-001..FR-017; 003 FR-001..FR-025 |
| Introducir contraseña y seguridad de red (WPA/WPA2/WPA3/WEP/abierta) | Implementación presente; QA pendiente | Flujo de conexión; `CredentialRetry` no está cableado en `startConnect` | 003 FR-005..FR-007 |
| Conectar a red oculta | Implementación presente; QA pendiente | Networks → `Connect to hidden network…`, con SSID editable | 002 FR-013; 003 US-11 |
| Desconectar / desactivar conexión activa | Implementación presente; QA pendiente | Networks / Saved; falta validar comportamiento real | 003 FR-019; 004 FR-002 |
| Activar una conexión guardada | Implementación presente; QA pendiente | Saved → `Connect`/`Activate` | 003 FR-020; 004 FR-002 |
| Listar conexiones guardadas | Implementación presente; QA pendiente | Saved | 004 FR-001 |
| Crear/editar conexión Wi-Fi (SSID, seguridad, contraseña) | Parcial; editor avanzado presente, faltan validaciones/QA | Saved → Edit; BSSID no editable | 004 FR-003, FR-004 |
| Borrar/olvidar conexión | Parcial; perfiles ajenos rechazados | Saved → Forget; difiere de la propuesta abierta para perfiles no gestionados | 004 FR-008 |
| Autoconnect por conexión | Implementación presente; QA pendiente | Saved / editor | 004 FR-003, FR-009 |
| Prioridad entre conexiones | Implementación presente; QA pendiente | Saved (`K`/`J`) | 004 FR-009 |
| IPv4: Auto (DHCP), Manual (IP/prefijo/gateway), Disabled | Implementación presente; QA pendiente | Editor / Advanced settings | 004 FR-003, FR-004; 003 FR-009 |
| DNS y dominios de búsqueda | Implementación presente; QA pendiente | Editor / Advanced settings | 004 FR-003, FR-004 |
| Rutas estáticas | Implementación presente; QA pendiente | Editor / Advanced settings | 004 FR-003, FR-004 |
| IPv6: Auto, Manual, Link-Local, Disabled | Implementación presente; QA pendiente | Editor / Advanced settings | 004 FR-003 |
| MTU y MAC | Parcial; campos presentes, clonado/aleatorización no verificadas | Editor; falta QA y comprobar funciones adicionales | 004 FR-003, FR-004 |
| Wi-Fi on/off | Implementación presente; QA pendiente | Interface (`rfkill`) | 004 FR-010, FR-011 |
| Levantar/bajar interfaz | Implementación presente; QA pendiente | Interface | 004 FR-010 |
| Cambiar hostname del sistema | Implementación presente; QA pendiente y requiere host aislado | Interface | 004 FR-012 |
| Ver estado de conexión (SSID, IP, señal) | Implementación presente; QA pendiente | Cabecera + Networks/Interface | 001 FR-002; 002 FR-001 |
| 802.1X/Enterprise | Campos PEAP/TTLS/TLS presentes; falta QA extremo a extremo | Editor / flujo de conexión | 003 FR-005; 004 FR-003 |
| Conexiones Ethernet | No en v1 (fuera de alcance) | — | 004 "Fuera de alcance" |
| VLAN, bridge, bond, team, VPN | No en v1 (fuera de alcance) | — | 004 "Fuera de alcance" |
| Importar conexiones existentes de NetworkManager | No aplica (stack nativo); listados de bloques existentes presentes, QA pendiente | Saved | 004 FR-007 |

## 3. Extras de wpa-tui sobre nmtui

| Extra | Estado y limitación en la revisión actual | Spec |
| --- | --- | --- |
| Orquestación de la conexión | Pipeline y etapas presentes; integración root, `CredentialRetry`, rollback de conexión previa y QA pendientes | 003 |
| Auto-reparación | Motor y políticas presentes; varias remediaciones nativas no implementadas y discrepancia de política por resolver | 006 |
| Diagnóstico integrado | Pantallas e informes presentes; `FullChecks` agrupa 10 checks y faltan checks independientes, logs del sistema y QA | 006 |
| Asistente "Why can't I connect?" | Causas priorizadas presentes; Enter solo muestra un toast y no inicia `Connect` | 006 |
| Verificación de internet y portal cautivo | Implementación presente con vecinos/TCP, DNS y HTTP; falta QA real | 003 FR-012, FR-013 |
| Rollback | Snapshot y restauración de archivos presentes; no reactiva por sí solo una conexión previa | 003 FR-017; 005 FR-011, FR-020 |
| Escritura atómica con backups y bloques gestionados | Implementación y tests presentes; falta QA sobre archivos reales | 004 FR-005..FR-007; 005 FR-011, FR-012 |
| Vista previa de cambios (diff) | `PreviewProfile` y diff presentes; falta validar flujo completo | 004 FR-014; 005 FR-022 |
| Modo solo lectura sin root | Implementación presente; falta QA sin root | 001 FR-018; 005 FR-006 |
| Backend nativo Void/runit | Backend presente; no se ha ejecutado QA en Void/runit ni en otros init | 005; `docs/backends.md` |
| Detección de conflictos | Consulta de servicios presente; remediación nativa no implementada | 006 FR-001, E014 |
| Logs integrados y redactados | Buffer de aplicación presente; logs del sistema no implementados en la revisión actual | 001 FR-013; 006 FR-010 |
| Accesibilidad y terminales limitadas | Temas, `NO_COLOR`, ASCII y layouts presentes; OSC 11 y QA PTY pendientes | 001 FR-009..FR-011 |
| Exportación de diagnóstico | CLI y exportador TUI cableados; informes redactados con tests, QA pendiente | 006 FR-009 |
| Multi-interfaz | Selección presente; `Interfaces` depende de `iw` y falta QA | 002 FR-010; 004 FR-010, FR-013 |

## 4. Diferencias de enfoque

- **Stack**: nmtui depende de NetworkManager; wpa-tui nace para el stack nativo de Void (`wpa_supplicant` + `dhcpcd` + `runit`) y abstrae el backend para otros gestores en el futuro.
- **Alcance de dispositivos**: nmtui cubre muchos tipos de conexión; wpa-tui v1 se centra en Wi-Fi con profundidad (orquestación, diagnóstico, recuperación). Ethernet/VPN/etc. quedan fuera de alcance en v1.
- **Privilegios**: nmtui suele usar polkit/D-Bus; wpa-tui v1 exige root para mutar y ofrece modo solo lectura sin root, sin escalada interna.
- **Interacción**: nmtui usa formularios clásicos; wpa-tui añade progreso por etapas, vista previa de cambios, auto-reparación y asistente de fallos.

## 5. Criterio de "mínimo comparable"

La paridad mínima solo se considerará cumplida cuando, en QA manual aislado, un usuario pueda hacer todo lo siguiente **sin salir de wpa-tui ni editar archivos a mano**. Este criterio está pendiente, no es un resultado obtenido:

1. Ver redes y conectarse a una red abierta, WPA2 y WPA3 (o WPA2/WPA3).
2. Introducir mal la contraseña, corregirla y conectar.
3. Desconectarse y volver a conectarse desde Saved.
4. Editar IPv4/IPv6/DNS/rutas/MTU/MAC de un perfil y aplicarlo.
5. Olvidar un perfil y cambiar la prioridad/autoconnect de otro.
6. Apagar y encender el Wi-Fi y levantar/bajar la interfaz.
7. Cambiar el hostname del sistema.
8. Ver el estado (SSID, IP, señal) y el diagnóstico si algo falla.
