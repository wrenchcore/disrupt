// Tests of Pack, checked against disrupt-bigfile's own output so the archives it writes are ones the game and the
// community's tools already accept.
//
// testdata/pack is a folder with a duplicate, a file known only by its hash and an empty file; testdata/golden holds
// what disrupt-bigfile packed it into for every preset (the command is above TestPackMatchesDisruptBigfile). Pack
// must write the same .fat and .dat byte for byte.
//
// The other tests pack folders made on the spot and read every file back through Open, Read and Lookup for every
// preset, keep duplicates, skip the archive's own output when it lies in the folder, and refuse what the game could
// not load: two paths differing only in case, an __UNKNOWN name that is no hash, and a 64-bit hash in a table of 32-bit
// hashes.

package archive

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// testdata/golden/<preset>.fat and .dat are testdata/pack packed by disrupt-bigfile 1.0.0
// (pack testdata/pack -o testdata/golden -N <preset> -P <preset>) on APFS. Its walk follows the order the file system
// lists a folder in, which is lexical here but for the root, where __UNKNOWN comes before __DUPLICATE; both hold an
// empty file, which lands at the same offset in either order.
func TestPackMatchesDisruptBigfile(t *testing.T) {
	for _, preset := range Presets {
		t.Run(preset.Name, func(t *testing.T) {
			stem := filepath.Join(t.TempDir(), preset.Name)
			if err := Pack(filepath.Join("testdata", "pack"), stem, preset.Header); err != nil {
				t.Fatal(err)
			}
			for _, ext := range []string{".fat", ".dat"} {
				got, err := os.ReadFile(stem + ext)
				if err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(filepath.Join("testdata", "golden", preset.Name+ext))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("%s differs from disrupt-bigfile's:\ngot  %x\nwant %x", ext, got, want)
				}
			}
		})
	}
}

func TestPackedFilesReadBackWithEveryPreset(t *testing.T) {
	files := map[string][]byte{
		"domino/system/MultipleOr.lua": []byte("return 1\n"),
		"generated/empty.bin":          nil,
		"ui/a/b/c.xml":                 bytes.Repeat([]byte("abc"), 1000),
		UnknownName(0xDEADBEEF):        []byte("known only by its hash"),
	}
	dir := t.TempDir()
	for name, data := range files {
		path := filepath.Join(dir, "in", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, preset := range Presets {
		t.Run(preset.Name, func(t *testing.T) {
			stem := filepath.Join(t.TempDir(), "game")
			if err := Pack(filepath.Join(dir, "in"), stem, preset.Header); err != nil {
				t.Fatal(err)
			}
			archive, err := Open(stem + ".fat")
			if err != nil {
				t.Fatal(err)
			}
			defer archive.Close()
			if got := archive.Header(); got.String() != preset.Header.String() {
				t.Errorf("header %s, want %s", got, preset.Header)
			}
			if n := len(archive.Entries()); n != len(files) {
				t.Fatalf("%d entries, want %d", n, len(files))
			}
			for name, want := range files {
				hash, err := hashOf(preset.Header.Version, name)
				if err != nil {
					t.Fatal(err)
				}
				e, ok := archive.byHash[hash]
				if !ok {
					t.Errorf("%s is missing", name)
					continue
				}
				got, err := archive.Read(e)
				if err != nil || !bytes.Equal(got, want) || e.UncompressedSize != uint32(len(want)) {
					t.Errorf("%s: %q (size %d), %v; want %q", name, got, e.UncompressedSize, err, want)
				}
			}
			// The game looks names up without case.
			if _, ok := archive.Lookup(`DOMINO\system\multipleor.lua`); !ok {
				t.Error("lookup with other case found nothing")
			}
			// A file the lists do not name is looked up by the name it unpacks to.
			if e, ok := archive.Lookup(UnknownName(0xDEADBEEF)); !ok || e.Hash != 0xDEADBEEF {
				t.Errorf("lookup by its unknown name found %v, %v", e, ok)
			}
		})
	}
}

func TestPackKeepsDuplicates(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a/b.debug.lua":                          "first",
		"__DUPLICATE/a/b.debug__DUPLICATE_1.lua": "second",
	}
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stem := filepath.Join(t.TempDir(), "game")
	if err := Pack(dir, stem, WD2Win64); err != nil {
		t.Fatal(err)
	}
	archive, err := Open(stem + ".fat")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	entries := archive.Entries()
	if len(entries) != 2 || entries[0].Hash != FAT5.Hash("a/b.debug.lua") || entries[1].Hash != entries[0].Hash {
		t.Fatalf("entries %+v, want two under a/b.debug.lua", entries)
	}
}

func TestPackRefusesNamesTheGameCannotTellApart(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a/B.lua", "a/b.lua"} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, "a"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 2 {
		t.Skip("the file system names files without case")
	}
	if err := Pack(dir, filepath.Join(t.TempDir(), "game"), WD2Win64); err == nil {
		t.Fatal("packed two files under one name")
	}
}

func TestPackSkipsItsOwnOutput(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.lua"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	stem := filepath.Join(dir, "game")
	for range 2 {
		if err := Pack(dir, stem, WD2Win64); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := Open(stem + ".fat")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if n := len(archive.Entries()); n != 1 {
		t.Fatalf("%d entries, want a.lua alone", n)
	}
}

func TestPackRefusesABadUnknownName(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, unknownDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, unknownDir, "not-hex"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Pack(dir, filepath.Join(t.TempDir(), "game"), WD2Win64); err == nil {
		t.Fatal("packed a file in __UNKNOWN that names no hash")
	}
}

func TestPackRefusesAHashTheTableCannotHold(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, unknownDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(UnknownName(0xA123456789ABCDEF))), nil,
		0o644); err != nil {
		t.Fatal(err)
	}
	wd1, _ := PresetHeader("wd1-win64")
	if err := Pack(dir, filepath.Join(t.TempDir(), "game"), wd1); err == nil {
		t.Fatal("packed a 64-bit hash into a table of 32-bit hashes")
	}
}
