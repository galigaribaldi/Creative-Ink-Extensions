# Creative-Ink-Extensions — Mapa, protocolo v0 y contratos

Diseño inicial del 2026-12-22 (arranque). §3 es el **contrato compartido** con el host de Creative-ink
(`creative-ink/internal/plugins/`): durante un sprint está congelado; se cambia entre sprints y se anota en §3.10.

## 1. Mapa de directorios (objetivo)

```
Creative-Ink-Extensions/
├── CLAUDE.md                     ← contexto y reglas para Claude
├── AGENTS.md                     ← instrucciones para Codex
├── .claude/settings.json         ← permisos de Claude
├── .claude/skills/codex-delegate/← encargo → codex exec → auditoría por sprint
├── .codex/config.toml            ← sandbox de Codex (workspace-write, sin red)
├── .codex/rules/default.rules    ← comandos prohibidos a Codex
├── .codex/roles/{sdk,git-extensions,qa-security}.md
├── docs/MAP.md                   ← este archivo
├── sdk/                          ← módulo github.com/galigaribaldi/Creative-Ink-Extensions/sdk (solo stdlib)
│   ├── protocol/                 ← tipos, métodos, códigos de error y límites del protocolo v0 (§3)
│   ├── manifest/                 ← tipos de extension.json, Load y Validate (§3.3)
│   ├── jsonrpc/                  ← framing Content-Length, Conn, peticiones, notificaciones, cancelación
│   ├── extension/                ← bucle para escribir una extensión: Run(ctx, Handlers)
│   ├── gitexec/                  ← ejecutor de git seguro compartido (§4.1); NO lo importa el host
│   └── fakehost/                 ← host falso en memoria para tests de extensiones (y del host)
└── extensions/
    ├── git/                      ← módulo …/extensions/git: "Git Default" (§4.2)
    │   ├── extension.json
    │   └── main.go, internal/…
    └── git-history/              ← módulo …/extensions/git-history ("Historial de Git"): blame, historial, revisiones (§4.3)
        ├── extension.json
        └── main.go, internal/…
```

**Módulos:** `sdk` es el único que importa Creative-ink. Cada extensión es un módulo aparte con
`require …/sdk v0.0.0` + `replace …/sdk => ../../sdk` (así compila sin `go.work` y siempre contra el SDK del mismo
commit). Directiva `go 1.26.0` en todos los módulos (la de Creative-ink).

**Instalada** (lo crea el host al instalar, §3.5):
```
<UserConfigDir>/creative-ink/plugins/<id>/
├── extension.json
└── bin/<GOOS>-<GOARCH>/<ejecutable>       ← p. ej. bin/darwin-arm64/creative-ink-git, bin/windows-amd64/creative-ink-git.exe, bin/darwin-universal/creative-ink-git
```

## 2. Paquetes del SDK
| Paquete | Lo importa | Qué contiene |
|---|---|---|
| `protocol` | host y extensiones | `const ProtocolVersion = 0`, nombres de método, structs de parámetros y resultados (§3.7), códigos de error (§3.8), límites (§3.1, §3.9), conjunto de iconos (§3.6) |
| `manifest` | host y extensiones | `Manifest`, `Load(dir)`, `Validate()`, `Executable(goos, goarch)`; ids reservados (§3.4) |
| `jsonrpc` | host y extensiones | `Conn` sobre `io.Reader`/`io.Writer`: `Call(ctx, method, params, result)`, `Notify`, `Handle`; framing; cancelación en los dos sentidos |
| `extension` | extensiones | `Run(ctx, Handlers) error`: `initialize`/`shutdown`/`exit`, despacho de métodos, `Host` para llamar a `window/*` y `view/didChange`, pánicos → `-32603` |
| `gitexec` | extensiones | `Runner` (§4.1). No lo importa el host |
| `fakehost` | tests | arranca los `Handlers` de una extensión en memoria (`io.Pipe`), hace de host y graba lo que la extensión pide |

## 3. Protocolo v0

### 3.1 Transporte
- **JSON-RPC 2.0** sobre stdin (host → extensión) y stdout (extensión → host), **framing de LSP**:
  `Content-Length: <n>\r\n\r\n<n bytes UTF-8 de JSON>`. Otras cabeceras se ignoran. Sin lotes (*batch*).
- **Límite de mensaje: 8 MiB** (`protocol.MaxMessageSize`), en los dos sentidos. Un `Content-Length` mayor, negativo o
  ausente es un error de protocolo: el receptor cierra la conexión (el host mata el proceso).
- **stderr**: registro libre en texto; el host guarda como mucho los últimos 256 KiB por extensión y nunca lo pinta
  como nada que no sea texto.
- Peticiones en los dos sentidos; respuestas en cualquier orden. Ids: números o textos, únicos por emisor.

### 3.2 Ciclo de vida
1. **Arranque perezoso.** El host lanza el ejecutable de `main` (con `cwd` = carpeta abierta y el entorno de §3.5)
   cuando se cumple un evento de `activation` (§3.3). **Un proceso por extensión y por ventana** (carpeta abierta).
