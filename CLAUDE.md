# Creative-Ink-Extensions — Contexto para Claude

SDK y extensiones oficiales de **Creative-ink** (editor LaTeX de escritorio, Go + Wails v2 + Svelte 5, en
`/Users/hcabrera/Documents/Personal_Documents/Creative-Ink`). Este es el **"Repo de extensiones"**: el host de
plugins vive en Creative-ink (`creative-ink/internal/plugins/`); aquí viven el SDK que lo comparte y las extensiones.

Mapa de directorios, protocolo v0, contratos de las extensiones y buzón de solicitudes: @docs/MAP.md

## Stack
- **Go solo** en la v1 (decisión 2026-12-22). Un binario por sistema operativo y arquitectura (macOS, Linux, Windows).
- **`sdk/`**: módulo Go **sin dependencias externas** (solo la biblioteca estándar), porque Creative-ink lo importa.
  Paquetes previstos: `protocol` (tipos y métodos v0), `manifest` (manifiesto y validación), `jsonrpc` (transporte),
  `extension` (bucle JSON-RPC para escribir una extensión), `gitexec` (ejecutor de git seguro) y `fakehost` (host
  falso para tests).
- **`extensions/<id>/`**: un módulo Go y un binario por extensión (`git`, `git-history`). Dependen del SDK con un
  `replace … => ../../sdk` en su `go.mod`.
- **Protocolo:** JSON-RPC 2.0 por stdin/stdout, al estilo LSP. UI **declarativa**: la extensión manda datos y
  Creative-ink los pinta con sus propios componentes.

## Decisiones del usuario (2026-12-22)
1. **Modelo de plugins:** procesos externos que hablan JSON-RPC 2.0 por stdio. La UI es **declarativa**: vistas de
   lista o árbol con acciones, decoraciones de línea, "abrir un texto de solo lectura o un diff de dos textos",
   comandos `ci <ext> …` y claves `plugin.<id>.*`.
   - **NUNCA** se carga JS, HTML, CSS ni SVG de una extensión en el WebView: tendría acceso a todos los bindings,
     incluidos `RunTerminalCommand` y `WriteShell`, que ejecutan comandos arbitrarios. Todo texto que manda una
     extensión es **texto plano**.
   - Un **manifiesto** declara las contribuciones y las capacidades (leer o escribir en el proyecto, ejecutar binarios
     concretos como `git`, red). El usuario las acepta al instalar.
   - Instalación **solo por usuario**, en `<UserConfigDir>/creative-ink/plugins` (MAP de Creative-ink §4.6, decisión
     5: nunca en un repositorio ni en un proyecto compartido).
   - El **host** está en Creative-ink (`internal/plugins/`): descubrimiento, ciclo de vida, timeouts y cancelación con
     `system.KillTreeOnCancel`.
2. **Lenguaje:** solo Go en la v1.
3. **Gobierno:** este repositorio tiene su propio `CLAUDE.md`, `AGENTS.md`, `.claude/` y `.codex/`. Claude orquesta y
   audita; Codex desarrolla. Rigen las mismas reglas que en Creative-ink (abajo).

## Agentes de Codex
**Codex escribe el código; Claude y el programador lo auditan.**
- **`AGENTS.md`** (raíz): instrucciones de Codex. Las fuentes de verdad son este archivo y `docs/MAP.md`.
  Incluye los comandos prohibidos, los archivos que Codex no toca (`go.mod`/`go.sum`, `.claude/`, `.codex/`,
  `CLAUDE.md`, `AGENTS.md`, la sección del protocolo de MAP), la verificación permitida y el formato del informe final
  (con un commit propuesto sin atribución).
- **`.codex/config.toml`**: `workspace-write`, sin red, `model_reasoning_effort = "medium"`,
  `GOFLAGS=-mod=readonly`, `GOPROXY=off`, `GIT_TERMINAL_PROMPT=0`. Solo se carga si el proyecto es de confianza
  en `~/.codex/config.toml`.
- **`.codex/rules/default.rules`**: `prefix_rule … forbidden` para git que escribe, instaladores, `go mod`/`go work`,
  red y borrado. Se comprueba con `codex execpolicy check --rules .codex/rules/default.rules <comando>`.
