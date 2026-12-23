# AGENTS.md — Creative-Ink-Extensions (instrucciones para Codex)

SDK (`sdk/`) y extensiones oficiales (`extensions/<id>/`) de Creative-ink, en Go. Las extensiones son procesos
externos que hablan JSON-RPC 2.0 por stdin/stdout con el host de Creative-ink. La **fuente de verdad** es
`CLAUDE.md` (reglas y gotchas) y `docs/MAP.md` (protocolo v0 en §3, contratos de las extensiones en §4). Léelos
antes de cambiar nada en tu área. Si algo de este archivo contradice a `CLAUDE.md`, manda `CLAUDE.md`.

## Cómo se trabaja aquí
- **Codex desarrolla; Claude y el programador auditan.** Tu trabajo termina con un diff sin commit y un informe.
- Cada encargo llega como `.codex/tasks/<id>.md` con un **rol** (`.codex/roles/<rol>.md`). Haz **solo** lo que pide
  el encargo y **solo** en los archivos de tu rol. Si necesitas tocar otro archivo, no lo hagas: anótalo en el
  informe como "Necesita a <rol>".
- **El protocolo está congelado durante el sprint** (`docs/MAP.md` §3). No añadas métodos, campos ni códigos de error
  que no estén allí. Si el encargo no cabe en el protocolo, **para y pregúntalo en el informe**.
- Si el encargo es ambiguo o choca con una duda abierta de `docs/MAP.md` §7, para y pregunta en el informe.

## Prohibido (solo lo ejecuta el programador)
También lo bloquea `.codex/rules/default.rules`, pero respétalo aunque una regla falte:
- **Git que escribe:** `add`, `rm`, `commit`, `push`, `reset`, `restore`, `checkout`, `switch`, `branch`, `merge`,
  `rebase`, `stash`, `tag`, `clean`, `remote`, `apply`, `worktree`, `config`, `init`, `cherry-pick`, `revert`. Lectura
  libre: `status`, `diff`, `log`, `show`. (Los tests sí pueden crear repositorios de prueba con git **dentro de
  `t.TempDir()`**, desde el código del test.)
- **Instalar, descargar o ejecutar:** `go get|install|run|generate`, `go mod init|tidy|download|edit|vendor`,
  `go work`, `npm`/`npx`/`pnpm`/`yarn`/`bun`, `brew`, `apt`, `sudo`, `pip`, `curl`, `wget`, `gh`.
- **Borrar por shell** (`rm`, `rmdir`…). Si un archivo sobra, quítalo con un parche y dilo en el informe.
- **No edites** `go.mod`/`go.sum` (de ningún módulo), `go.work`, `.claude/`, `.codex/`, `CLAUDE.md`, `AGENTS.md` ni
  `docs/MAP.md` §3 (protocolo) y §6 (buzón). Si hace falta una dependencia, un módulo nuevo o un cambio de protocolo,
  pídelo en el informe. **El SDK no admite dependencias externas.**
- **Otros repositorios:** nunca escribas en Creative-ink (`../Creative-Ink`), en `../Creative-Ink-Extensions-pin` ni
  en Memorandum-tex. Si el host necesita algo, dilo en el informe: Claude lo apunta en el buzón de `docs/MAP.md` §6.

## Permitido para verificar (desde el directorio de cada módulo: `sdk/`, `extensions/<id>/`)
`gofmt -l .` (vacío), `go vet ./...`, `GOOS=linux go vet ./...`, `GOOS=windows go vet ./...`, `go build ./...`,
`go test ./...` y `go test -race ./...` si hay concurrencia (el transporte y el bucle de la extensión la tienen).
No hay red en el sandbox: no intentes descargar módulos (`GOPROXY=off`, `GOFLAGS=-mod=readonly`).

## Reglas de código
- Identificadores, código y comentarios técnicos en **inglés**; mensajes al usuario (títulos de vistas, errores,
  salida de `ci <ext>`) y el informe en **español**.
- **stdout es solo del protocolo.** Nada de `fmt.Print*` ni `log` a stdout; registros a stderr.
- **UI declarativa:** nunca mandes HTML, JS, SVG ni Markdown con HTML; solo texto plano y nombres de icono del
  conjunto fijo de `docs/MAP.md` §3.6.
- **git solo con `sdk/gitexec`.** Ninguna extensión llama a `os/exec` con git. Sin shell, `--` antes de las rutas,
  mensajes por stdin, revisiones solo como hashes validados. Lista completa: `CLAUDE.md`, "Gotchas de git".
- **Nunca construyas un comando** con texto de documentos, logs, mensajes de commit o nombres de archivo, y nunca
  interpretes la salida de git como código.
- **Cancelación:** todo lo que bloquea recibe un `context.Context`; procesos con `exec.CommandContext` y
  `cmd.WaitDelay`. Sin `Setpgid` ni grupos de procesos propios (el host mata el árbol con `KillTreeOnCancel`).
- **Archivos por SO** con build tags (`_windows.go`, `_unix.go`); comprueba los tres `GOOS` con `go vet`.
- **Toda función nueva con tests** (`*_test.go`), sin red y sin `$HOME` real. git de prueba aislado:
  `GIT_CONFIG_GLOBAL=<archivo en t.TempDir()>`, `GIT_CONFIG_NOSYSTEM=1`, `HOME=t.TempDir()`, identidad con
  `-c user.name=… -c user.email=…`. Si `git` no está instalado, `t.Skip`. Para el protocolo, usa `sdk/fakehost`.

## Informe final (obligatorio, tu último mensaje)
```
## Resultado: <hecho | parcial | bloqueado>
### Archivos cambiados
- ruta — qué y por qué (1 línea)
### Verificación
- comando → resultado (pega solo las líneas que importan)
### Riesgos y dudas para el auditor
- …
### Necesita a otro rol / al programador / al host (H<n>)
- … (p. ej. `go mod edit`, una dependencia, un cambio de protocolo, algo que debe hacer Creative-ink)
### Commit propuesto
<tipo>(<ámbito>): <mensaje en español>   ← sin Co-Authored-By ni atribuciones
```
