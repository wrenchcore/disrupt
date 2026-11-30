// The index header, which says how the rest of the index is laid out and which game and platform the archive is
// for, and the name hash every file is looked up by. Every field is little-endian on every platform, the Wii U's
// included:
//
//	u32  FAT version: 0x46415433 FAT3 (WD1) or 0x46415435 FAT5 (WD2, Legion)
//	u32  table version: the entry layout (entry.go)
//	u8   platform; its ID depends on the FAT version (platforms)
//	u8   compression version: which scheme each entry's ID stands for (entry.go)
//	u8   name hash version, set per platform; third-party packers write 0 and the game loads those archives
//	u8   0
//	FAT5 only:
//	u64  archive hash: all ones, except in Legion's london and london_cache, which name each other in their
//	     dependencies
//	u32  dependency count, then per dependency u64 archive hash and u64 name hash
//
// The name hash is FNV-1 (64-bit) of the path in lowercase with backslashes. FAT3 keeps its low 32 bits; FAT5 sets
// its top three bits to 101.
//
// Presets are the headers the games' archives use, under disrupt-bigfile's names, so a tool can pack for a game by
// naming it.

package archive

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
)

// FATVersion is the index's format, stored as its first four bytes: FAT3 in WD1, FAT5 in WD2 and Legion.
type FATVersion uint32

const (
	FAT3 FATVersion = 0x46415433
	FAT5 FATVersion = 0x46415435
)

func (v FATVersion) String() string {
	switch v {
	case FAT3:
		return "FAT3"
	case FAT5:
		return "FAT5"
	}
	return fmt.Sprintf("magic 0x%X", uint32(v))
}

