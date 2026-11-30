# disrupt

The Disrupt engine's file formats as a pure library: Go packages and a C reader of `.fat` for plugins in the game.
Shared by the SDK, the mod manager, mods and tools.

- It reads and writes bytes and files only: no game process, no bus, no install location, no environment variables.
  Whatever needs the running game or the mod manager lives in the repository that owns it.
- A package is a format (`archive`, `fcb`, `rml`, `xbg`) or the game data read through them (`world`, `vehicle`); a
  compression scheme of archive entries goes into `archive/compress`. A format only one tool uses stays in that tool
  until a second user needs it.
- `world/layers.txt` is regenerated after a game update from the WD2 file lists: every name of
  `worlds\san_francisco\generated\wlu\wlu_data_<name>.wlu`, lowercase and sorted, one a line.
- `native/` is plain C11 with no dependencies, built for Windows by `make test`. It and `archive` read the same
  Watch Dogs 2 index; a change to one goes into the other.
- `archive/testdata/golden` is disrupt-bigfile's output; never edit or regenerate it with this library.
- Every source file, tests included, starts with a header: a block that lets a reader understand the file without
  reading its code. It says why the file exists and what it does; for a format, the layout it reads byte by byte
  (an aligned table where fields line up), the reference it follows or the game files it was measured on, and what
  it does not support; for an algorithm, its steps; for tests, what each case proves and where its data comes from.
  A one-line summary is not a header. `xbg/xbg.go` is the model.
- In Go the header is separated from `package` by a blank line, so it stays out of the package comment; a package of
  several files keeps its package comment, an overview with a line per file, in `doc.go`; in a package of one file
  the package comment is the header.
- Comments elsewhere carry facts the header does not already give: a constraint, an ordering, the reason a branch
  exists, how a fact is known. Never restate the code or repeat the header.
- `make test` is the gate.
