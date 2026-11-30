// Packing a folder into an archive, which is how a mod's files reach the game: every file under the folder, by its
// path from it, goes into the index under the hash of that path.
//
// Pack follows disrupt-bigfile's pack and writes the same bytes: files stored uncompressed, in lexical path order in
// the .dat, so a folder packs alike on every file system; the index sorted by hash; then a zero localized count, and
// before it a zero duplicate count for Legion's table 13.
//
// Two folders name what the index alone cannot, as Gibbed.Disrupt and disrupt-bigfile unpack them:
//
//	__UNKNOWN/<HEX>                                 a file known only by its hash
//	__DUPLICATE/<dir>/<name>__DUPLICATE_<n>.<ext>   the nth further entry under <dir>/<name>.<ext>, which may be
//	                                                an __UNKNOWN name
//
// Entries under one hash go into the index by their number, the file under its own name last, whatever order the
// folder lists them in; Unpack names them by that order, so an unpacked folder packs back into the same index.
//
// Pack refuses two files the game cannot tell apart (paths that differ only in case), a name in those folders it
// cannot read back, and a header no game uses.

package archive

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	unknownDir   = "__UNKNOWN"
	duplicateDir = "__DUPLICATE"
	duplicateTag = "__DUPLICATE_"
)

// UnknownName is the path an entry missing from the file lists unpacks to; Pack reads the hash back from it.
func UnknownName(hash uint64) string { return fmt.Sprintf("%s/%X", unknownDir, hash) }

// Pack writes every file under dir, by its path from dir, into stem.fat and stem.dat with header h. Files are
// stored uncompressed, as disrupt-bigfile's pack stores them. They go into the .dat in lexical path order, so a
// folder packs to the same bytes on every file system; the index lists them by hash. A folder Unpack wrote packs
// back into the same index.
func Pack(dir, stem string, h Header) (err error) {
	if err := h.validate(); err != nil {
		return err
	}
	// Reading accepts any name hash version: third-party packers write 0 and the game loads those archives.
	if !slices.Contains(nameHashVersions, h.NameHash) {
		return fmt.Errorf("unknown name hash version %d", uint8(h.NameHash))
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	fatPath, datPath := stem+".fat", stem+".dat"
	skip := map[string]bool{}
	for _, path := range []string{fatPath, datPath} {
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		skip[abs] = true
	}
	if err := os.MkdirAll(filepath.Dir(stem), 0o755); err != nil {
		return err
	}
	dat, err := os.Create(datPath)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dat.Close(); err == nil {
			err = closeErr
		}
	}()
	out := bufio.NewWriter(dat)
	_, _, sizeBits, _ := h.Table.layout()
	var files []packed
	names := map[entryName]string{}
	var offset uint64
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || skip[path] {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		name, err := nameOf(h.Version, rel)
		if err != nil {
			return err
		}
		if other, ok := names[name]; ok {
			return fmt.Errorf("%s and %s are the same file to the game, which names files without case", other, rel)
		}
		names[name] = rel
		size, err := copyFile(out, path)
		if err != nil {
			return err
		}
		if size >= 1<<sizeBits {
			return fmt.Errorf("%s: %d bytes, more than an archive holds (%d)", rel, size, 1<<sizeBits-1)
		}
		e := Entry{Hash: name.hash, Offset: offset, CompressedSize: uint32(size), UncompressedSize: uint32(size),
			Scheme: SchemeNone}
		if _, err := appendEntry(nil, h, e); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		files = append(files, packed{e, name.duplicate})
		offset += uint64(size)
		return nil
	})
	if err != nil {
		return err
	}
	if err := out.Flush(); err != nil {
		return err
	}
	rank := func(f packed) int {
		if f.duplicate == 0 {
			return math.MaxInt
		}
		return f.duplicate
	}
	slices.SortFunc(files, func(x, y packed) int {
		return cmp.Or(cmp.Compare(x.Hash, y.Hash), cmp.Compare(rank(x), rank(y)))
	})
	entries := make([]Entry, len(files))
	for i, f := range files {
		entries[i] = f.Entry
	}
	index, err := encodeIndex(h, entries)
	if err != nil {
		return err
	}
	return os.WriteFile(fatPath, index, 0o644)
}

// packed is a file Pack stores, with its duplicate number.
type packed struct {
	Entry
	duplicate int
}

// entryName is the hash a file is stored under and its duplicate number n, from a name
// __DUPLICATE/<dir>/<name>__DUPLICATE_<n>.<ext>; 0 for a file under its own name.
type entryName struct {
	hash      uint64
	duplicate int
}

// nameOf reads the entry name of a file at rel, a slash path: a __DUPLICATE/<dir>/<name>__DUPLICATE_<n>.<ext> file
// stands for <dir>/<name>.<ext>, which may be an UnknownName.
func nameOf(v FATVersion, rel string) (entryName, error) {
	name, duplicate := strings.CutPrefix(rel, duplicateDir+"/")
	if !duplicate {
		hash, err := hashOf(v, rel)
		return entryName{hash: hash}, err
	}
	dir, base := path.Split(name)
	stem, suffix, ok := strings.Cut(base, duplicateTag)
	ext := path.Ext(suffix)
	n, err := strconv.Atoi(strings.TrimSuffix(suffix, ext))
	if !ok || err != nil || n < 1 {
		return entryName{}, fmt.Errorf("%s: a file in %s is named <name>%s<number>.<extension>, the number from 1",
			rel, duplicateDir, duplicateTag)
	}
	hash, err := hashOf(v, dir+stem+ext)
	return entryName{hash, n}, err
}

// hashOf is the hash a file at rel, a slash path, is stored under: the hash an UnknownName holds, or the hash of rel.
func hashOf(v FATVersion, rel string) (uint64, error) {
	name, unknown := strings.CutPrefix(rel, unknownDir+"/")
	if !unknown {
		return v.Hash(rel), nil
	}
	hex, _, _ := strings.Cut(path.Base(name), ".")
	hash, err := strconv.ParseUint(hex, 16, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: a file in %s is named by its hash in hexadecimal", rel, unknownDir)
	}
	return hash, nil
}

// duplicateName is the path Unpack gives the nth further entry under name, a slash path, which nameOf reads back.
func duplicateName(name string, n int) string {
	ext := path.Ext(name)
	return fmt.Sprintf("%s/%s%s%d%s", duplicateDir, strings.TrimSuffix(name, ext), duplicateTag, n, ext)
}

func copyFile(out io.Writer, path string) (int64, error) {
	in, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	return io.Copy(out, in)
}

// encodeIndex lays out the .fat of h and entries, which are sorted by hash.
func encodeIndex(h Header, entries []Entry) ([]byte, error) {
	index := binary.LittleEndian.AppendUint32(h.appendTo(nil), uint32(len(entries)))
	for _, e := range entries {
		var err error
		if index, err = appendEntry(index, h, e); err != nil {
			return nil, err
		}
	}
	// Legion's duplicate count, then the localized entries; none of either.
	if h.Table == 13 {
		index = append(index, 0, 0, 0, 0)
	}
	return append(index, 0, 0, 0, 0), nil
}
