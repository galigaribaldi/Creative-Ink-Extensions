---
name: codex-delegate
description: Delegate Creative-Ink-Extensions implementation work to Codex agents (roles sdk, git-extensions, qa-security) and audit the result once per sprint. Use when the user asks to have Codex implement, develop or test something in the SDK or in an extension, to split a task among the agent roles, or to review/audit what Codex produced. Claude plans and audits; Codex writes the code.
---

# Codex desarrolla, Claude audita

Objetivo: ahorrar tokens de Claude. Claude **no** lee archivos enteros ni escribe la implementación;
escribe encargos cortos, lanza Codex, hace la comprobación barata por tarea y audita a fondo **al cerrar el sprint**.

## Piezas
- `AGENTS.md` — reglas que Codex carga solo (prohibiciones, verificación, formato del informe).
- `.codex/config.toml` — sandbox `workspace-write`, sin red, `GOFLAGS=-mod=readonly`, `GOPROXY=off`.
- `.codex/rules/default.rules` — bloquea git que escribe, instalar, `go mod`/`go work`, red y borrado
  (`codex execpolicy check --rules .codex/rules/default.rules <comando>`).
- `.codex/roles/{sdk,git-extensions,qa-security}.md` — área de archivos y reglas de cada agente.
- `.codex/tasks/<id>.md` — encargos (ignorados por git). `.codex/reports/<id>.md` — informes (ignorados).
  Id recomendado: `<sprint>-<n>-<rol>` (p. ej. `E1-03-sdk`).

## 1. Planificar (Claude)
1. Confirma la rama: `git branch --show-current` (nunca `main`/`DEV`).
2. Comprueba que lo que se pide cabe en el **protocolo congelado** (`docs/MAP.md` §3). Si no cabe, no lo encargues:
   es un cambio de protocolo, se decide con el programador entre sprints y quizá genera una `H<n>` (§6).
3. Divide la tarea por rol:
   - `sdk` (`sdk/**`) va **antes** que `git-extensions` cuando la extensión necesita API nueva del SDK.
   - `sdk` ∥ `git-extensions` solo si la API del SDK que usa la extensión **ya existe** o el encargo fija su firma
     exacta (como contrato) y la extensión no toca `sdk/`.
   - `qa-security` va **después** de los que escriben, sobre su diff (o al cerrar el sprint, sobre el rango entero).
4. Escribe `.codex/tasks/<id>.md` con la plantilla. Corto: rutas y secciones de `docs/MAP.md`, no copias de código.

```markdown
# <id>: <título>
Rol: <sdk|git-extensions|qa-security>
## Objetivo
<2-4 líneas>
## Contexto que leer
- docs/MAP.md §…; CLAUDE.md "Gotchas de git"; archivos: …
## Contrato (si hay otro rol implicado)
- `package gitexec`: `func (r *Runner) Run(ctx, Cmd) (Result, error)` …
## Hecho cuando
- [ ] … (comportamiento verificable)
- [ ] tests: … (sin red; git aislado en t.TempDir())
## Fuera de alcance
- …
```

## 2. Lanzar (desde la raíz del repo)
Un agente (en segundo plano con `run_in_background`, para no bloquear):
```bash
codex exec -s workspace-write -C "$PWD" -o .codex/reports/<id>.md \
  "Eres el agente del rol <rol>. Lee AGENTS.md, .codex/roles/<rol>.md y .codex/tasks/<id>.md y haz el encargo. Termina con el informe de AGENTS.md."
```
Varios a la vez: una llamada por rol en el mismo mensaje, cada una en segundo plano (solo si las áreas no se pisan).
Seguir un encargo (correcciones): `codex exec resume --last "…"` o con el id de sesión.
Opcional: `-c model_reasoning_effort="high"` para lo delicado (transporte, cancelación, `gitexec`).

## 3. Durante el sprint (por tarea, solo esto)
1. Lee el informe (`.codex/reports/<id>.md`).
2. `git status --short` y `git diff --stat`: ¿tocó solo archivos de su rol? ¿`go.mod`/`go.sum`, `.claude/`, `.codex/`,
   `CLAUDE.md`, `AGENTS.md`, MAP §3 o §6? ¿Dejó tests en rojo o "parcial"?
3. Si algo falla → se para y va el `resume`. Si no → el programador hace el **commit propuesto** y se sigue.
   **No** leas el diff ni repitas la verificación en cada tarea.
4. Si el informe pide algo al programador (`go mod edit`, un módulo nuevo) o al host (`H<n>`), pásalo al usuario
   o al buzón (MAP §6) en ese momento.

## 4. Al cerrar el sprint (una vez, sobre `git diff <base>..HEAD`)
1. Lee **solo** los informes del sprint.
2. `git diff --stat <base>..HEAD`: áreas de cada rol, archivos prohibidos.
3. Verifica tú, **en cada módulo** (`sdk/`, `extensions/git/`, `extensions/git-history/`):
   `gofmt -l .` · `go vet ./...` · `GOOS=linux go vet ./...` · `GOOS=windows go vet ./...` · `go test -race ./...`.
4. Segunda opinión independiente (antes de leer código tú):
   ```bash
   codex exec -s read-only -C "$PWD" -o .codex/reports/<sprint>-audit.md \
     "Eres el rol qa-security. Lee AGENTS.md y .codex/roles/qa-security.md. Revisa <base>..HEAD (git diff) y devuelve la tabla de hallazgos. No edites nada."
   ```
   Para lo muy delicado (transporte, cancelación, `gitexec`), además el agente `code-review` de Claude.
5. Lee `git diff <base>..HEAD -- <archivos>` **solo** de lo que señale la segunda opinión y de lo delicado: ejecución
   de git y su entorno, validación de rutas y revisiones, framing y límites del transporte, cancelación, stdout.
6. Comprueba que MAP (§3 registro de cambios, §4 contratos, §6 buzón) refleja el sprint.
7. Fallos → nuevo encargo o `resume` con la lista concreta. Nunca arregles tú lo grande; lo trivial, sí.
8. Resumen al usuario: qué cambió, verificación, riesgos, y los comandos del programador:
   `git merge --ff-only` a `DEV`, borrar la rama, **avanzar el commit fijo** (MAP §5.3) y avisar a Creative-ink
   (las `H<n>` del sprint pasan a `en curso`). Creative-ink audita después este rango desde allí.

## Nunca
- Lanzar con `--dangerously-bypass-*`, `-s danger-full-access`, `codex cloud` ni `codex apply`.
- Dejar que un agente haga commit, push, borre, instale o toque `go.mod`: eso es del programador.
- Escribir en Creative-ink, en `../Creative-Ink-Extensions-pin` ni en Memorandum-tex: lo que el host necesite va al
  buzón de MAP §6.
- Cambiar el protocolo a mitad de sprint.