2. `initialize` (petición, host → ext):
   ```json
   { "protocolVersion": 0,
     "host": { "name": "creative-ink", "version": "1.1.0" },
     "extension": { "id": "git", "version": "0.1.0", "dir": "<carpeta instalada>" },
     "workspace": { "root": "<ruta absoluta de la carpeta abierta>", "trust": "trusted|untrusted|restricted" },
     "granted": { "workspace": "read|write", "exec": ["git"], "network": true },
     "binaries": { "git": "<ruta absoluta resuelta por el host>" },
     "config": { "plugin.git.autoRefresh": true },
     "locale": "es" }
   ```
   Respuesta: `{ "protocolVersion": 0, "serverInfo": { "name": "…", "version": "…" } }`. Si la versión no coincide, la
   extensión responde el error `-32001` y el host la desactiva con un aviso.
3. `initialized` (notificación, host → ext). Antes de ella la extensión no llama al host.
4. Funcionamiento normal (§3.7).
5. `shutdown` (petición, host → ext; plazo 2 s): la extensión termina lo pendiente y responde `null`. Luego `exit`
   (notificación) y el host **cierra stdin**. Si el proceso no ha salido en 2 s más, el host mata el árbol
   (`system.KillTreeOnCancel`).
6. **Cierre de stdin sin `shutdown`** (el host se cerró o se colgó): la extensión cancela todo y sale con código 1.
7. **Caídas:** el host relanza con espera creciente; tras 3 caídas en 3 minutos, desactiva la extensión en esa ventana
   y lo dice (con el final de stderr disponible en `ci plugins info <id>`).

### 3.3 Manifiesto (`extension.json`)
```json
{ "manifestVersion": 0,
  "id": "git",
  "name": "Git Default",
  "version": "0.1.0",
  "publisher": "galigaribaldi",
  "description": "Control de código fuente con git: cambios, stage, commit, sincronizar y diff.",
  "protocolVersion": 0,
  "requires": { "creativeInk": ">=1.1.0" },
  "main": { "darwin/arm64": "bin/darwin-arm64/creative-ink-git",
            "darwin/amd64": "bin/darwin-amd64/creative-ink-git",
            "linux/amd64":  "bin/linux-amd64/creative-ink-git",
            "linux/arm64":  "bin/linux-arm64/creative-ink-git",
            "windows/amd64":"bin/windows-amd64/creative-ink-git.exe",
            "darwin/universal": "bin/darwin-universal/creative-ink-git" },
  "capabilities": { "workspace": "write", "exec": ["git"], "network": true },
  "activation": ["workspaceContains:.git", "onView:git.changes", "onCommand:git"],
  "contributes": {
    "views":       [ { "id": "git.changes", "title": "Control de código", "icon": "source-control",
                       "kind": "tree", "location": "sidebar",
                       "input": { "placeholder": "Mensaje (⌘Enter para commit)", "submitCommand": "git.commit" },
                       "titleActions": ["git.commit", "git.sync", "git.refresh"] } ],
    "commands":    [ { "id": "git.commit", "title": "Commit", "icon": "check",
                       "ci": { "name": "commit", "usage": "ci git commit", "description": "…" } } ],
    "decorations": [],
    "configuration": [ { "key": "plugin.git.autoRefresh", "type": "bool", "default": true,
                         "scopes": ["user"], "description": "…" } ]
  } }
```
- `main`: rutas **relativas** a la carpeta instalada, sin `..`, sin symlinks que salgan de ella. Claves `GOOS/GOARCH`
  y, en macOS, también `darwin/universal` (binario universal hecho con `lipo` al empaquetar). Se publican **las dos
  formas** (decisión 2026-12-23): el host elige la clave exacta `GOOS/GOARCH` y, si no está, `darwin/universal`.
- `decorations` (ejemplo en §4.3: `git-history.blame`, `kind: "line"`).
- `activation`: `onStartup`, `workspaceContains:<nombre en la raíz>`, `onView:<viewId>`, `onCommand:<extId>`
  (cualquier `ci <extId> …`), `onDecoration:<id>`.
- Comandos: `id` = `<extId>.<nombre>`; `ci.name` es el subcomando de `ci <extId> <name>`; los comandos sin `ci` solo
  existen como acciones de UI.
- `configuration`: tipos de `internal/config` del host (`bool`, `enum` con `values`, `string`, `list`); `scopes`
  ⊆ `["user","project"]`. Toda clave empieza por `plugin.<id>.`.

### 3.4 Ids y nombres reservados
`id`: `^[a-z][a-z0-9-]{1,31}$`. Reservados (comandos `ci` del host, actuales y previstos): `help`, `compile`, `clean`,
`config`, `trust`, `guide`, `status`, `terminal`, `templates`, `plugins`, `ci`, `creative-ink`, `core`, `system`.
El host mantiene la lista definitiva (H1); `manifest.Validate` usa la copia del SDK.