- **Tres roles (`.codex/roles/`)**: `sdk` (`sdk/**`), `git-extensions` (`extensions/**`) y `qa-security` (solo
  `*_test.go` y `testdata/`; informa los bugs con un test y `t.Skip("BUG: …")`, y una tabla de hallazgos).
- **Flujo (skill `codex-delegate`)**: encargo en `.codex/tasks/<id>.md` → `codex exec -s workspace-write -C "$PWD"
  -o .codex/reports/<id>.md "…"` en segundo plano → comprobación barata por tarea (informe y `git diff --stat`) → el
  programador hace el commit → **auditoría completa al cerrar el sprint**. `.codex/tasks/` y `.codex/reports/` están
  en `.gitignore`.
- **Nunca**: `--dangerously-bypass-approvals-and-sandbox`, `-s danger-full-access`, `codex cloud` ni `codex apply`
  (denegados en `.claude/settings.json`). Para revisar con criterio propio: `codex exec -s read-only`.

## Trabajo entre repositorios y sprints (adaptado el 2026-12-22)
El protocolo y el manifiesto son un **contrato compartido**: el host vive en Creative-ink y el SDK, aquí.
1. **Un escritor por repositorio.** Aquí escriben Claude y el Codex de este repositorio. **Nunca** se escribe en
   Creative-ink (ni en `../Creative-Ink-Extensions-pin` ni en Memorandum-tex). El Claude de Creative-ink nunca
   escribe aquí. Creative-ink se lee con
   `git -C /Users/hcabrera/Documents/Personal_Documents/Creative-Ink log|status|diff --stat|show` y con `Read`.
2. **Buzón de solicitudes a Creative-ink**: en `docs/MAP.md` §6 (ids `H<n>`, sprint y estado). Es lo que el host debe
   implementar. Se redacta **aquí**, al diseñar el protocolo; el programador lo traslada al planificar el sprint y
   Creative-ink responde con el id en su MAP §4.6 ("Paso 5 — Host de plugins"). Su Claude y su Codex pueden **leer** el
   buzón, nunca escribirlo. Estados: `abierta` → `en curso (sprint)` → `entregada (commit)` → `verificada`. Lo que
   Creative-ink pida a este repositorio llega por su propio buzón, con sus ids.
3. **Commit fijo del SDK.** Creative-ink compila contra un **commit fijo** de este repositorio, nunca contra su árbol
   vivo. Su `creative-ink/go.work` (ignorado por git) añade `../../Creative-Ink-Extensions-pin/sdk`. El programador
   crea el *worktree* una vez y lo avanza al cerrar cada sprint (procedimiento en MAP §5.3). Nadie edita el
   *worktree* fijo. Commit fijo actual: **ninguno** (todavía no existe el SDK).
4. **Contrato congelado durante el sprint.** `protocolVersion` empieza en `0`. Durante un sprint el protocolo
   (MAP §3) no cambia; los cambios se acuerdan entre sprints, se anotan en el registro de cambios de MAP §3.10 y,
   si rompen la compatibilidad, suben `protocolVersion`.
5. **Auditoría al cerrar el sprint, no por tarea.** Durante el sprint, cada tarea termina con la verificación propia de
   Codex y un commit propuesto que el programador hace en la rama de trabajo. Claude solo hace la comprobación barata
   (informe y `git diff --stat`: ¿se salió de su área?, ¿tests en rojo?). **Al cerrar el sprint**, una auditoría
   sobre `git diff <base>..HEAD`: (a) `gofmt -l`, `go vet` (darwin, linux, windows) y `go test -race` en cada
   módulo; (b) segunda opinión con `codex exec -s read-only` (rol `qa-security`); (c) Claude lee solo lo señalado y lo
   delicado (ejecución de git, rutas, transporte, cancelación). Luego `--ff-only` a `DEV`, y el programador avanza el
   commit fijo. **Creative-ink audita además este repositorio** desde allí.
6. **Cada repositorio mantiene su documentación** en el mismo commit que el cambio.

