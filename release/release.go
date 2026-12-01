// Package release reads which build of Watch Dogs 2 an installation is, from the version.ini its archives carry, so
// a tool made for one build can refuse the others before it reads their files.
//
// The engine reads version.ini through its file system (InstallPackageManagerNative.cpp), so the newest archive that
// has one wins, as for any file; every patch brings its own. It is INI text (WD2's archives, read on 2026-12-02):
//
//	[Version]
//	name=wd2-game-rel-pc-189     the build, here patch 1.17 (patch2.dat); patch.dat has 178, common.dat 76
//	[Binaries]
//	changelist=1088394           the engine's source revision
//	[Gamedata]
//	changelist=619785            the data's source revision
//
// The executables carry no usable version: bin\WatchDogs2.exe's version resource says 0.1.0.1, and
// bin\Disrupt_64.dll has none.
package release

import (
	"bufio"
	"bytes"
	"errors"
	"strings"

	"github.com/wrenchcore/disrupt/archive"
)

// Path is version.ini's path in the game's archives.
const Path = "version.ini"

// Release is one build of the game as its version.ini names it.
type Release struct {
	// Name of the build, such as "wd2-game-rel-pc-189".
	Name string
	// BinariesChangelist is the engine's source revision, such as "1088394".
	BinariesChangelist string
	// GamedataChangelist is the data's source revision, such as "619785".
	GamedataChangelist string
}

// ErrNoVersion means the archives hold no version.ini or it names no build.
var ErrNoVersion = errors.New("the game's archives name no build")

// Read finds the build of the game whose archives s holds.
func Read(s archive.Stack) (Release, error) {
	data, ok, err := s.Read(Path)
	if err != nil {
		return Release{}, err
	}
	if !ok {
		return Release{}, ErrNoVersion
	}
	return Parse(data)
}

// Parse reads version.ini's text; keys outside the three it knows are ignored.
func Parse(data []byte) (Release, error) {
	var r Release
	section := ""
	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if name, ok := strings.CutPrefix(line, "["); ok {
			section, _ = strings.CutSuffix(name, "]")
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case section == "Version" && key == "name":
			r.Name = value
		case section == "Binaries" && key == "changelist":
			r.BinariesChangelist = value
		case section == "Gamedata" && key == "changelist":
			r.GamedataChangelist = value
		}
	}
	if r.Name == "" {
		return Release{}, ErrNoVersion
	}
	return r, nil
}
