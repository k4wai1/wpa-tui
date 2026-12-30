# Plan técnico: Flujo de conexión orquestado y verificado

- **Feature ID**: 003-connection-flow
- **Spec**: `specs/003-connection-flow/spec.md`
- **Estado**: En revisión
- **Seguimiento**: el pipeline, los formularios avanzados/Enterprise y los tests nativos existen; quedan el cableado de `CredentialRetry`, la validación root/suite final y QA real. Ver `spec.md`.
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0

## Resumen técnico

Un orquestador `internal/connect` ejecuta el pipeline de etapas como una máquina de estados asíncrona que emite eventos de progreso a la UI. Cada etapa llama a métodos del `Backend` y al motor de remediación (`internal/diag`) cuando algo falla. Las credenciales se manejan en tipos que no se serializan en logs y se escriben en la configuración a través del escritor atómico de 005. El rollback se apoya en copias de seguridad creadas antes de cualquier mutación y en el estado previo capturado en el preflight.

## Arquitectura / estructura de archivos

```
internal/connect/
  pipeline.go                  # definición de etapas, orden, timeouts y ejecución
  stage_preflight.go           # comprobaciones previas y captura del estado inicial
  stage_prepare.go             # rfkill, link up, servicio y control interface
  stage_authenticate.go        # validación, escritura de perfil y asociación
  stage_address.go             # DHCP o estática y reintentos
  stage_resolve.go             # ruta por defecto y DNS
  stage_verify.go              # gateway, DNS, HTTP y portal cautivo
  rollback.go                  # restauración de backups y estado previo
  events.go                    # eventos de progreso consumidos por la UI
internal/backend/
  credentials.go               # tipos Secret/Password con redacción
  connect.go                   # métodos Connect/Disconnect/Associate del contrato
internal/backend/native/
  connect.go                   # wpa_cli/wpa_supplicant, dhcpcd, ip, verificación
  verify.go                    # gateway, DNS, HTTP, portal
internal/app/screens/connect/
  wizard.go                    # pasos: credenciales, avanzado, progreso, resultado
  credentials.go               # entrada oculta con revelado temporal y validación
  progress.go                  # lista de etapas, tiempos, reparaciones, cancelar
testdata/fixtures/
  wpa_cli-status.txt           # salidas de wpa_cli status en varios estados
  dhcpcd-log.txt
  wpa_supplicant.conf.sample
```

- **Responsabilidades**:
  - `internal/connect`: decide el orden, timeouts, reintentos y rollback; no renderiza ni ejecuta comandos directamente.
  - `internal/backend/native`: traduce cada etapa a comandos y archivos del sistema.
  - `internal/app/screens/connect`: formularios y vista de progreso; no conoce detalles de configuración.

## Decisiones

- **D-01 — Pipeline explícito de etapas en lugar de una secuencia ad hoc**
  - Motivo: permite mostrar progreso real, asociar fallos y remediaciones a una etapa concreta y testear cada caso por separado.
  - Alternativas consideradas: función única que encadena comandos (descartada: opaca y difícil de testear/revertir); delegar en un script externo (descartada: viola el principio de backend y dificulta el rollback).
- **D-02 — Escritura de configuración desde wpa-tui en lugar de `wpa_cli save_config`**
  - Motivo: control atómico, backups, bloques gestionados y consistencia con 004; `update_config` puede dejar el archivo en estado intermedio.
  - Alternativas consideradas: `wpa_cli add_network`/`set_network`/`save_config` (descartada como fuente de verdad; puede usarse para aplicar en caliente sin reiniciar).
- **D-03 — Rollback por snapshot de backups + estado inicial**
  - Motivo: garantiza restauración verificable aunque el fallo sea en una etapa tardía.
  - Alternativas consideradas: deshacer paso a paso (descartada: frágil y difícil de verificar).