### 3.5 Capacidades, consentimiento y entorno
| Capacidad | Valores | Qué concede el host |
|---|---|---|
| `workspace` | `none`, `read`, `write` | `workspace.root` en `initialize`; con `write`, la extensión puede crear/cambiar archivos del proyecto (git lo hace) |
| `exec` | lista de nombres de binario (`git`) | el host resuelve cada uno con `system.FindBinary` y pasa su ruta absoluta en `binaries`; nada más |
| `network` | `true`/`false` | declaración (git push/pull usan la red) |
- **Orígenes de instalación** (decisión 2026-12-23): **los dos**, carpeta o zip local y URL `https://`. La vía
  **predeterminada es la consola**: `ci plugins install <carpeta|zip|https-URL>` en la Terminal CI (una UI de
  instalación puede llegar después y usaría el mismo código). Una URL se descarga a una carpeta temporal y sigue el
  mismo camino que un zip local (extracción segura, validación, consentimiento); la firma sigue abierta (§7).
- **Al instalar**, el host muestra nombre, editor, versión y capacidades en texto plano; el
  usuario acepta o no. Se guarda en la configuración **del usuario** el consentimiento ligado al **SHA-256 del
  manifiesto y del ejecutable**; si cambian (actualización), se vuelve a preguntar.
- **No es un sandbox:** el proceso corre con los permisos del usuario. El host solo garantiza lo que pasa por él
  (UI, rutas de binarios, raíz del proyecto, configuración).
- **Entorno del proceso:** el del host + `ToolPATH()`, sin variables `GIT_*` de control de repositorio (lista en
  CLAUDE.md), `CREATIVE_INK_EXTENSION=<id>`. `cwd` = carpeta abierta. En Unix, mismo grupo de procesos que lance
  `KillTreeOnCancel`; en Windows, `taskkill /T` (o Job Object).
- **Las extensiones se cargan siempre del directorio del usuario**, nunca de un proyecto (decisión 5 del 2026-11-08).

### 3.6 Contribuciones declarativas (UI)
**Vistas** (`kind: "list"|"tree"`, `location: "sidebar"` en v0). El host pide los elementos:
```json
// view/getChildren (host → ext)  { "viewId": "git.changes", "parentId": null }
// resultado:
{ "title": "Control de código", "description": "main ↑1 ↓0",
  "items": [ { "id": "staged", "label": "Cambios preparados", "description": "2",
               "icon": "folder", "collapsible": "expanded",
               "actions": ["git.unstageAll"] },
             { "id": "f:informe.tex", "parentId": "staged", "label": "informe.tex", "description": "capitulos",
               "tooltip": "capitulos/informe.tex — Modificado", "icon": "file", "badge": "M", "tone": "modified",
               "command": "git.openDiff", "actions": ["git.unstage"],
               "data": { "path": "capitulos/informe.tex", "area": "index" } } ],
  "message": null }
```
- Todo es **texto plano** (`label`, `description`, `tooltip`, `badge` ≤ 2 caracteres, `message` para vista vacía).
- `icon`: un nombre del conjunto fijo del host: `file`, `folder`, `source-control`, `check`, `sync`, `refresh`, `add`,
  `remove`, `diff`, `history`, `commit`, `branch`, `tag`, `warning`, `error`, `info`, `terminal`, `eye`. Un nombre
  desconocido se pinta como `file`.
- `tone`: `added`, `modified`, `deleted`, `renamed`, `untracked`, `conflict`, `ignored`, `default` (colores del host).
- `collapsible`: `none`, `collapsed`, `expanded`. `command`: acción al hacer clic. `actions`: botones del elemento.
- `data`: JSON opaco (≤ 4 KiB) que el host devuelve sin tocar en `command/execute`. **La extensión lo revalida.**
- `input` (opcional en la vista): caja de texto encima de la vista; su texto va en `command/execute.input` del
  `submitCommand`. El host no la guarda en disco.
- `view/didChange` (notificación, ext → host) `{ "viewId", "itemId"? }`: el host vuelve a pedir los hijos (con
  debounce). Sin `itemId`, la vista entera.

**Decoraciones de línea** (`decorations/line`, host → ext): bajo demanda al cambiar la línea del cursor (debounce del
host ~300 ms, solo con el editor quieto).
```json
// params
{ "decorationId": "git-history.blame", "path": "capitulos/informe.tex", "version": 17,
  "text": "…(solo si esta versión no se mandó ya a esta extensión)…", "lines": [41] }
// resultado
{ "items": [ { "line": 41, "text": "Ana, hace 3 días • corrige tabla", "tooltip": "…", "command": "git-history.openCommit",
               "data": { "commit": "<sha>" } } ] }
```
`path` es relativa a la carpeta abierta; `line` empieza en 0. Si la extensión no tiene en caché esa `version`, responde
`-32004` y el host repite con `text`. El host pinta `text` atenuado al final de la línea (widget de CodeMirror), nunca
como HTML.

**Abrir texto o diff de solo lectura** (ext → host):
- `window/showText` `{ "title", "text", "language"?: "latex|bibtex|plain|diff" }`
- `window/showDiff` `{ "title", "left": { "title", "text" }, "right": { "title", "text" }, "language"? }` → el host
  lo pinta con `@codemirror/merge`.
