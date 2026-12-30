# Plan técnico: Gestión de perfiles, interfaces y hostname

- **Feature ID**: 004-network-management
- **Spec**: `specs/004-network-management/spec.md`
- **Estado**: En revisión
- **Seguimiento**: la estructura real usa archivos planos en `internal/app/screens/` y el editor ya incluye campos avanzados/Enterprise; quedan BSSID editable, decisión sobre perfiles ajenos y validación final de tests/QA. Ver `spec.md`.
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0

## Resumen técnico

Dos gestores de configuración (`wpa_supplicant` y `dhcpcd`) encapsulan parseo, edición y escritura atómica con bloques gestionados y preservación de contenido ajeno. Sobre ellos, un `ProfileStore` mantiene perfiles y metadatos (`networks.json`). La UI añade la pantalla Saved con su editor y la pantalla Interface con radio, enlace, selección de interfaz y hostname. Todas las operaciones pasan por el backend y el runner de comandos de 005.

## Arquitectura / estructura de archivos

```
internal/config/wpa/
  parser.go                    # parseo de wpa_supplicant.conf en bloques + metadatos
  writer.go                    # render de bloques gestionados y escritura atómica
  validate.go                  # validación sintáctica y de campos
internal/config/dhcpcd/
  parser.go                    # parseo de dhcpcd.conf (incluye bloques gestionados)
  writer.go                    # render de bloques por interfaz
  validate.go
internal/config/profiles.go    # ProfileStore: perfiles + metadatos + prioridad
internal/backend/native/
  profiles.go                  # implementación de perfiles sobre config/wpa y config/dhcpcd
  radio.go                     # rfkill (compartido con 002)
  interface.go                 # ip link, estado, MAC, driver
  hostname.go                  # hostname/hostnamectl + /etc/hostname atómico
internal/app/screens/saved/
  model.go, update.go, view.go # lista, acciones, confirmaciones
  editor.go                    # formulario por secciones con validación en vivo y diff
internal/app/screens/interface/
  model.go, update.go, view.go # radio, interfaces, enlace, hostname
testdata/fixtures/
  wpa_supplicant.conf.mixed    # bloques gestionados y ajenos, comentarios, enterprise
  dhcpcd.conf.mixed
  networks.json.sample
```

- **Responsabilidades**:
  - `internal/config/wpa` y `dhcpcd`: transformación pura y verificable de archivos; no ejecutan comandos.
  - `internal/config/profiles.go`: metadatos y reglas de prioridad/autoconnect.
  - Pantallas Saved/Interface: formularios, validación visual y confirmaciones.

## Decisiones

- **D-01 — Bloques gestionados con marcadores en ambos archivos**
  - Motivo: permite editar sin destruir configuración ajena y hace detectable el ámbito de propiedad de wpa-tui.
  - Alternativas consideradas: reescribir el archivo completo (descartada: destruye configuración del usuario); archivo aparte solo para wpa-tui (descartada: `wpa_supplicant` no lo incluye y `dhcpcd` no admite includes portables).
- **D-02 — `wpa_supplicant -t` y `dhcpcd -t` sobre archivo temporal antes de instalar**
  - Motivo: detectar errores antes de tocar la configuración real; rollback trivial si falla.
  - Alternativas consideradas: validar solo con parser propio (descartada: no garantiza compatibilidad con la herramienta real).
- **D-03 — Preferir `wpa_cli reconfigure` a reiniciar el servicio**
  - Motivo: evita cortes innecesarios en conexiones activas; reiniciar solo si el cambio lo exige o `reconfigure` falla.
  - Alternativas consideradas: reiniciar siempre (descartada: disruptiva); nunca reiniciar (descartada: algunos cambios no se aplican).
- **D-04 — Metadatos de wpa-tui en `/var/lib/wpa-tui/networks.json`**
  - Motivo: `wpa_supplicant.conf` no tiene campos para prioridad/autoconnect de wpa-tui y no conviene inventar sintaxis; JSON es simple y auditable.
  - Alternativas consideradas: extender comentarios en `wpa_supplicant.conf` (descartada: frágil y mezcla responsabilidades); no persistir prioridad (descartada: rompe paridad pedida).
- **D-05 — Diff de vista previa antes de aplicar**
  - Motivo: transparencia y control del usuario sobre cambios en archivos del sistema.
  - Alternativas consideradas: aplicar directo (descartada: riesgo percibido y real).

## Contrato de datos / interfaces

- **Modelos**: `Profile` (ID, SSID, seguridad, secreto redactado, autoconnect, prioridad, IPv4Config, IPv6Config, DNS, dominios, rutas, MTU, MAC), `InterfaceDetail`, `RadioState`, `Hostname`.
- **Métodos del Backend**: `ListProfiles`, `GetProfile`, `SaveProfile`, `DeleteProfile`, `ReorderProfiles`, `SetRadio`, `SetLink`, `SetHostname`, `PreviewConfigChanges`.
- **Errores**: `WPA-TUI-E006` (config inválida), `E015` (permisos), `E017` (timeout), además de validación de campos (errores de formulario, no de sistema).
- **Archivos**: `/etc/wpa_supplicant/wpa_supplicant.conf` (o ruta por interfaz detectada), `/etc/dhcpcd.conf`, `/etc/hostname`, `/var/lib/wpa-tui/networks.json`, backups en `/var/lib/wpa-tui/backups/`.

## Estrategia de pruebas

- **Automáticas**:
  - Parser/escritor `wpa_supplicant.conf`: bloques gestionados, ajenos, enterprise, comentarios, orden; propiedad de round-trip byte a byte de lo ajeno.
  - Parser/escritor `dhcpcd.conf`: bloques por interfaz, estático, DNS, rutas, MTU; round-trip de lo ajeno.
  - Validadores de todos los campos con casos límite.
  - `ProfileStore`: prioridad, autoconnect, altas/bajas, persistencia.
  - Rollback si falla la validación/recarga.
  - Golden del editor, lista Saved, pantalla Interface y diff.
- **Manuales (QA)**: editar perfil real, cambiar hostname y restaurar, apagar/encender radio, comprobar que `wpa_supplicant.conf`/`dhcpcd.conf` conservan bloques previos.
- **No cubierto por tests**: comportamiento de `wpa_supplicant`/`dhcpcd` ante configuraciones exóticas de hardware.

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| Corromper configuración ajena | media | alto | Bloques gestionados + round-trip tests + backups + validación con herramienta real |
| `dhcpcd` no aplica cambios sin reinicio | media | medio | Detectar caso y reiniciar con confirmación; verificar tras aplicar |
| Hostname no persiste en todos los init | baja | medio | Backend por init (`hostnamectl`/`/etc/hostname` + `hostname`); QA en runit |
| Editor demasiado complejo para 60×18 | media | medio | Formulario por secciones con scroll y resumen; golden en tamaños pequeños |

## Fases

1. **Setup**: modelos `Profile`, configs IPv4/IPv6 y fixtures mixtos.
2. **Pruebas**: parsers/escritores, validadores, store y golden.
3. **Core**: `config/wpa`, `config/dhcpcd`, `ProfileStore`.
4. **UI**: pantalla Saved, editor con validación y diff, pantalla Interface y hostname.
5. **Integración**: backend nativo de perfiles, radio, enlace y hostname.
6. **QA**: edición real, hostname, radio y verificación de archivos.
