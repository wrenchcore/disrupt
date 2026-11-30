// Tests of reading an index and of opening the game's archives.
//
// An index with name hash version 0, which third-party packers write and the game loads, must read; Pack must still
// refuse to write one. OpenGame must fail in a folder without the game's archives, and in one with them open common,
// the world's two archives, patch and patch2, stopping at the first missing patch number (here patch3, though patch4
// exists).

package archive

import (
	"os"
	"path/filepath"
	"testing"
)

// writeEmptyArchive writes a .fat with no entries and its .dat at name under dir.
func writeEmptyArchive(t *testing.T, dir, name string) {
	t.Helper()
	index, err := encodeIndex(WD2Win64, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	for ext, data := range map[string][]byte{".fat": index, ".dat": nil} {
		if err := os.WriteFile(path+ext, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Third-party packers write name hash version 0, and the game loads those archives.
func TestParseReadsAnyNameHashVersion(t *testing.T) {
	h := WD2Win64
	h.NameHash = 0
	index, err := encodeIndex(h, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := parse(index)
	if err != nil {
		t.Fatal(err)
	}
	if got.NameHash != 0 {
		t.Fatalf("name hash version %d, want 0", got.NameHash)
	}
	if err := Pack(t.TempDir(), filepath.Join(t.TempDir(), "out"), h); err == nil {
		t.Fatal("Pack wrote name hash version 0")
	}
}

func TestOpenGameOpensTheWorldAndEveryPatch(t *testing.T) {
	data := t.TempDir()
	if _, err := OpenGame(data); err == nil {
		t.Fatal("opened archives in a folder without them")
	}
	for _, name := range []string{"common", "worlds/san_francisco/san_francisco_preload", "worlds/san_francisco/san_francisco",
		"patch", "patch2", "patch4"} {
		writeEmptyArchive(t, data, name)
	}
	archives, err := OpenGame(data)
	if err != nil {
		t.Fatal(err)
	}
	defer archives.Close()
	if len(archives) != 5 {
		t.Fatalf("opened %d archives, want common, the world's preload and the world, patch and patch2", len(archives))
	}
}