Pestañas de **solo lectura**, sin archivo detrás: nunca se autoguardan ni se asocian a una ruta. Cada texto ≤ 8 MiB
(si no cabe, la extensión manda un mensaje en vez del diff).

**Comandos `ci <ext> …`**: el host los registra desde el manifiesto (aparecen en `ci help`, `ci guide` y el Tab). Al
escribir `ci git status`, el host manda `command/execute` con `source: "ci"` y `argv` (las palabras tras el nombre,
con las comillas ya resueltas). La extensión responde `output` (líneas de texto plano) y el host las pinta en la
Terminal CI.

### 3.7 Métodos
| Método | Tipo | Sentido | Params → resultado |
|---|---|---|---|
| `initialize` | petición | host → ext | §3.2 → `{protocolVersion, serverInfo}` |
| `initialized` | notificación | host → ext | `{}` |
| `shutdown` | petición | host → ext | `null` → `null` |
| `exit` | notificación | host → ext | `{}` |
| `$/cancelRequest` | notificación | ambos | `{id}` |
| `$/progress` | notificación | ext → host | `{token, title?, message?, percent?, done?}` (`token` = `progressToken` de la petición) |
| `workspace/didChangeTrust` | notificación | host → ext | `{trust}` |
| `workspace/didChangeConfiguration` | notificación | host → ext | `{config}` (todas las claves `plugin.<id>.*` resueltas por capas) |
| `workspace/didChangeFiles` | notificación | host → ext | `{paths: [relativas], git: bool}` (debounce; `git: true` si cambió `.git/HEAD`, `index` o `refs`) |
| `editor/didChangeActive` | notificación | host → ext | `{path?, line?}` (documento activo y línea, con debounce; `path` nulo si no hay) |
| `view/getChildren` | petición | host → ext | `{viewId, parentId?}` → §3.6 |
| `view/didChange` | notificación | ext → host | `{viewId, itemId?}` |
| `decorations/line` | petición | host → ext | §3.6 |
| `command/execute` | petición | host → ext | `{command, source: "ui"|"ci", argv?, data?, input?, progressToken?}` → `{output?: [{text, kind: "info"|"error"|"success"}], refresh?: [viewId]}` |
| `window/showText` | petición | ext → host | §3.6 → `null` |
| `window/showDiff` | petición | ext → host | §3.6 → `null` |
| `window/showMessage` | petición | ext → host | `{type: "info"|"warning"|"error", message, actions?: [{id, title}]}` → `{action: id|null}` |
| `window/openTerminal` | petición | ext → host | `{reason}` → `{opened: bool}`: el host pregunta y abre la Terminal PTY en la carpeta **sin escribir nada** |
| `window/logMessage` | notificación | ext → host | `{type, message}` (al registro de la extensión) |

### 3.8 Errores
Códigos JSON-RPC estándar (`-32700` parse, `-32600` petición inválida, `-32601` método desconocido, `-32602`
parámetros, `-32603` interno) y `-32800` *RequestCancelled* (LSP). Propios del protocolo (`-32000…-32099`):
| Código | Nombre | Cuándo |
|---|---|---|
| `-32001` | `ProtocolVersionMismatch` | `initialize` con otra `protocolVersion` |
| `-32002` | `CapabilityDenied` | la operación necesita una capacidad no concedida |
| `-32003` | `NotTrusted` | la operación ejecutaría código del repositorio y la carpeta no es `trusted` |
| `-32004` | `TextRequired` | `decorations/line` sin `text` y sin esa versión en caché |
| `-32005` | `InvalidPath` | ruta fuera de la raíz o inválida |
| `-32006` | `ToolFailed` | el binario externo falló; `data: {tool, exitCode, stderr (≤ 4 KiB, texto)}` |
| `-32007` | `NeedsTerminal` | hace falta la terminal (credenciales, upstream, no fast-forward); el host ofrece "Abrir terminal" |
`message` siempre en español y apto para mostrarse tal cual (texto plano).

### 3.9 Timeouts y cancelación
| Petición | Plazo del host | Al vencer |
|---|---|---|
| `initialize` | 10 s | mata el árbol, cuenta como caída |
| `shutdown` | 2 s (+2 s tras cerrar stdin) | mata el árbol |
| `view/getChildren`, `decorations/line` | 10 s | `$/cancelRequest`; la vista muestra un aviso |
| `command/execute` | 30 s; **10 min** si la petición lleva `progressToken` y llega `$/progress` al menos cada 30 s | `$/cancelRequest`; si en 2 s no responde, mata el árbol y relanza |
| `window/*` (ext → host) | sin plazo (esperan al usuario); la extensión puede cancelarlas | — |
- El usuario puede cancelar desde la UI o con Ctrl+C en la Terminal CI → `$/cancelRequest`.
- En la extensión, cancelar = cancelar el `context` del manejador → `exec.CommandContext` termina git (`WaitDelay` 2 s)
  → responde `-32800`. Cerrar stdin cancela todo. **El árbol entero** (ssh, ayudantes de credenciales) solo lo mata
  el host con `system.KillTreeOnCancel`.

