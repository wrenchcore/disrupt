// Tests of Unpack, whose promise is that a folder it writes packs back into the same archive, duplicates and files
// known only by their hash included.
//
// Every golden archive disrupt-bigfile packed from testdata/pack must unpack to exactly that folder, given the names
// of its known files. A folder whose own-name file sorts before __DUPLICATE (a path starting with a capital letter)
// must pack, unpack and pack again into the same bytes, with Lookup finding the own-name file. A name list that puts
// a file outside the target folder is refused.

package archive

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// readTree returns every file under dir by its slash path from dir.
func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestUnpackGivesBackWhatDisruptBigfilePacked(t *testing.T) {
	want := readTree(t, filepath.Join("testdata", "pack"))
	for _, preset := range Presets {
		t.Run(preset.Name, func(t *testing.T) {
			archive, err := Open(filepath.Join("testdata", "golden", preset.Name+".fat"))
			if err != nil {
				t.Fatal(err)
			}
			defer archive.Close()
			names := map[uint64]string{}
			for _, name := range []string{`worlds\c.lua`, `worlds\d.lua`, `worlds\e.lua`} {
				names[preset.Header.Version.Hash(name)] = name
			}
			dir := t.TempDir()
			if err := archive.Unpack(dir, names); err != nil {
				t.Fatal(err)
			}
			if got := readTree(t, dir); !maps.Equal(got, want) {
				t.Fatalf("unpacked %q, want %q", got, want)
			}
		})
	}
}

// The file under its own name sorts before __DUPLICATE here, so the walk meets it first; it still goes last in the
// index, where Lookup finds it.
func TestUnpackAndPackKeepEveryEntry(t *testing.T) {
	files := map[string]string{
		"A/b.lua":                                     "under its own name",
		"__DUPLICATE/A/b__DUPLICATE_1.lua":            "first",
		"__DUPLICATE/A/b__DUPLICATE_2.lua":            "second",
		"__UNKNOWN/DEADBEEF":                          "known by its hash",
		"__DUPLICATE/__UNKNOWN/DEADBEEF__DUPLICATE_1": "known by its hash, first",
	}
	src := t.TempDir()
	writeTree(t, src, files)
	first := filepath.Join(t.TempDir(), "first")
	if err := Pack(src, first, WD2Win64); err != nil {
		t.Fatal(err)
	}
	archive, err := Open(first + ".fat")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if e, ok := archive.Lookup(`a\B.lua`); !ok {
		t.Fatal("A/b.lua is missing")
	} else if data, err := archive.Read(e); err != nil || string(data) != files["A/b.lua"] {
		t.Fatalf("lookup read %q, %v; want the file under its own name", data, err)
	}

	unpacked := t.TempDir()
	if err := archive.Unpack(unpacked, map[uint64]string{FAT5.Hash("A/b.lua"): `A\b.lua`}); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, unpacked); !maps.Equal(got, files) {
		t.Fatalf("unpacked %q, want %q", got, files)
	}
	second := filepath.Join(t.TempDir(), "second")
	if err := Pack(unpacked, second, WD2Win64); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".fat", ".dat"} {
		a, errA := os.ReadFile(first + ext)
		b, errB := os.ReadFile(second + ext)
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs after unpacking and packing again", ext)
		}
	}
}

func TestUnpackRefusesANameOutsideTheFolder(t *testing.T) {
	src := t.TempDir()
	writeTree(t, src, map[string]string{"a.lua": "a"})
	stem := filepath.Join(t.TempDir(), "game")
	if err := Pack(src, stem, WD2Win64); err != nil {
		t.Fatal(err)
	}
	archive, err := Open(stem + ".fat")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if err := archive.Unpack(t.TempDir(), map[uint64]string{FAT5.Hash("a.lua"): `..\a.lua`}); err == nil {
		t.Fatal("unpacked a file outside the folder")
	}
}

func TestPackRefusesABadDuplicateNumber(t *testing.T) {
	for _, name := range []string{"__DUPLICATE/a/b.lua", "__DUPLICATE/a/b__DUPLICATE_x.lua",
		"__DUPLICATE/a/b__DUPLICATE_0.lua"} {
		src := t.TempDir()
		writeTree(t, src, map[string]string{name: ""})
		if err := Pack(src, filepath.Join(t.TempDir(), "game"), WD2Win64); err == nil {
			t.Errorf("packed %s", name)
		}
	}
}