## Reglas de trabajo (OBLIGATORIAS)
Las hace cumplir `.claude/settings.json`. Aun así, respétalas aunque un permiso falte:
1. **Git:** NO ejecutar `git add`, `rm`, `commit`, `push`, `reset`, `restore`, `merge`, `rebase`, `tag`, `remote`,
   `worktree`, `config`, `init` ni nada que publique ramas o reescriba la historia. `git checkout`/`switch`/`stash`/
   `branch` solo **con autorización previa**. La lectura (`status`, `diff`, `log`, `show`) es libre.
2. **Instalación e instanciación:** NO ejecutar `go get`, `go install`, `go mod init|tidy|download|edit|vendor`,
   `go work`, `go run`, `go generate`, `npm`, `brew`, `apt`, `sudo`, `curl` ni `wget`. NO borrar con `rm`. **El
   programador ejecuta esos comandos.** Claude escribe el código (o lo encarga a Codex) y le dice qué comando correr.
3. **Verificar sin efectos externos sí se permite:** `go build`, `go vet`, `gofmt` y **`go test`** (decisión del
   2026-12-22: los tests no usan red y solo escriben en `t.TempDir()`; sin `go test` no hay auditoría de cierre).
   Desde el directorio de cada módulo (`sdk/`, `extensions/<id>/`).
4. Idioma de comunicación: **español**. Código, identificadores y comentarios técnicos: **inglés**. Los mensajes
   para el usuario que manda una extensión (títulos, errores, salida de `ci`): español.
5. **Mensajes de commit:** sin `Co-Authored-By` ni ninguna otra atribución a Claude. Prefijo convencional (`feat`,
   `fix`, `build`, `chore`, `docs`, `test`, `refactor`), ámbito opcional (`sdk`, `git`, `git-history`, `gobierno`) y
   mensaje en español.
6. **Ramas**, tres niveles (como en Creative-ink):
   - **`main`**: estable. Solo recibe `DEV` cuando una etapa está probada con el host.
   - **`DEV`**: integración. Recibe las ramas de trabajo terminadas.
   - **`DEV-feat-<Tema>`**: ramas de trabajo, que **nacen siempre de `DEV`**. Primera: `DEV-feat-SDK-protocolo`.
   - Integración siempre con `git merge --ff-only`; al integrar, la rama de trabajo se borra.
   - **Identidad de git:** `galigaribaldi <galigaribaldi@live.com>` (`git config --local`).
   - Antes de proponer un commit, confirma la rama con `git branch --show-current`. Si es `main` o `DEV`, propón
     primero crear la rama `DEV-feat-…`.
7. **Archivos de gobierno:** `.claude/`, `.codex/`, `CLAUDE.md` y `AGENTS.md` solo se tocan con **autorización
   expresa** del programador para ese cambio.

## Gotchas de seguridad de las extensiones
- **Nada ejecutable en el WebView.** Ni JS, ni HTML, ni SVG, ni Markdown con HTML. Los iconos se eligen de un
  conjunto fijo del host por nombre. Si una forma nueva de UI no cabe en el protocolo, se pide al host con una `H<n>`.
- **Nunca interpretes la salida de un proceso como código** y **nunca construyas un comando con texto de un
  documento, de un log, de un mensaje de commit ni con nombres de archivo**. Los nombres de archivo solo van como
  argumentos después de `--`; los mensajes, por stdin.
- **`system.KillTreeOnCancel` solo existe en el host.** Aquí, cancelar = `$/cancelRequest` o cierre de stdin →
  se cancela el `context` → `exec.CommandContext` termina el hijo. El host mata el árbol entero si la extensión no
  responde. Las extensiones **no** crean grupos de procesos propios (`Setpgid`, `CREATE_NEW_PROCESS_GROUP`): el host
  tiene que poder matar a sus nietos (`git`, `ssh`, ayudantes de credenciales).
- **stdout es del protocolo.** Nada de `fmt.Println` ni `log` a stdout: los registros van a stderr (el host los acota)
  o con `window/logMessage`.
- **Las capacidades no son un sandbox.** El binario corre con los permisos del usuario; el manifiesto es una
  declaración que el usuario acepta. Una extensión oficial declara exactamente lo que usa y no hace nada fuera de ello.
- **Tests sin red**, sin `$HOME` real: los repositorios de prueba se crean en `t.TempDir()` con git aislado
  (`GIT_CONFIG_GLOBAL` a un archivo temporal, `GIT_CONFIG_NOSYSTEM=1`, `HOME` temporal y la identidad con `-c`).