### 3.10 Registro de cambios del protocolo
| Fecha | `protocolVersion` | Cambio | Sprint |
|---|---|---|---|
| 2026-12-22 | 0 | Diseño inicial (este documento) | E0 (arranque) |
| 2026-12-23 | 0 | Decisiones del usuario: `darwin/universal` en `main`, instalación por URL, filtro de confianza (`-32003` en más operaciones), `gitlens` → `git-history`. Sin código todavía: no sube la versión | E0 |

## 4. Contratos

### 4.1 `sdk/gitexec` (API propuesta para E1)
```go
type Runner struct {
    Git     string        // binaries.git de initialize (absoluta); vacía → error, nunca PATH
    Root    string        // raíz del repositorio (rev-parse --show-toplevel), absoluta y limpia
    Trust   protocol.Trust// "trusted" permite hooks; lo demás → -c core.hooksPath=os.DevNull
    Timeout time.Duration // por defecto 30 s; además del context
    MaxOutput int64       // por defecto 64 MiB de stdout; más → error
}
type Cmd struct {
    Args  []string  // subcomando y banderas CONSTANTES, p. ej. {"status", "--porcelain=v1", "-z", "-uall", "--branch"}
    Paths []string  // relativas a Root; se validan (ValidatePath) y van tras "--"
    Stdin io.Reader // mensaje de commit, texto del editor para blame
}
type Result struct { Stdout, Stderr []byte; ExitCode int }

func Discover(ctx context.Context, git, dir string) (root string, err error) // rev-parse --show-toplevel (sin hooks)
func (r *Runner) Run(ctx context.Context, c Cmd) (Result, error)
func ValidatePath(root, rel string) (string, error)  // limpia, rechaza absolutas, "..", NUL, symlinks fuera, "C:"
func ValidateRevision(s string) error                 // ^[0-9a-f]{40}$ | ^[0-9a-f]{64}$
```
`Run` construye: `git -c core.fsmonitor=false -c core.quotePath=false [-c core.hooksPath=<DevNull>] --no-pager
--literal-pathspecs <Args…> [--no-ext-diff --no-textconv si el subcomando es diff/show/log/blame/diff-tree] -- <Paths…>`
(el `--` solo si hay `Paths`, o siempre en los subcomandos que lo admiten). `Dir = Root`. Entorno: el del proceso,
sin las `GIT_*` de CLAUDE.md, con `GIT_TERMINAL_PROMPT=0`. Subcomandos permitidos (lista blanca): `status`, `diff`,
`diff-tree`, `show`, `log`, `blame`, `rev-parse`, `ls-files`, `add`, `restore`, `rm` (solo con `--cached`), `commit`,
`pull`, `push`, `init`, `config` (solo `--get`/`--get-regexp`/`--list` de lectura).

**Filtro de confianza del `.git/config` local (decisión 2026-12-23).** Si `Trust` no es `trusted`, antes del primer
`Run` (y otra vez si cambia `.git/config`, `workspace/didChangeFiles` con `git: true`) `gitexec` lee
`config --local --no-includes --name-only --list` (y `--worktree` si `extensions.worktreeConfig` está activo). Claves
**peligrosas** (sin distinguir mayúsculas): `filter.*`, `core.sshCommand`, `core.askPass`, `core.gitProxy`,
`core.alternateRefsCommand`, `credential.*`, `gpg.*`, `commit.gpgSign`, `tag.gpgSign`, `remote.*.uploadpack`,
`remote.*.receivepack`, `protocol.*`, `include.*`, `includeIf.*` y `extensions.worktreeConfig`. Si hay alguna:
- se permiten solo los subcomandos que no pueden ejecutarlas: `rev-parse`, `log`, `show` (sin `--textconv`),
  `diff-tree`, `ls-files` y la lectura de `config`;
- todo lo demás (`status`, `blame --contents`, `diff`, `add`, `restore`, `rm --cached`, `commit`, `pull`, `push`)
  devuelve `NotTrusted` (`-32003`) con un mensaje que nombra las claves y dice cómo confiar (`ci trust add`);
- al pasar a `trusted` (`workspace/didChangeTrust`) se levanta el bloqueo.
Un clon normal no trae `.git/config`, así que en la práctica afecta a carpetas copiadas o descomprimidas. `Discover`
(`rev-parse --show-toplevel`) siempre está permitido. La configuración global y del sistema del usuario no se filtra
(es suya).

### 4.2 Extensión `git` ("Git Default", como Source Control de VS Code)
**Capacidades:** `workspace: write`, `exec: ["git"]`, `network: true`. **Activación:** `workspaceContains:.git`,
`onView:git.changes`, `onCommand:git`.

