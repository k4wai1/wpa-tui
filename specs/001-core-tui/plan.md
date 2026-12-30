# Plan técnico: Núcleo de la TUI

- **Feature ID**: 001-core-tui
- **Spec**: `specs/001-core-tui/spec.md`
- **Estado**: En revisión
- **Seguimiento**: implementación e integración root en curso; limitaciones y decisiones en `spec.md`. No cerrar este plan hasta QA PTY/terminal y validación del coordinador.
- **Fecha**: 2026-12-30
- **Constitución**: v0.1.0

## Resumen técnico

Aplicación Bubble Tea (Elm Architecture) con un modelo raíz que gestiona secciones, pila de pantallas modales, cabecera de estado, barra de ayuda, toasts y un coordinador de operaciones asíncronas. Los estilos se centralizan con Lip Gloss en `internal/ui`. El acceso al sistema queda detrás de `internal/backend.Backend`; esta feature introduce la interfaz, los modelos base y un backend falso para tests. El binario se compila estático con `CGO_ENABLED=0`.

## Arquitectura / estructura de archivos

```
cmd/wpa-tui/main.go            # flags, carga de config, creación de backend, arranque del programa
internal/app/
  model.go                     # RootModel: sección activa, cabecera, toasts, modal, estado global
  update.go                    # reducción de mensajes y teclas globales
  view.go                      # composición layout: header + contenido + help bar + overlays
  keys.go                      # definición central de keybindings y ayuda contextual
  commands.go                  # tea.Cmd para operaciones asíncronas y cancelación
  operations.go                # coordinador de operación única (idle/scanning/connecting/...)
  refresh.go                   # ciclo de vida del refresco automático de Networks
  profiles.go, settings.go      # adaptación de perfiles y persistencia de Settings
internal/ui/
  theme.go                     # paletas dark/light, NO_COLOR y modo ASCII
  styles.go                    # estilos Lip Gloss compartidos
  header.go, tabs.go, list.go, modal.go, progress.go, toast.go, textinput.go, layout.go
internal/app/screens/          # pantallas reales en archivos planos (networks.go, saved.go, etc.)
internal/backend/
  backend.go                   # interfaz Backend, Capabilities, modelos base
  errors.go                    # errores WPA-TUI-Exxx y presentación
  fake/backend.go, runner.go, connect.go, profiles.go # implementaciones deterministas
internal/config/config.go      # defaults y carga inicial (completa en 007)
internal/logging/logging.go    # buffer de logs acotado con redacción
```

- **Responsabilidades**:
  - `internal/app`: orquesta el estado de UI y traduce teclas en mensajes; no ejecuta comandos ni conoce rutas del sistema.
  - `internal/ui`: renderizado puro a partir del estado; sin lógica de sistema.
  - `internal/backend`: contrato y modelos; la UI solo depende de esta interfaz.
  - `internal/backend/fake`: permite probar carga, errores, progreso y cancelación sin tocar el sistema real.

## Decisiones

- **D-01 — Bubble Tea + Bubbles + Lip Gloss como pila TUI**
  - Motivo: modelo Elm probado, soporte de teclado, redimensionado, renderizado diferencial y tests de vistas; ya disponible en el entorno del autor (`bubbletea v1.3.10`, `bubbles v0.21.0`, `lipgloss v1.1.0`).
  - Alternativas consideradas: `tview` (descartada: modelo imperativo con más estado compartido y estilos acoplados); `tcell` directo (descartada: más código propio para componentes y foco); ANSI a mano (descartada: coste alto de terminal, entrada y redimensionado).
- **D-02 — Interfaz en inglés, documentación en español**
  - Motivo: cumple la petición del usuario y la convención de los repos del autor; el código y los identificadores van en inglés.
  - Alternativas consideradas: UI en español (descartada: requisito explícito de inglés).
- **D-03 — Un único modelo raíz con pila de modales y operación única**
  - Motivo: evita estados imposibles (dos conexiones a la vez) y simplifica el bloqueo de teclas conflictivas.
  - Alternativas consideradas: un modelo por pantalla sin coordinador (descartada: difícil garantizar serialización y cabecera coherente).