- **D-04 — Verificación en capas (gateway → DNS → HTTP) con resultados tipados**
  - Motivo: distingue "conectado al router" de "con internet" y permite mensajes accionables; es lo que el usuario pidió al hablar de configs extra y pasos que fallan.
  - Alternativas consideradas: solo ping al gateway (descartada: no detecta DNS roto ni portal); solo HTTP (descartada: no distingue la causa).
- **D-05 — Secretos en tipos dedicados con `String()` redactado**
  - Motivo: evita fugas accidentales por formateo o logs.
  - Alternativas consideradas: `string` plano (descartada: riesgo de fuga).

## Contrato de datos / interfaces

- **Modelos**:
  - `Credentials`: tipo (Open/WEP/PSK/SAE/Enterprise), secreto, identidad, certificados.
  - `ConnectRequest`: interfaz, SSID, credenciales, perfil opcional, overrides de configuración avanzada, `saveProfile`, `autoRepairPolicy`.
  - `StageState`: nombre, estado, mensaje, detalle, inicio, fin, reparaciones aplicadas.
  - `ConnectResult`: éxito, estado final (`connected`, `no-internet`, `no-dns`, `no-gateway`, `captive-portal`), etapas, error.
- **Métodos del Backend**: `Preflight`, `Prepare`, `Authenticate`, `ConfigureAddress`, `Verify`, `Disconnect`, `RestoreBackup`.
- **Errores**: catálogo de `docs/error-catalog.md` (`E001`–`E018`).
- **Archivos**: `wpa_supplicant.conf` (bloques gestionados con comentario `# wpa-tui:<id>`), `dhcpcd.conf` (bloques gestionados), backups en `/var/lib/wpa-tui/backups/`.

## Estrategia de pruebas

- **Automáticas**:
  - Backend falso con guiones: éxito en cada seguridad; fallo en cada etapa; timeout; cancelación en cada etapa; credenciales incorrectas y reintento; portal cautivo; DHCP lento; DNS caído.
  - Tests de rollback: comparar snapshot de archivos y estado antes/después de cancelar o fallar.
  - Tests de validación de credenciales (rangos, hex, longitudes).
  - Tests de que ningún `String()`/log/formateo de `Credentials` contiene el secreto.
  - Golden de la vista de progreso y del resultado para cada estado final.
- **Manuales (QA)**: conexión real a red WPA2, WPA3, abierta y oculta; contraseña incorrecta; desconectar; cancelar a mitad; verificar portal cautivo si hay red de prueba.
- **No cubierto por tests**: tiempos reales de asociación según AP/driver y comportamiento de `dhcpcd` en redes lentas.

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| Configuración corrupta por fallo a mitad de escritura | baja | alto | Escritura atómica + backup + validación con `wpa_supplicant -t` antes de instalar |
| Fuga de contraseña en logs o errores | baja | alto | Tipos redactados + tests + revisión de logs |
| Rollback incompleto deja sin conexión previa | media | medio | Snapshot de configuración y de estado; test de rollback en cada etapa |
| Bloqueo del flujo por comando colgado | media | alto | Timeouts por etapa y por comando; cancelación mata el grupo de procesos |
| Diferencias entre versiones de `wpa_supplicant` | media | medio | Detectar soporte SAE/SAE-EXT; degradar con mensaje claro |

## Fases

1. **Setup**: modelos de credenciales, solicitud y resultado; fixtures de `wpa_cli status`.
2. **Pruebas**: guiones del backend falso para cada etapa y fallo; tests de rollback y redacción.
3. **Core**: pipeline y etapas; rollback; integración con motor de remediación.
4. **UI**: asistente de credenciales, ajustes avanzados, vista de progreso y resultado.
5. **Integración**: backend nativo (`wpa_cli`, `wpa_supplicant`, `dhcpcd`, `ip`), verificación y portal; enlace con 002, 004 y 006.
6. **QA**: pruebas reales y anotación en `tasks.md`.