| Función | git (vía `gitexec`) | UI |
|---|---|---|
| Estado | `status --porcelain=v1 -z -uall --branch` | vista `git.changes`: grupos "Conflictos", "Cambios preparados", "Cambios", "Sin seguimiento"; descripción de la vista = rama y ↑↓ |
| Stage | `add -- <rutas>` | acción `git.stage` en elementos y `git.stageAll` en el grupo |
| Unstage | `restore --staged -- <rutas>`; sin HEAD: `rm --cached -- <rutas>` | `git.unstage`, `git.unstageAll` |
| Commit | `commit -F -` (mensaje por stdin; vacío → error sin llamar a git) | caja `input` de la vista + `git.commit`; `ci git commit "<mensaje>"` |
| Sync | `pull --ff-only` y, si va bien, `push` | `git.sync` con `$/progress`; credenciales, sin upstream o no ff → `-32007` |
| Diff (decidido 2026-12-23: siempre contra HEAD) | "Cambios" y "Sin seguimiento": HEAD ↔ disco; "Preparados": HEAD ↔ índice. Izquierda `show HEAD:./<ruta>` (vacía si no existe en HEAD o no hay HEAD); derecha: el archivo del disco o `show :./<ruta>` | clic en un archivo → `window/showDiff` |
| `ci git init` | `init` **sin `-b`** (respeta `init.defaultBranch` del usuario; decidido 2026-12-23) en la carpeta abierta (falla si ya está dentro de un repositorio) y `.gitignore` de LaTeX con `O_CREATE\|O_EXCL` (si existe, no se toca y se dice) | solo Terminal CI |
| Refrescar | `workspace/didChangeFiles` (debounce) y `git.refresh` | `view/didChange` |

Comandos `ci`: `ci git status`, `ci git init`, `ci git stage <ruta>…`, `ci git unstage <ruta>…`,
`ci git commit "<mensaje>"`, `ci git sync`, `ci git diff <ruta>`. Las rutas de `ci` son relativas a la carpeta abierta
y se convierten a relativas a la raíz del repositorio antes de validarlas.
**Fuera de v0:** descartar cambios (destructivo), ramas, stash, resolver conflictos, submódulos.

### 4.3 Extensión `git-history` ("Historial de Git": blame, historial y revisiones; solo lectura)
Antes `gitlens` (nombre de un producto de terceros): renombrada el 2026-12-23, **misma funcionalidad**. Comandos
`ci git-history …`, claves `plugin.git-history.*`, binario `creative-ink-git-history`. Con el filtro de confianza (§4.1)
activo, el blame no está disponible; el historial y el navegador de revisiones, sí.

**Capacidades:** `workspace: read`, `exec: ["git"]`, `network: false`. **Activación:** `workspaceContains:.git`,
`onDecoration:git-history.blame`, `onView:git-history.history`, `onView:git-history.revisions`.

| Función | git (vía `gitexec`) | UI |
|---|---|---|
| Blame de la línea actual | `blame --incremental --contents - -- <ruta>` con el texto del editor por stdin; caché por (ruta, SHA-256 del texto, HEAD); las líneas nuevas salen como "Sin commit" | `decorations/line` (`git-history.blame`) |
| Historial del archivo activo | `log -z --follow --format=%H%x1f%P%x1f%an%x1f%ae%x1f%at%x1f%s --name-status -- <ruta>`, páginas de 50 (`--max-count`, `--skip`) | vista lista `git-history.history` (sigue a `editor/didChangeActive`) |
| Abrir una revisión del archivo | `show <sha>^:./<ruta-antes>` y `show <sha>:./<ruta>` (rutas de `--name-status`, por los renombrados; commit raíz: izquierda vacía) | `window/showDiff` |
| Navegador de revisiones | `log -z --format=… --max-count=50 --skip=N` de HEAD; al expandir: `diff-tree --root -r -z -M --name-status <sha>` | vista árbol `git-history.revisions`: commits → archivos → diff |
| Detalle de un commit | `show --no-patch --format=… <sha>` | `window/showText` |
Solo hashes completos que salieron de git (`ValidateRevision`). Nada escribe en el repositorio.

## 5. Coordinación con Creative-ink

### 5.1 Plan por sprints
**Ids independientes, ligados por sprint (decisión 2026-12-23).** Este repositorio numera sus sprints `E<n>`;
Creative-ink conserva los suyos `S<n>`. Ninguno renumera al otro. El vínculo se escribe en dos sitios y nada más:
- en la columna **"Vínculo"** de esta tabla (`E1 ↔ S4`), que rellena el programador al planificar;
- en la columna **"Sprint"** del buzón (§6), con la forma `E<n> ↔ S<m>`: el `E` dice cuándo entrega este
  repositorio el SDK que hace falta y el `S`, cuándo lo implementa el host.
Un `E<n>` puede vincularse con varios `S<m>` (o al revés). El **cierre de un `E<n>`** es el punto de
sincronización: auditoría (§5.2), commit fijo nuevo (§5.3) y aviso a Creative-ink de las `H<n>` vinculadas, que pasan
a `en curso (S<m>)`. Los encargos de Codex llevan el `E` en el id (`E1-03-sdk`).

