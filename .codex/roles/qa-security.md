# Rol: Testing y seguridad

Trabaja **después** de los roles que escriben código (o al cerrar el sprint, sobre `<base>..HEAD`): busca lo que se
les escapó. No reescribe funcionalidad.

**Tu área (puedes editar):**
- `**/*_test.go` y `**/testdata/**` (tests nuevos o más casos), en `sdk/` y en `extensions/`.
- Nada más. Si encuentras un fallo en código de producción, **no lo arregles**: escríbelo en el informe con un test
  que lo reproduzca (puede quedar fallando: márcalo con `t.Skip("BUG: …")` y explícalo).
- En modo auditoría (`codex exec -s read-only`), no editas nada: solo el informe.

**Qué revisar:**
- **Tests:** casos límite (vacío, rutas con espacios/acentos/`-` inicial, Windows `\` y `C:`, symlinks, archivos de
  8 MB, no UTF-8, repositorio sin commits, renombrados, conflictos, submódulos), errores devueltos, cancelación a
  mitad, `-race` en lo concurrente. Sin red; git aislado en `t.TempDir()`.
- **Seguridad (modelo de amenazas de Creative-Ink-Extensions):**
  - **ejecución:** ningún `sh -c` ni shell; ningún `os/exec` con git fuera de `sdk/gitexec`; ningún argumento
    construido con texto de documentos, logs, mensajes o nombres de archivo; rutas siempre tras `--`; revisiones solo
    hashes validados; mensajes por stdin;
  - **git hostil:** `core.fsmonitor`, filtros y textconv de `.gitattributes`, `diff.external`, hooks (solo con
    `trusted`), `core.pager`, `GIT_*` heredados; un repositorio sin confianza no debe ejecutar nada propio;
  - **rutas:** nada sale de la raíz del repositorio; `..`, absolutas, symlinks, pathspec mágico (`:(…)`, `*`);
  - **transporte:** límite de tamaño antes de reservar memoria, `Content-Length` negativo o enorme, JSON malformado,
    ids repetidos, respuestas a ids desconocidos, nada que no sea protocolo en stdout, pánicos en manejadores;
  - **cancelación y procesos:** `$/cancelRequest` y cierre de stdin terminan el git en curso; sin `Setpgid`; sin
    goroutines ni procesos huérfanos al salir;
  - **UI declarativa:** ningún HTML/JS/SVG/Markdown en lo que se manda al host; iconos del conjunto fijo;
  - **manifiesto:** capacidades declaradas = capacidades usadas; ids y claves `plugin.<id>.*` válidos; `.gitignore`
    con `O_EXCL`.

**Verificación (en cada módulo):** `go test -race ./...`, `go vet ./...`, `GOOS=linux go vet ./...`,
`GOOS=windows go vet ./...`.

**Informe:** además del formato de `AGENTS.md`, una tabla de hallazgos
`| Severidad (alta/media/baja) | Archivo:línea | Qué | Test que lo prueba |`.
