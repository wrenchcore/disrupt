// Tests of Parse. No game file is checked in, so fakeMesh builds a mesh in the layout xbg.go describes for the
// in-game map's files: one material, one submesh, one triangle, bounds reaching 1000 m.
//
// The corners must come back within 5 cm of where they were put: positions are quantised to int16 over the bounds,
// about 3 cm a step at that size. A file without the "MOEG" magic is refused.

package xbg

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// streetMaterial is the map's material of streets.
const streetMaterial = "InGameMap_Road_Default_SF"

// fakeMesh builds an XBG file as the map's are laid out: one material, one submesh holding one triangle whose
// corners are the given world points; the bounds reach 1000 m.
func fakeMesh(material string, corners [3][2]float64) []byte {
	var b bytes.Buffer
	le := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("MOEG")
	le(uint32(0))
	le(uint32(0x1234)) // hash
	le(uint32(len(material) + 1))
	b.WriteString(material)
	b.WriteByte(0)
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
	le(uint32(0)) // material index
	const reach = 1000
	bounds := []float32{0, 0, 0, reach, -reach, -reach, -1, reach, reach, 1}
	le(bounds)
	le(uint32(0))
	const stride = 20
	le(uint16(0))
	le(uint16(submeshFlags))
	le([]uint32{stride, 0, 1, 3, 0})
	le(uint16(3))
	le(uint16(0))
	le(uint32(2))
	le(uint32(3 * stride))
	for _, c := range corners {
		v := make([]byte, stride)
		binary.LittleEndian.PutUint16(v[0:], uint16(int16(math.Round(c[0]/reach*math.MaxInt16))))
		binary.LittleEndian.PutUint16(v[2:], uint16(int16(math.Round(c[1]/reach*math.MaxInt16))))
		b.Write(v)
	}
	le(uint32(6))
	le([]uint16{0, 1, 2})
	return b.Bytes()
}

func TestParseDecodesQuantisedCorners(t *testing.T) {
	corners := [3][2]float64{{-500, 250}, {1000, -1000}, {0, 0}}
	mesh, err := Parse(fakeMesh(streetMaterial, corners))
	if err != nil {
		t.Fatal(err)
	}
	if len(mesh.Parts) != 1 || mesh.Parts[0].Material != streetMaterial || len(mesh.Parts[0].Triangles) != 1 {
		t.Fatalf("parts %+v", mesh.Parts)
	}
	for i, c := range mesh.Parts[0].Triangles[0] {
		if math.Abs(c[0]-corners[i][0]) > 0.05 || math.Abs(c[1]-corners[i][1]) > 0.05 {
			t.Errorf("corner %d = %v, want %v", i, c, corners[i])
		}
	}
}

func TestParseRefusesOtherFiles(t *testing.T) {
	if _, err := Parse([]byte("not a mesh")); err == nil {
		t.Fatal("read a file that is no mesh")
	}
}