| Sprint | Vínculo | Este repositorio | Creative-ink (host) |
|---|---|---|---|
| **E0** | — | ✅ Gobierno y diseño del protocolo v0 (este documento) | Lee el buzón; planifica H1–H16 |
| **E1** | `E1 ↔ S?` | `DEV-feat-SDK-protocolo`: `protocol`, `manifest`, `jsonrpc`, `extension`, `fakehost`, `gitexec` (con el filtro de confianza) + tests | H1–H7, H15, H16 (descubrimiento, instalación, ciclo de vida, transporte, timeouts, entorno, confianza, commit fijo) |
| **E2** | `E2 ↔ S?` | `extensions/git` | H8, H10–H14 (vistas, diff, `ci <ext>`, claves, mensajes y terminal, eventos) |
| **E3** | `E3 ↔ S?` | `extensions/git-history` | H9 (decoraciones de línea) |
| **E4** | `E4 ↔ S?` | Empaquetado por SO (binarios por arquitectura y universal de macOS), instalación por consola desde carpeta, zip y URL de punta a punta, auditoría cruzada | Integración en `main` de los dos |

### 5.2 Auditoría
Al cerrar cada sprint (skill `codex-delegate` §4): `gofmt`/`vet` (darwin, linux, windows)/`test -race` en cada
módulo, segunda opinión `codex exec -s read-only` (rol `qa-security`) y lectura de lo delicado por Claude. Después,
**Creative-ink audita este rango** desde su repositorio y, si todo va bien, se avanza el commit fijo.

### 5.3 Commit fijo del SDK (lo hace el programador)
Creative-ink nunca compila contra este árbol vivo. Desde `Personal_Documents/`:
```bash
# Una vez (tras el primer cierre de sprint con SDK):
git -C Creative-Ink-Extensions worktree add --detach ../Creative-Ink-Extensions-pin <commit>
# En Creative-Ink/creative-ink/go.work (ignorado), añadir a `use`:
#     ../../Creative-Ink-Extensions-pin/sdk
# Al cerrar cada sprint, avanzarlo:
git -C Creative-Ink-Extensions-pin checkout --detach <commit nuevo>
```
Nadie edita el *worktree* fijo. Anota el commit en `CLAUDE.md` ("Trabajo entre repositorios", punto 3) y en el MAP de
Creative-ink. Commit fijo actual: **ninguno**.

## 6. Buzón: solicitudes a Creative-ink
Lo escribe solo este repositorio; Creative-ink lo lee, lo incorpora a su MAP §4.6 ("Paso 5 — Host de plugins") y
responde con el id. Estado: `abierta` → `en curso (sprint)` → `entregada (commit)` → `verificada` (tras la auditoría).