// Hash is the name hash archives of v index files by: FNV-1 (64-bit) of the lowercase path with backslashes. FAT3
// keeps its low 32 bits; FAT5 sets its top three bits to 101.
func (v FATVersion) Hash(path string) uint64 {
	h := fnv.New64()
	h.Write([]byte(strings.ToLower(strings.ReplaceAll(path, "/", `\`))))
	sum := h.Sum64()
	if v == FAT3 {
		return sum & 0xFFFFFFFF
	}
	return sum&0x1FFFFFFFFFFFFFFF | 0xA000000000000000
}

// TableVersion is the layout of the index's entries: 7, 8 (WD1), 11 (WD2) or 13 (Legion).
type TableVersion uint32

func (t TableVersion) String() string { return fmt.Sprintf("V%d", uint32(t)) }

// layout is how t packs an entry: the name hash takes hashBytes, the scheme ID schemeBits beside the uncompressed
// size in 32 bits, the offset the bits the compressed size leaves of 64.
func (t TableVersion) layout() (hashBytes int, schemeBits, sizeBits uint, ok bool) {
	switch t {
	case 7:
		return 4, 2, 30, true
	case 8:
		return 4, 3, 29, true
	case 11, 13:
		return 8, 2, 30, true
	}
	return 0, 0, 0, false
}

// Platform is the target platform an archive names; its ID depends on the FAT version.
type Platform uint8

const (
	PlatformAny Platform = iota
	PlatformWin32
	PlatformXenon
	PlatformPS3
	PlatformWin64
	PlatformWiiU
	PlatformOrbis
)

// platforms holds each platform's name and IDs in FAT3 and FAT5, -1 where the version has none.
var platforms = [...]struct {
	name       string
	fat3, fat5 int
}{
	PlatformAny:   {"Any", 0, 0},
	PlatformWin32: {"Win32", 1, -1},
	PlatformXenon: {"Xenon", 2, -1},
	PlatformPS3:   {"PS3", 3, -1},
	PlatformWin64: {"Win64", 4, 1},
	PlatformWiiU:  {"WiiU", 8, -1},
	PlatformOrbis: {"Orbis", -1, 3},
}

func (p Platform) String() string {
	if int(p) < len(platforms) {
		return platforms[p].name
	}
	return fmt.Sprintf("platform %d", uint8(p))
}

func (p Platform) id(v FATVersion) (uint8, bool) {
	if int(p) >= len(platforms) {
		return 0, false
	}
	id := platforms[p].fat5
	if v == FAT3 {
		id = platforms[p].fat3
	}
	return uint8(id), id >= 0
}

func platformOf(id uint8, v FATVersion) (Platform, bool) {
	for p := range Platform(len(platforms)) {
		if pid, ok := p.id(v); ok && pid == id {
			return p, true
		}
	}
	return 0, false
}

// CompressionVersion decides which compression schemes an archive's entries can use and their IDs.
type CompressionVersion uint8

func (c CompressionVersion) String() string { return fmt.Sprintf("V%d", uint8(c)) }

// NameHashVersion is a header field the games set per platform: 50 (WD1 PC), 55 (WD1 Xbox 360 and PS3), 56 and 58
// (WD1 Wii U), 70 (WD2, Legion).
type NameHashVersion uint8

func (n NameHashVersion) String() string { return fmt.Sprintf("V%d", uint8(n)) }

var nameHashVersions = []NameHashVersion{50, 55, 56, 58, 70}

// Dependency names another archive in a FAT5 header; Legion's london and london_cache name each other.
type Dependency struct {
	ArchiveHash, NameHash uint64
}

func (d Dependency) String() string {
	return fmt.Sprintf("Archive hash 0x%X, Name hash 0x%X", d.ArchiveHash, d.NameHash)
}

// Header is an index's metadata. ArchiveHash and Dependencies exist in FAT5 only.
type Header struct {
	Version      FATVersion
	Table        TableVersion
	Platform     Platform
	Compression  CompressionVersion
	NameHash     NameHashVersion
	ArchiveHash  uint64
	Dependencies []Dependency
}

const noArchiveHash = ^uint64(0)

// WD2Win64 is the header of Watch Dogs 2's archives on PC.
var WD2Win64 = Header{Version: FAT5, Table: 11, Platform: PlatformWin64, Compression: 6, NameHash: 70,
	ArchiveHash: noArchiveHash}

// Preset is the header of a set of the games' archives.
type Preset struct {
	Name, About string
	Header      Header
}

// Presets are the headers the games' archives use, as disrupt-bigfile names them.
var Presets = []Preset{
	{"wd1-win64", `all archives except "sound*" in the Windows release of WD1`,
		Header{Version: FAT3, Table: 8, Platform: PlatformWin64, Compression: 5, NameHash: 50}},
	{"wd1-win64-sound", `"sound*" archives in the Windows release of WD1`,
		Header{Version: FAT3, Table: 8, Platform: PlatformAny, Compression: 0, NameHash: 50}},
	{"wd1-wii-u", `all archives except "sound*" in the Wii U release of WD1`,
		Header{Version: FAT3, Table: 8, Platform: PlatformWiiU, Compression: 5, NameHash: 56}},
	{"wd1-wii-u-sound", `"sound*" archives in the Wii U release of WD1`,
		Header{Version: FAT3, Table: 8, Platform: PlatformAny, Compression: 0, NameHash: 56}},
	{"wd2-win64", `all archives except "sound*" in the Windows release of WD2`, WD2Win64},
	{"wd2-ps4", `all archives except "sound*" in the PS4 release of WD2`,
		Header{Version: FAT5, Table: 11, Platform: PlatformOrbis, Compression: 9, NameHash: 70,
			ArchiveHash: noArchiveHash}},
	{"wd2-sound", `"sound*" archives in WD2`,
		Header{Version: FAT5, Table: 11, Platform: PlatformAny, Compression: 0, NameHash: 70,
			ArchiveHash: noArchiveHash}},
	{"wdl-win64", `all archives except "london" and "london_cache" in the Windows release of Legion`,
		Header{Version: FAT5, Table: 13, Platform: PlatformWin64, Compression: 8, NameHash: 70,
			ArchiveHash: noArchiveHash}},
	{"wdl-win64-london", `the "worlds/london/london" archive in the Windows release of Legion`,
		Header{Version: FAT5, Table: 13, Platform: PlatformWin64, Compression: 8, NameHash: 70,
			ArchiveHash:  0xA7E2977F3F32B98E,
			Dependencies: []Dependency{{0xB78228C0B350CC14, 0xBE38E2B5954E5FA4}}}},
	{"wdl-win64-london-cache", `the "worlds/london/london_cache" archive in the Windows release of Legion`,
		Header{Version: FAT5, Table: 13, Platform: PlatformWin64, Compression: 8, NameHash: 70,
			ArchiveHash:  0xB78228C0B350CC14,
			Dependencies: []Dependency{{0xA7E2977F3F32B98E, 0xB05864FD230CEA67}}}},
}

// PresetHeader returns the header of the preset called name.
func PresetHeader(name string) (Header, bool) {
	for _, p := range Presets {
		if p.Name == name {
			h := p.Header
			h.Dependencies = slices.Clone(h.Dependencies)
			return h, true
		}
	}
	return Header{}, false
}

// validate reports a field the header's FAT version cannot store or no game uses.
func (h Header) validate() error {
	if h.Version != FAT3 && h.Version != FAT5 {
		return fmt.Errorf("unknown FAT version %s", h.Version)
	}
	if _, _, _, ok := h.Table.layout(); !ok {
		return fmt.Errorf("unknown table version %d", uint32(h.Table))
	}
	if _, ok := h.Platform.id(h.Version); !ok {
		return fmt.Errorf("platform %s is not supported for %s", h.Platform, h.Version)
	}
	if _, ok := schemeIDs[h.Compression]; !ok {
		return fmt.Errorf("unknown compression version %d", uint8(h.Compression))
	}
	if h.Version == FAT3 && (h.ArchiveHash != 0 || len(h.Dependencies) > 0) {
		return errors.New("FAT3 has no archive hash and no dependencies")
	}
	return nil
}

// String is the header on one line, as disrupt-bigfile's info --short prints it.
func (h Header) String() string {
	s := fmt.Sprintf("%s, Table %s, Platform %s, Compression %s, Name hash %s",
		h.Version, h.Table, h.Platform, h.Compression, h.NameHash)
	if h.Version == FAT5 {
		s += fmt.Sprintf(", Archive hash 0x%X, Dependencies [%s]", h.ArchiveHash, h.dependencies())
	}
	return s
}

// Details is the header one field per line, as disrupt-bigfile's info prints it.
func (h Header) Details() string {
	s := fmt.Sprintf("FAT version:         %s\nTable version:       %s\nPlatform:            %s\n"+
		"Compression version: %s\nName hash version:   %s\n",
		h.Version, h.Table, h.Platform, h.Compression, h.NameHash)
	if h.Version == FAT5 {
		s += fmt.Sprintf("Archive hash:        0x%X\nDependencies:        [%s]\n", h.ArchiveHash, h.dependencies())
	}
	return s
}

func (h Header) dependencies() string {
	parts := make([]string, len(h.Dependencies))
	for i, d := range h.Dependencies {
		parts[i] = d.String()
	}
	return strings.Join(parts, ", ")
}

// parseHeader reads the header at the start of index and returns it with its length. Every field is little-endian on
// every platform, the Wii U's included.
func parseHeader(index []byte) (Header, int, error) {
	le := binary.LittleEndian
	if len(index) < 12 {
		return Header{}, 0, errTruncated
	}
	h := Header{
		Version:     FATVersion(le.Uint32(index)),
		Table:       TableVersion(le.Uint32(index[4:])),
		Compression: CompressionVersion(index[9]),
		NameHash:    NameHashVersion(index[10]),
	}
	if h.Version != FAT3 && h.Version != FAT5 {
		return Header{}, 0, fmt.Errorf("bad magic 0x%X, expected 0x%X or 0x%X", uint32(h.Version), uint32(FAT3),
			uint32(FAT5))
	}
	platform, ok := platformOf(index[8], h.Version)
	if !ok {
		return Header{}, 0, fmt.Errorf("platform id %d is not supported for %s", index[8], h.Version)
	}
	h.Platform = platform
	if index[11] != 0 {
		return Header{}, 0, fmt.Errorf("unexpected padding byte 0x%X, expected 0x0", index[11])
	}
	at := 12
	if h.Version == FAT5 {
		if len(index) < at+12 {
			return Header{}, 0, errTruncated
		}
		h.ArchiveHash = le.Uint64(index[at:])
		count := int(le.Uint32(index[at+8:]))
		at += 12
		if count > (len(index)-at)/16 {
			return Header{}, 0, errTruncated
		}
		h.Dependencies = make([]Dependency, count)
		for i := range h.Dependencies {
			h.Dependencies[i] = Dependency{le.Uint64(index[at:]), le.Uint64(index[at+8:])}
			at += 16
		}
	}
	if err := h.validate(); err != nil {
		return Header{}, 0, err
	}
	return h, at, nil
}

func (h Header) appendTo(b []byte) []byte {
	le := binary.LittleEndian
	platform, _ := h.Platform.id(h.Version)
	b = le.AppendUint32(b, uint32(h.Version))
	b = le.AppendUint32(b, uint32(h.Table))
	b = append(b, platform, uint8(h.Compression), uint8(h.NameHash), 0)
	if h.Version == FAT5 {
		b = le.AppendUint64(b, h.ArchiveHash)
		b = le.AppendUint32(b, uint32(len(h.Dependencies)))
		for _, d := range h.Dependencies {
			b = le.AppendUint64(b, d.ArchiveHash)
			b = le.AppendUint64(b, d.NameHash)
		}
	}
	return b
}
