# disrupt

<p><strong>File formats of Ubisoft's Disrupt engine games, in Go and C.</strong></p>
<p>Read, unpack and pack the archives of Watch Dogs, Watch Dogs 2 and Watch Dogs: Legion, read their binary XML and their meshes.</p>
<p>
  <a href="https://pkg.go.dev/github.com/wrenchcore/disrupt"><img src="https://pkg.go.dev/badge/github.com/wrenchcore/disrupt.svg" alt="Go reference"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/wrenchcore/disrupt?logo=go&amp;logoColor=white" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT license"></a>
</p>

> [!IMPORTANT]
> disrupt is an unofficial, fan-made library. It is not affiliated with, endorsed, sponsored or approved by Ubisoft Entertainment. Watch Dogs and Ubisoft are trademarks of Ubisoft Entertainment in the US and/or other countries. No game files are included.

## Packages

| Package | What it holds |
| --- | --- |
| [`archive`](archive) | `.fat` indexes and their `.dat` contents: the name hash, headers and presets of every game and platform, reading by path, unpacking into a folder and packing it back, and `Stack`, the archives the game reads in order with the patches mods go into. |
| [`archive/compress`](archive/compress) | The entries' compression: LZ4LW (Watch Dogs 2, Legion) and XMemCompress with its LZX decoder (Watch Dogs on PC). |
| [`fcb`](fcb) | FCB binary object trees, versions 3 and 5: the game's databases, world layers and entity library, read and written. |
| [`rml`](rml) | Binary XML (`.rml`), such as `profiler\profilertable.rml`, as a tree or as indented XML. |
| [`world`](world) | Watch Dogs 2's world: every world layer's name and the entities it places, and the road network with ways by road between two points. |
| [`vehicle`](vehicle) | Watch Dogs 2's vehicles: the ones it can spawn with their archetypes, and each model's make, name and kind. |
| [`entitylib`](entitylib) | Watch Dogs 2's entity library: the archetypes the game spawns, read and added to. |
| [`weather`](weather) | Watch Dogs 2's weather presets: name and id of every weather the game can switch to. |
| [`uitag`](uitag) | Watch Dogs 2's UI tags: the icons a text draws by a tag such as `[CONTRACTICON]`. |
| [`release`](release) | Which build of Watch Dogs 2 an installation is, from the `version.ini` in its archives. |
| [`xbg`](xbg) | XBG meshes as triangles in world meters, grouped by material, such as the in-game map's. |
| [`native`](native) | A C reader, writer and merger of Watch Dogs 2's `.fat` on PC, for plugins inside the game. |

```sh
go get github.com/wrenchcore/disrupt@main
```

```go
game, err := archive.OpenGame(filepath.Join(gameDir, "data_win64"))
if err != nil {
	return err
}
defer game.Close()
data, found, err := game.Read(`profiler\profilertable.rml`)
if err != nil {
	return err
}
if !found {
	return errors.New("the game has no profiler table")
}
root, err := rml.Parse(data)
```

### From C

`native/fat.c` has no dependencies beyond the C11 standard library and builds for Windows and for the host. Compile it with your plugin and include `native/fat.h`, with the module's folder on the include path:

```make
DISRUPT := $(shell go list -m -f '{{.Dir}}' github.com/wrenchcore/disrupt)
CFLAGS += -I$(DISRUPT)
SOURCES += $(DISRUPT)/native/fat.c
```

## Build from source

You need Go 1.27, a C compiler with AddressSanitizer and [Zig](https://ziglang.org) for the Windows build of `native`.

```sh
git clone https://github.com/wrenchcore/disrupt.git
cd disrupt
make test        # formatting, vet and the Go and C tests, and native built for Windows
```

## Credits

- The archive format follows [Gibbed.Disrupt](https://github.com/gibbed/Gibbed.Disrupt) and [disrupt-bigfile](https://github.com/hashadex/disrupt-bigfile) (MIT), which `archive` ports and whose output its tests compare against.
- The LZ4LW decoder follows ahmet-celik's reverse engineering, as disrupt-bigfile implements it.
- The LZX decoder is ported from [lzxd](https://github.com/Lonami/lzxd) 0.2.7 (MIT or Apache-2.0), and its tests use lzxd's vectors.
- The binary XML format follows Gibbed.Disrupt's `XmlResourceFile`.

## License

disrupt is free software under the [MIT License](LICENSE).
