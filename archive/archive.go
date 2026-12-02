// Reading archives: what a tool needs to get a game file out by its path, or every file out into a folder.
//
// Open reads the whole index into memory and keeps the .dat open; Read takes an entry's bytes from the .dat and
// decompresses them. The index is read up to its last entry: what may follow (Legion's duplicate count, localized
// entries) is not read.
//
// An index may hold several entries under one hash. Lookup returns the last of them, and Unpack gives the last one
// the file's own name and the ones before it numbered __DUPLICATE names (pack.go), so the folder packs back into the
// same index. A path the caller's name list lacks unpacks to UnknownName, the hash in hexadecimal.
//
// Stack is what Watch Dogs 2 on PC reads, in order, each archive overriding the ones before it: common, the San
// Francisco world's preload and world archives, patch, then patch2, patch3 and on for as long as they exist, which is
// where mods go. OpenGame opens it from the game's data_win64 folder; the other games' archive sets are not listed.

package archive

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wrenchcore/disrupt/archive/compress"
)

var errTruncated = errors.New("archive index is truncated")

// Archive is an open .fat/.dat pair.
type Archive struct {
	header  Header
	dat     *os.File
	entries []Entry
	byHash  map[uint64]Entry
}

// Open reads the index at fatPath and opens the .dat beside it.
func Open(fatPath string) (*Archive, error) {
	return OpenFiles(fatPath, strings.TrimSuffix(fatPath, filepath.Ext(fatPath))+".dat")
}

// OpenFiles reads the index at fatPath and opens the .dat at datPath.
func OpenFiles(fatPath, datPath string) (*Archive, error) {
	header, entries, err := ReadIndex(fatPath)
	if err != nil {
		return nil, err
	}
	dat, err := os.Open(datPath)
	if err != nil {
		return nil, err
	}
	byHash := make(map[uint64]Entry, len(entries))
	for _, e := range entries {
		byHash[e.Hash] = e
	}
	return &Archive{header: header, dat: dat, entries: entries, byHash: byHash}, nil
}

// ReadIndex reads the index at fatPath: its header and its entries in their order, by hash, duplicates included.
func ReadIndex(fatPath string) (Header, []Entry, error) {
	index, err := os.ReadFile(fatPath)
	if err != nil {
		return Header{}, nil, err
	}
	header, entries, err := parse(index)
	if err != nil {
		return Header{}, nil, fmt.Errorf("%s: %w", fatPath, err)
	}
	return header, entries, nil
}

// parse reads an index: the header, the entry count and the entries. What follows them (Legion's duplicate count,
// the localized entries) is not read.
func parse(index []byte) (Header, []Entry, error) {
	header, at, err := parseHeader(index)
	if err != nil {
		return Header{}, nil, err
	}
	if len(index) < at+4 {
		return Header{}, nil, errTruncated
	}
	count := int(binary.LittleEndian.Uint32(index[at:]))
	at += 4
	size := entrySize(header.Table)
	if count > (len(index)-at)/size {
		return Header{}, nil, errTruncated
	}
	entries := make([]Entry, count)
	for i := range entries {
		if entries[i], err = parseEntry(header, index[at+i*size:]); err != nil {
			return Header{}, nil, err
		}
	}
	return header, entries, nil
}

// Header returns the archive's header.
func (a *Archive) Header() Header { return a.header }

