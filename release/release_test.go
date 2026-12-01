// Tests of Parse: patch 1.17's version.ini, copied from patch2.dat on 2026-12-02 with its CRLF line ends, gives its
// build and changelists; a file without [Version] name is ErrNoVersion.
package release

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	got, err := Parse([]byte("[Version]\r\nname=wd2-game-rel-pc-189\r\n[Binaries]\r\nchangelist=1088394\r\n" +
		"[Gamedata]\r\nchangelist=619785\r\n"))
	want := Release{Name: "wd2-game-rel-pc-189", BinariesChangelist: "1088394", GamedataChangelist: "619785"}
	if err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	if _, err := Parse([]byte("[Binaries]\nchangelist=1\n")); !errors.Is(err, ErrNoVersion) {
		t.Errorf("a file naming no build: got %v, want ErrNoVersion", err)
	}
}
