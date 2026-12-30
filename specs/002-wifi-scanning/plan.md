# Plan técnico: Descubrimiento y escaneo de redes Wi-Fi

- **Feature ID**: 002-wifi-scanning
- **Spec**: `specs/002-wifi-scanning/spec.md`
- **Estado**: En revisión
- **Seguimiento**: parsers, pantalla, refresco automático y archivos native/fake existen; quedan la independencia real respecto a `iw`, BSSID editable y la validación final. Ver `spec.md`.
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0

## Resumen técnico

El backend nativo ejecuta `iw dev <iface> scan` (con `LC_ALL=C` y timeout) y parsea su salida a un modelo `Network` agrupado por SSID; si el control interface de `wpa_supplicant` está disponible, `wpa_cli scan`/`scan_results` sirve como alternativa. La pantalla Networks es un componente Bubble Tea que consume el backend a través de `tea.Cmd`, mantiene la última lista válida, gestiona filtro/orden/selección y un ticker de refresco solo mientras está enfocada. La radio se consulta con `rfkill`.

## Arquitectura / estructura de archivos

```
internal/backend/
  scan.go                      # modelos Network, BSS, ScanResult
  native/scan.go               # ejecución de iw/wpa_cli y parseo
  native/radio.go              # lectura y cambio de estado rfkill
  fake/fake_scan.go            # escaneos deterministas para tests y UI
internal/app/screens/networks/
  model.go                     # estado: lista, filtro, orden, selección, refresco
  update.go                    # teclas: r, /, s, Enter, i, h
  view.go                      # lista, detalle, banners, estados vacíos
internal/backend/parse/
  iw.go                        # parser de `iw dev <if> scan`
  wpa_cli.go                   # parser de `wpa_cli scan_results`
  rfkill.go                    # parser de `rfkill -J`/`rfkill list`
testdata/fixtures/
  iw-scan.txt                  # salida real saneada con varias bandas/seguridades
  wpa_cli-scan-results.txt
  rfkill-list.txt
```

- **Responsabilidades**:
  - `native/scan.go`: ejecuta y parsea; no decide orden ni UI.
  - `internal/app/screens/networks`: presentación y estado de pantalla; no conoce comandos.
  - `parse/*`: funciones puras y testeables; tolerantes a bloques incompletos.

## Decisiones

- **D-01 — `iw dev <iface> scan` como fuente principal, `wpa_cli` como alternativa**
  - Motivo: `iw` da BSSID, frecuencia, señal y RSN/WPA completo con formato estable; `wpa_cli` solo está disponible si el control interface está activo y su salida es más pobre.
  - Alternativas consideradas: solo `wpa_cli` (descartada: depende de `wpa_supplicant` corriendo y no da banda/canal completos); `nmcli` (descartada: no hay NetworkManager en el objetivo).
- **D-02 — Agrupar por SSID quedándose con la mejor señal y guardar todas las BSS**
  - Motivo: evita listas duplicadas y permite mostrar detalle multi-banda sin perder información.
  - Alternativas consideradas: listar cada BSSID (descartada: ruido visual); agrupar por BSSID+SSID (descartada: peor experiencia).
- **D-03 — Refresco con ticker solo cuando Networks está enfocada y la radio encendida**
  - Motivo: cumple el consumo ≈ 0 % en reposo y el mínimo de 5 s.
  - Alternativas consideradas: refresco global constante (descartada: consumo y escaneos innecesarios); solo manual (descartada: peor UX).
- **D-04 — Señal mostrada en dBm + barras y porcentaje derivado de una tabla fija**
  - Motivo: transparencia y consistencia entre vistas; el porcentaje es una aproximación documentada.
  - Alternativas consideradas: mostrar solo barras (descartada: ambigua); solo porcentaje (descartada: oculta el dato real).
- **D-05 — Saneado de SSID en la capa de presentación**
  - Motivo: un SSID es dato no confiable; nunca debe poder inyectar secuencias de escape en el terminal.
  - Alternativas consideradas: confiar en Lip Gloss (insuficiente: no filtra todos los caracteres de control).

## Contrato de datos / interfaces

- **Modelos**:
  - `BSS`: BSSID, frecuencia (MHz), banda derivada, canal, señal dBm, seguridad detectada, flags (WPS/PRIVACY), SSID crudo.
  - `Network`: SSID saneado y crudo, seguridad normalizada, mejor señal, banda/canal de la mejor BSS, `Saved bool`, `Connected bool`, `InRange bool`, lista de BSS.
  - `ScanResult`: redes agrupadas, timestamp, interfaz, error (si lo hubo).
- **Métodos del Backend**: `Scan(ctx, iface) (ScanResult, error)`, `RadioState(ctx) (RadioState, error)`, `SetRadio(ctx, on bool) error`.
- **Errores**: `WPA-TUI-E001` (radio soft-blocked), `E002` (hard-blocked), `E003` (sin interfaz), `E015` (permiso denegado), `E017` (timeout).
- **Archivos**: ninguno; solo lectura de estado del kernel a través de herramientas.

## Estrategia de pruebas

- **Automáticas**:
  - Parser `iw`: fixtures con 2.4/5 GHz, WPA2, WPA3, WPA2/WPA3, WEP, abierta, SSID oculto, SSID con espacios/UTF-8/caracteres de control, bloques incompletos.
  - Parser `wpa_cli`: fixtures con flags `[WPA2-PSK-CCMP][ESS]`, `[WPA-PSK-TKIP+CCMP]`, `[WPS][ESS]`, SSID vacío.
  - Agrupación por SSID, orden por defecto, filtro y cambio de orden.
  - Refresco: pausa durante conexión, ticker solo con foco, cancelación por timeout.
  - Golden de la pantalla Networks en estados: normal, escaneando, vacío, radio bloqueada, sin interfaz, filtro activo, modo solo lectura.
- **Manuales (QA)**: escanear con al menos dos bandas, red oculta, radio apagada con `rfkill`, y sin root.
- **No cubierto por tests**: comportamiento real del driver ante escaneos frecuentes y redes congestionadas.

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| `iw scan` falla mientras hay conexión activa | media | medio | Fallback a `wpa_cli scan_results`; no interrumpir conexión; mostrar último resultado |
| SSID malicioso inyecta escapes ANSI | baja | alto | Saneado obligatorio en presentación + test dedicado |
| Formato de `iw` cambia entre versiones | baja | medio | Parser tolerante + fixtures de versiones distintas + aviso en Diagnostics |
| Escaneos frecuentes degradan la conexión | media | medio | Intervalo mínimo 5 s, pausa durante conexión, cancelación al salir |

## Fases

1. **Setup**: modelos `Network`/`BSS`/`ScanResult` y fixtures.
2. **Pruebas**: tests de parsers, agrupación, orden y filtro.
3. **Core**: `native/scan.go`, `native/radio.go` y backend falso de escaneo.
4. **UI**: pantalla Networks con lista, detalle, banners, filtro y estados.
5. **Integración**: refresco con ticker, selección de interfaz, enlace con 003.
6. **QA**: escaneo real en Void con `iw`, `wpa_cli` y `rfkill`.
