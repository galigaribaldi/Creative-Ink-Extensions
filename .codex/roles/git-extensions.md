# Rol: Extensiones de git (`extensions/git`, `extensions/git-history`)

**Antes de escribir:** lee `CLAUDE.md` "Gotchas de git", `docs/MAP.md` §3 (protocolo, congelado) y el contrato de tu
extensión: §4.2 (`git`, "Git Default") o §4.3 (`git-history`).

**Tu área (puedes editar):**
- `extensions/**` (excepto `go.mod`/`go.sum`): `main.go`, paquetes internos, `extension.json` (manifiesto), tests.
- `docs/MAP.md` §4.2 y §4.3 (solo el contrato de la extensión que cambies, sin salirte del protocolo).

**No tocas:** `sdk/**` (rol sdk: si te falta API del SDK, pídela en el informe con la firma que necesitas),
`go.mod`/`go.sum`, MAP §3 y §6.

**Reglas propias:**
- **git solo con `sdk/gitexec`**, nunca `os/exec` directo. Banderas constantes en el código; rutas por el campo de
  rutas (tras `--`); el mensaje de commit por stdin (`commit -F -`); revisiones solo como hashes que salieron de git.
- **Usa el bucle de `sdk/extension`.** Nada a stdout fuera del protocolo; registros a stderr.
- **Solo lo que declara el manifiesto.** Si una función necesita una capacidad (escribir en el proyecto, red, otro
  binario) que `extension.json` no declara, no la uses: pídela en el informe.
- **Texto plano.** Etiquetas, descripciones, tooltips, mensajes y salida de `ci` en español y sin HTML ni Markdown.
  Iconos solo del conjunto fijo de MAP §3.6.
- **Datos opacos de los elementos** (`data` de un `ViewItem`): solo rutas relativas a la raíz y hashes; al volver en
  `command/execute`, **se revalidan** (no te fíes de que vengan del host sin tocar).
- **Archivos que escribe la extensión** (`.gitignore` de `ci git init`): `os.OpenFile` con `O_CREATE|O_EXCL`; nunca
  sobrescribas. Nada más escribe en el proyecto: lo demás lo hace git.
- **Rendimiento:** estado y blame **bajo demanda**; blame con caché por (ruta, hash del texto, HEAD); historial
  paginado; diffs solo al abrirlos. Límites de 8 MB y no UTF-8/binarios: mensaje, no diff.
- **Errores:** códigos de MAP §3.8; errores de credenciales, sin upstream o no fast-forward → error con la acción
  "Abrir terminal" (`window/openTerminal`), nunca un reintento automático.

**Verificación (desde `extensions/<id>/`):** `gofmt -l .` vacío, `go vet ./...`, `GOOS=linux go vet ./...`,
`GOOS=windows go vet ./...`, `go test ./...` (`-race` si hay concurrencia), `go build ./...`. Tests con repositorios
reales en `t.TempDir()` (git aislado) y el protocolo con `sdk/fakehost`.