- **D-04 — Operaciones largas como `tea.Cmd` con `context.Context` cancelable**
  - Motivo: mantiene la UI receptiva y permite cancelar limpiamente; el backend recibe el contexto y hace rollback.
  - Alternativas consideradas: goroutines con canales propios (descartada: duplica el bucle de mensajes de Bubble Tea).
- **D-05 — Tema y capacidad de color detectados al arrancar**
  - Motivo: `NO_COLOR`/`--no-color` son estándar; el modo ASCII garantiza consolas sin UTF-8.
  - Alternativas consideradas: detectar color por `TERM` únicamente (descartada: falsos negativos en emuladores modernos).

## Contrato de datos / interfaces

- **Modelos base** (paquete `backend`):
  - `Capabilities`: qué operaciones soporta el backend (escaneo, WPA3, enterprise, IPv4 estática, IPv6, hostname, control de radio, control de servicios, diagnóstico).
  - `InterfaceInfo`: nombre, MAC, estado link, driver, IPs, conexión activa, señal.
  - `RadioState`: `on`, `soft-blocked`, `hard-blocked`.
  - `ConnectionState`: desconectado, conectando, conectado (SSID, IP, gateway, DNS, señal).
  - `OperationStatus`: etapa, subestado, progreso, mensaje, error.
- **Métodos del Backend implicados en 001**: `Detect`, `Capabilities`, `Interfaces`, `Status`, `Logs` (lectura del buffer propio). El resto se define en 002–006.
- **Errores**: formato `WPA-TUI-Exxx` con campos `Code`, `Title`, `Cause`, `Action`, `Technical` (oculto salvo `--debug`).
- **Archivos**: ninguno del sistema en esta feature; configuración de usuario se detalla en 007.
- **Compatibilidad**: `TERM=linux`, `xterm-256color`, `tmux-256color`, `screen-256color`, truecolor; `COLORTERM` informativo.

## Estrategia de pruebas

- **Automáticas** (`go test ./...`):
  - Transiciones de `RootModel` ante teclas globales, apertura/cierre de modales, confirmaciones con foco seguro.
  - Cancelación de operación en curso con `Esc`/`Ctrl+C` y restauración de estado `idle`.
  - Golden files de cabecera, barra de ayuda, diálogo de confirmación, progreso, toast y aviso de tamaño mínimo en 80×24, 60×18 y 120×40.
  - Matriz `NO_COLOR`/`--no-color`/`--ascii` y temas.
  - Modo solo lectura: ninguna tecla de mutación invoca al backend.
- **Manuales (QA)**: ejecutar en `kmscon`/TTY y en emulador; cambiar tamaño durante la ejecución; enviar `SIGINT`; comprobar restauración del terminal.
- **No cubierto por tests**: legibilidad percibida y estética en terminales reales.

## Riesgos y mitigaciones

| Riesgo | Probabilidad | Impacto | Mitigación |
| --- | --- | --- | --- |
| Parpadeo o layout roto al redimensionar | media | medio | Layout calculado por tamaño; golden tests en varios tamaños; evitar limpiar pantalla manualmente |
| Terminal queda en modo raw tras crash | baja | alto | `defer` de restauración + manejo de señales; test de pánico simulado |
| UI bloqueada por comando lento | media | alto | Todo comando vía `tea.Cmd` con timeout y contexto cancelable |
| Crecimiento del modelo raíz | media | medio | Secciones como componentes con su propio `Update`/`View`; estado compartido mínimo |

## Fases

1. **Setup**: `go.mod`, dependencias TUI, entrypoint mínimo, flags básicos.
2. **Pruebas**: tests de modelo, teclas, confirmaciones, cancelación y golden iniciales.
3. **Core**: `Backend` base, errores, coordinador de operaciones, logging con redacción.
4. **UI**: tema, componentes, layout, cabecera, pestañas, ayuda, toasts, modales, modo solo lectura.
5. **Integración**: backend falso con guiones, placeholders de secciones, documentación de UX.
6. **QA**: sesión manual en TTY y emulador; anotar resultados.
