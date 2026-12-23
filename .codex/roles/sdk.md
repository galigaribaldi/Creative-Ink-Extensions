# Rol: SDK (`sdk/`)

**Antes de escribir:** lee `docs/MAP.md` §2 (paquetes del SDK), §3 (protocolo v0, congelado) y, si tocas
`gitexec`, `CLAUDE.md` "Gotchas de git" y MAP §4.1.

**Tu área (puedes editar):**
- `sdk/**` (excepto `sdk/go.mod` y `sdk/go.sum`): `protocol/`, `manifest/`, `jsonrpc/`, `extension/`, `gitexec/`,
  `fakehost/` y sus tests.
- `docs/MAP.md` §2 (solo la descripción de los paquetes del SDK que cambies).

**No tocas:** `extensions/**` (rol git-extensions), `go.mod`/`go.sum`, MAP §3 (protocolo) y §6 (buzón).

**Reglas propias:**
- **Solo biblioteca estándar.** Creative-ink importa `protocol`, `manifest`, `jsonrpc` y `fakehost`: una dependencia
  aquí sería una dependencia del editor. Si crees que hace falta una, pídela en el informe.
- **Los tipos son el contrato.** Los nombres de método, campos JSON (`camelCase`), códigos de error y límites son
  exactamente los de MAP §3. Un campo opcional lleva `omitempty`; un valor desconocido se ignora al leer (compatibilidad
  hacia delante), pero un `protocolVersion` distinto se rechaza.
- **Paquetes que importa el host** (`protocol`, `manifest`, `jsonrpc`, `fakehost`) no importan `os/exec` ni `gitexec`.
- **Transporte (`jsonrpc`):** framing `Content-Length` con límite de tamaño **antes** de reservar memoria; una sola
  goroutine escribe en stdout (mutex o canal); respuestas fuera de orden; `$/cancelRequest` cancela el `context` del
  manejador; cerrar stdin cancela todo. `go test -race` siempre.
- **`extension`:** el bucle nunca escribe a stdout fuera del protocolo; un pánico en un manejador se convierte en
  error `-32603` y no tumba el proceso; `shutdown` espera a los manejadores en curso con plazo.
- **`gitexec`:** cumple **todo** "Gotchas de git" de `CLAUDE.md` y la API de MAP §4.1. Las banderas son constantes del
  código de la extensión; las rutas van en un campo aparte que `gitexec` valida y pone tras `--`. Sin `Setpgid`.
  Salida acotada. Tests con repositorios reales en `t.TempDir()` (git aislado; `t.Skip` si no hay git) y casos de
  ataque: rutas con `..`, absolutas, con `-` inicial, con `*` o `:(`, bytes nulos, symlinks fuera de la raíz, Windows
  `\` y `C:`; revisiones que no son hash; `.gitattributes` con filtro/textconv y `core.fsmonitor` en `.git/config`
  que deben **no** ejecutarse; hooks que solo corren con `trusted`.
- **`manifest`:** `Validate` rechaza ids fuera de `^[a-z][a-z0-9-]{1,31}$`, ids reservados (MAP §3.4), rutas de `main`
  absolutas o que salen de la carpeta, claves de configuración fuera de `plugin.<id>.`, y capacidades desconocidas.
- Archivos por SO con build tags; verifica los tres `GOOS`.

**Verificación (desde `sdk/`):** `gofmt -l .` vacío, `go vet ./...`, `GOOS=linux go vet ./...`,
`GOOS=windows go vet ./...`, `go test -race ./...`, `go build ./...`.