## Gotchas de git (`sdk/gitexec`, extensiones `git` y `git-history`)
Todo git pasa por `sdk/gitexec`. Ninguna extensión llama a `exec.Command("git", …)` directamente.
- **Sin shell**, nunca. El binario es la ruta absoluta que da el host en `initialize` (`binaries.git`), nunca una
  búsqueda en `PATH`.
- **Siempre `--` antes de las rutas.** Las rutas son relativas a la raíz del repositorio git
  (`rev-parse --show-toplevel`), se validan (no absolutas, sin `..`, sin bytes nulos, dentro de la raíz) y se pasan con
  `--literal-pathspecs` (un nombre con `*`, `?` o `:(…)` no debe ser un patrón).
- **Siempre `-c core.fsmonitor=false`**, y en `diff`/`show`/`log`/`blame`, **`--no-ext-diff` y `--no-textconv`**: un
  repositorio clonado o descomprimido puede ejecutar código por fsmonitor, por los filtros y textconv de
  `.gitattributes` o por los hooks. También `--no-pager` y `-c core.quotePath=false`.
- **Hooks solo en carpetas de confianza.** El host pasa el estado de confianza (`workspace.trust`). Si no es
  `trusted`, `gitexec` añade `-c core.hooksPath=<os.DevNull>`.
- **Filtro de confianza del `.git/config` local** (decisión 2026-12-23, MAP §4.1). Si la carpeta no es `trusted` y su
  configuración local tiene claves peligrosas (`filter.*`, `core.sshCommand`, `credential.*`, `gpg.*`, `include.*`…,
  lista completa en MAP §4.1), `gitexec` solo permite `rev-parse`, `log`, `show`, `diff-tree`, `ls-files` y leer
  `config`; todo lo demás (también `status`, `diff` y `blame --contents`, que pueden ejecutar filtros) devuelve
  `NotTrusted` (`-32003`) hasta que el usuario confíe.
- **`GIT_TERMINAL_PROMPT=0`** siempre, y el entorno sin `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`,
  `GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_COUNT`, `GIT_EXTERNAL_DIFF` ni `GIT_EXEC_PATH` heredados.
- **Revisiones:** solo hashes completos (40 o 64 hexadecimales) que salieron de la salida de git, o constantes
  (`HEAD`). Nunca texto del usuario ni de un documento.
- **Estado:** `git status --porcelain=v1 -z -uall --branch`. Con `-z`, un renombrado es `XY nuevo\0viejo\0`.
- **Commit:** `git commit -F -` con el mensaje por stdin. Nunca `-m`, nunca un editor.
- **Unstage:** `git restore --staged -- <rutas>`; si no hay HEAD (repositorio sin commits), `git rm --cached -- <rutas>`.
- **Pull:** `git pull --ff-only`. Si pull o push fallan por credenciales o por falta de upstream, la extensión devuelve
  un error con la acción "Abrir terminal" (`window/openTerminal`): el host abre la Terminal PTY de Creative-ink en la
  carpeta **sin escribir nada en ella**.
- **Contenido en HEAD:** `git show HEAD:./<ruta>` (con el directorio de trabajo en la raíz del repositorio).
- **Blame:** `git blame --incremental --contents - -- <ruta>` con el texto del editor por stdin, **bajo demanda** (al
  cambiar de línea, con debounce del host) y **con caché** por (ruta, hash del texto, HEAD).
- **Historial:** separadores `%x1f` entre campos y `-z` entre registros, `--follow`, **sin `-p`**; el diff de cada
  revisión se pide solo al abrirla.
- **Límites:** textos de más de 8 MB, binarios o no UTF-8 no se muestran (igual que `FileManager.LoadText` del host);
  la salida de git se acota en `gitexec` para no agotar la memoria.

## Estado actual
- **2026-12-22:** arranque del gobierno (este archivo, `AGENTS.md`, `.claude/`, `.codex/`, `docs/MAP.md`,
  `.gitignore`). Sin código ni `go.mod` todavía. Siguiente: rama `DEV-feat-SDK-protocolo` (sprint E1, MAP §5.1).