// Lookup finds the entry for path, or for a hash named as UnknownName gives it; of entries sharing its hash, the last
// one.
func (a *Archive) Lookup(path string) (Entry, bool) {
	hash := a.header.Version.Hash(path)
	if text, unknown := strings.CutPrefix(strings.ReplaceAll(path, `\`, "/"), unknownDir+"/"); unknown {
		if h, err := strconv.ParseUint(text, 16, 64); err == nil {
			hash = h
		}
	}
	e, ok := a.byHash[hash]
	return e, ok
}

// Entries returns the archive's entries in the index's order, by hash, duplicates included.
func (a *Archive) Entries() []Entry { return a.entries }

// Read returns the contents of e, decompressed.
func (a *Archive) Read(e Entry) ([]byte, error) {
	raw := make([]byte, e.CompressedSize)
	n, err := a.dat.ReadAt(raw, int64(e.Offset))
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return e.Decode(raw[:n])
}

// Decode returns raw, the bytes the .dat holds for e, decompressed: for a reader that gets them other than through
// Read, such as from a plugin inside the game.
func (e Entry) Decode(raw []byte) ([]byte, error) {
	var data []byte
	var err error
	switch e.Scheme {
	case SchemeNone:
		data = raw
	case SchemeLZ4LW:
		data, err = compress.DecodeLZ4LW(raw, int(e.UncompressedSize))
	case SchemeXMemCompress:
		data, err = compress.DecodeXMem(raw)
	default:
		return nil, fmt.Errorf("%s decompression is not supported", e.Scheme)
	}
	if err != nil {
		return nil, err
	}
	if len(data) != int(e.UncompressedSize) {
		return nil, fmt.Errorf("expected to unpack %d bytes, but unpacked %d", e.UncompressedSize, len(data))
	}
	return data, nil
}

// Unpack writes every file of the archive under dir, decompressed, at the slash path names holds for its hash, or at
// its UnknownName. Of entries sharing a hash, the last, which Lookup returns, takes the name; the ones before it go to
// __DUPLICATE/<dir>/<name>__DUPLICATE_<n>.<ext>, numbered from 1 in the index's order, as Pack reads them back.
func (a *Archive) Unpack(dir string, names map[uint64]string) error {
	count := map[uint64]int{}
	for _, e := range a.entries {
		count[e.Hash]++
	}
	seen := map[uint64]int{}
	for _, e := range a.entries {
		name, ok := names[e.Hash]
		if !ok {
			name = UnknownName(e.Hash)
		}
		name = strings.ReplaceAll(name, `\`, "/")
		if n := seen[e.Hash] + 1; n < count[e.Hash] {
			name = duplicateName(name, n)
		}
		seen[e.Hash]++
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("%s: the name is outside the folder", name)
		}
		data, err := a.Read(e)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the .dat.
func (a *Archive) Close() error { return a.dat.Close() }

// Stack is the set of archives the game reads, in order; a later archive overrides an earlier one.
type Stack []*Archive

// GameArchives are the archives holding the game's data and world, before the numbered patches; common holds the
// generic databases, such as the phone's app catalog, and the world's preload archive the engine's AI scripts, such
// as engine\scripts\game\ai\vehiclebrain.ai.rml (file lists).
var GameArchives = []string{"common", `worlds\san_francisco\san_francisco_preload`, `worlds\san_francisco\san_francisco`,
	"patch"}

// OpenGame opens the world archives of the game in dataDir (data_win64) and every patch2, patch3, ...
// that follows, which is where mods go, the ones a mod manager merges included.
func OpenGame(dataDir string) (Stack, error) {
	names := append([]string(nil), GameArchives...)
	for n := 2; ; n++ {
		name := fmt.Sprintf("patch%d", n)
		if _, err := os.Stat(filepath.Join(dataDir, name+".fat")); err != nil {
			break
		}
		names = append(names, name)
	}
	var s Stack
	for _, name := range names {
		a, err := Open(filepath.Join(dataDir, filepath.FromSlash(strings.ReplaceAll(name, `\`, "/"))+".fat"))
		if err != nil {
			s.Close()
			return nil, err
		}
		s = append(s, a)
	}
	return s, nil
}

// Read returns the contents of path from the last archive holding it; ok is false when none does.
func (s Stack) Read(path string) (data []byte, ok bool, err error) {
	for i := len(s) - 1; i >= 0; i-- {
		if e, found := s[i].Lookup(path); found {
			data, err = s[i].Read(e)
			return data, true, err
		}
	}
	return nil, false, nil
}

// Close closes every archive.
func (s Stack) Close() {
	for _, a := range s {
		_ = a.Close()
	}
}