| Id | Sprint | Solicitud | Estado |
|----|--------|-----------|--------|
| H1 | E1 ↔ S? | **Descubrimiento y manifiesto:** leer `<UserConfigDir>/creative-ink/plugins/*/extension.json` (nunca de un proyecto ni del repositorio central) con `sdk/manifest.Load`/`Validate`; rechazar ids reservados o repetidos y `main` fuera de la carpeta o con symlinks que salgan; elegir el ejecutable por `GOOS/GOARCH` exacto y, en macOS, si no está, `darwin/universal`; `ci plugins list` e `info <id>` | abierta |
| H2 | E1 ↔ S? | **Instalación y consentimiento:** por consola (vía predeterminada) `ci plugins install <carpeta\|zip\|https-URL>`; una URL se descarga a una carpeta temporal (solo `https://`, sin usuario ni contraseña, tamaño acotado, `http.ProxyFromEnvironment`) y sigue el camino del zip (extracción segura, sin symlinks), mostrar capacidades en texto plano y pedir aceptación; guardar en la capa del usuario el consentimiento ligado al SHA-256 del manifiesto y del ejecutable (si cambian, volver a preguntar); `ci plugins remove\|enable\|disable <id>`; comprobar `requires.creativeInk` | abierta |
| H3 | E1 ↔ S? | **Ciclo de vida (§3.2):** activación perezosa por `activation`, un proceso por extensión y ventana, `initialize`/`initialized`/`shutdown`/`exit`, cierre de stdin, relanzar con espera y desactivar tras 3 caídas en 3 min; stderr acotado a 256 KiB | abierta |
| H4 | E1 ↔ S? | **Transporte y versión (§3.1, §3.10):** `sdk/jsonrpc` con `Content-Length` y límite de 8 MiB; `protocolVersion` exacto (`0`); con otro valor, desactivar con aviso claro | abierta |
| H5 | E1 ↔ S? | **Timeouts y cancelación (§3.9):** plazos por método, `$/cancelRequest` desde la UI y con Ctrl+C en la Terminal CI, y **`system.KillTreeOnCancel`** sobre el proceso de la extensión (árbol entero: git, ssh, ayudantes de credenciales); en Windows, `taskkill /T` o Job Object | abierta |
| H6 | E1 ↔ S? | **Entorno y binarios (§3.5):** `cwd` = carpeta abierta; entorno con `ToolPATH()` y sin `GIT_DIR`/`GIT_WORK_TREE`/`GIT_INDEX_FILE`/`GIT_CONFIG_PARAMETERS`/`GIT_CONFIG_COUNT`/`GIT_EXTERNAL_DIFF`/`GIT_EXEC_PATH`; resolver con `system.FindBinary` **solo** los binarios de `capabilities.exec` aceptados y pasarlos en `binaries` | abierta |
| H7 | E1 ↔ S? | **Estado de confianza:** `workspace.trust` (`trusted\|untrusted\|restricted`, de `core.GetTrustStatus`) en `initialize` y `workspace/didChangeTrust` tras `TrustProject`/`UntrustProject`/`ci trust` | abierta |
| H8 | E2 ↔ S? | **Vistas lista/árbol (§3.6):** panel en la Sidebar con icono en la ActionBar, `view/getChildren` perezoso, `view/didChange` con debounce, caja `input` (no se guarda), acciones de título y de elemento, `data` opaco devuelto sin tocar, iconos y tonos del conjunto fijo, **solo texto plano** (nada de `{@html}`) | abierta |
| H9 | E3 ↔ S? | **Decoraciones de línea (§3.6):** `decorations/line` al cambiar la línea del cursor (debounce ~300 ms, editor quieto), `text` solo si esa versión no se mandó ya (y reintento tras `-32004`), widget atenuado de CodeMirror al final de la línea con tooltip de texto plano y clic → `command/execute` | abierta |
| H10 | E2 ↔ S? | **Texto y diff de solo lectura:** `window/showText` y `window/showDiff` con `@codemirror/merge` en pestañas sin archivo detrás (nunca autoguardadas ni asociadas a una ruta), límite de 8 MiB | abierta |
| H11 | E2 ↔ S? | **Comandos `ci <ext> …`:** registrar los `commands[].ci` del manifiesto en el registro de `internal/ci` (help, guide, Tab), `command/execute` con `source: "ci"` y `argv` ya sin comillas, salida pintada como texto plano con su `kind`, `progressToken`/`$/progress` y Ctrl+C | abierta |
| H12 | E2 ↔ S? | **Claves `plugin.<id>.*`:** registrar en `internal/config` las `configuration` del manifiesto (tipos y `scopes`; `ci config` las ve), mandar los valores en `initialize` y `workspace/didChangeConfiguration` al cambiar | abierta |
| H13 | E2 ↔ S? | **Mensajes y terminal:** `window/showMessage` con acciones; `window/openTerminal` (y la acción de `-32007`) pregunta y abre la **Terminal PTY** en la carpeta abierta **sin escribir nada en ella** | abierta |
| H14 | E2 ↔ S? | **Eventos:** `workspace/didChangeFiles` desde fsnotify (debounce) con `git: true` al cambiar `.git/HEAD`, `.git/index` o `.git/refs` (vigilando solo esos archivos, respetando los límites de kqueue) y al guardar; `editor/didChangeActive` con documento y línea (debounce) | abierta |
| H15 | E1 ↔ S? | **Commit fijo del SDK (§5.3):** `../../Creative-Ink-Extensions-pin/sdk` en el `go.work` de `creative-ink/`; el host solo importa `protocol`, `manifest`, `jsonrpc` y `fakehost` (nunca `gitexec`) | abierta |
| H16 | E1 ↔ S? | **Ids reservados (§3.4):** mantener la lista de nombres de `ci` del host y avisar aquí cuando añada uno (para copiarlo a `sdk/manifest`) | abierta |

## 7. Decisiones del usuario (2026-12-23) y dudas abiertas

### Decisiones (respuestas a las dudas del arranque)
1. **Filtro de confianza del `.git/config` local:** sí (§4.1).
2. **Diff siempre contra HEAD:** "Cambios" HEAD ↔ disco; "Preparados" HEAD ↔ índice (§4.2).
3. **`ci git init` sin `-b`** (§4.2).
4. **macOS: las dos formas**, binarios por arquitectura y universal; el host prefiere el exacto (§3.3).
5. **Instalación: las dos vías**, local (carpeta o zip) y URL; la **predeterminada es la consola** (§3.5, H2).
6. **`gitlens` → `git-history`** ("Historial de Git"), con la misma funcionalidad (§4.3). El nombre puede cambiar
   otra vez antes de E3 sin tocar el protocolo.
7. **Sprints con ids independientes** (`E<n>` aquí, `S<n>` en Creative-ink), ligados por la columna "Vínculo" y el
   buzón (§5.1).

### Dudas abiertas
1. **Firma de las extensiones** (sobre todo las instaladas desde una URL): ¿Ed25519 obligatoria para las oficiales,
   como el catálogo de Memorandum-tex? ¿Y las de terceros, "sin firma" con aviso?
2. **Licencia** del SDK y de las extensiones (en Creative-ink sigue pendiente).
3. **Las capacidades no son un sandbox** (§3.5): el proceso corre con los permisos del usuario. ¿Aceptable para la v1?
4. **Interpretación de las decisiones 4 y 5:** entendí "ambos" como "publicar las dos formas" (4) y "aceptar los dos
   orígenes" (5), y "predeterminada desde consola" como que la instalación se hace por `ci plugins install` (una UI
   llegaría después). Si querías decir otra cosa (p. ej. que por defecto se instala desde una carpeta local), dilo y
   se ajusta antes de E1.
