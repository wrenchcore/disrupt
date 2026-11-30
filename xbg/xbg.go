// Package xbg reads the engine's XBG meshes into flat triangles in world meters, grouped by material, so a tool can
// draw them; the in-game map is a few such meshes.
//
// An XBG file starts with "MOEG" and holds a mesh the engine draws. The layout of its sections is not known, so Parse
// finds the records it needs by their fixed fields and sizes instead of walking the file. What it reads, found in the
// map's files of WD2 1.17:
//
//	submesh   u16 id (the material's index), u16 0x018a, u32 vertex stride, u32 0, u32 triangles,
//	          u32 indices (3 per triangle), u32 first index, u16 vertices of the mesh, u16 first vertex,
//	          u32 last vertex; the 40 bytes before it, after 4 zero bytes, are its bounds as center xyz, radius,
//	          min xyz, max xyz in float32. Each submesh is written twice.
//	vertices  u32 bytes, then vertices of the stride, each starting with int16 x, y, z: the coordinate times
//	          32767 over the largest absolute coordinate of the mesh's bounds (measured: the decoded vertices
//	          touch the bounds on both ends of x and y in every map mesh).
//	indices   u32 bytes, then u16 indices into the whole vertex buffer.
//	material  u32 hash, u32 length, the name ending in a zero (the length counts it), padding to 4 bytes, u32 the
//	          material's index; named before the submeshes.
//
// Only x and y of each corner are kept. Material names are found by their "InGameMap_" prefix, so a mesh from
// elsewhere gets its materials as "material <index>".
package xbg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

var magic = []byte("MOEG")

const (
	submeshFlags = 0x018a
	boundsBytes  = 40
)

// Mesh is the triangles of an XBG file in world meters, grouped by material name.
type Mesh struct {
	Parts []Part
	// Min and Max bound every vertex.
	Min, Max [3]float64
}

// Part is the triangles of one material: Triangles holds three corners each, x and y in meters.
type Part struct {
	Material  string
	Triangles [][3][2]float64
}

type submesh struct {
	id                  int
	stride              int
	indices, firstIndex int
	vertices            int
	min, max            [3]float64
}

// Parse decodes the triangles of an XBG file.
func Parse(data []byte) (Mesh, error) {
	if !bytes.HasPrefix(data, magic) {
		return Mesh{}, errors.New("xbg:not an XBG mesh")
	}
	subs := findSubmeshes(data)
	if len(subs) == 0 {
		return Mesh{}, errors.New("xbg:the mesh has no submeshes")
	}
	stride, total, wanted := subs[0].stride, subs[0].vertices, 0
	for _, s := range subs {
		if s.stride != stride || s.vertices != total {
			return Mesh{}, errors.New("xbg:the submeshes share no vertex buffer")
		}
		wanted = max(wanted, s.firstIndex+s.indices)
	}
	vertices, indices, err := findBuffers(data, stride*total, wanted)
	if err != nil {
		return Mesh{}, err
	}
	names := materialNames(data)
	mesh := Mesh{Min: subs[0].min, Max: subs[0].max}
	for _, s := range subs {
		for i := range 3 {
			mesh.Min[i] = math.Min(mesh.Min[i], s.min[i])
			mesh.Max[i] = math.Max(mesh.Max[i], s.max[i])
		}
	}
	// Positions are quantised around the origin, the largest coordinate of the bounds being int16's maximum.
	reach := 0.0
	for i := range 3 {
		reach = math.Max(reach, math.Max(math.Abs(mesh.Min[i]), math.Abs(mesh.Max[i])))
	}
	for _, s := range subs {
		part := Part{Material: names[s.id]}
		if part.Material == "" {
			part.Material = fmt.Sprintf("material %d", s.id)
		}
		corner := func(index int) ([2]float64, error) {
			if index >= total {
				return [2]float64{}, errors.New("xbg:an index points past the vertices")
			}
			v := vertices[index*stride:]
			var p [2]float64
			for axis := range 2 {
				q := float64(int16(binary.LittleEndian.Uint16(v[axis*2:])))
				p[axis] = q / math.MaxInt16 * reach
			}
			return p, nil
		}
		for t := range s.indices / 3 {
			var tri [3][2]float64
			for c := range 3 {
				at := (s.firstIndex + t*3 + c) * 2
				if tri[c], err = corner(int(binary.LittleEndian.Uint16(indices[at:]))); err != nil {
					return Mesh{}, err
				}
			}
			part.Triangles = append(part.Triangles, tri)
		}
		mesh.Parts = append(mesh.Parts, part)
	}
	return mesh, nil
}

// findSubmeshes finds the submesh records by their fixed fields; the second copy of each is skipped.
func findSubmeshes(data []byte) []submesh {
	var out []submesh
	seen := map[int]bool{}
	u16 := func(at int) int { return int(binary.LittleEndian.Uint16(data[at:])) }
	u32 := func(at int) int { return int(binary.LittleEndian.Uint32(data[at:])) }
	for at := boundsBytes + 4; at+36 <= len(data); at += 2 {
		if u16(at+2) != submeshFlags || u32(at+8) != 0 {
			continue
		}
		s := submesh{id: u16(at), stride: u32(at + 4), indices: u32(at + 16), firstIndex: u32(at + 20),
			vertices: u16(at + 24)}
		if s.stride < 8 || s.stride > 64 || s.indices == 0 || s.indices != 3*u32(at+12) || s.vertices == 0 {
			continue
		}
		if seen[s.id] {
			continue
		}
		bounds := at - 4 - boundsBytes
		for i := range 3 {
			s.min[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(data[bounds+16+i*4:])))
			s.max[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(data[bounds+28+i*4:])))
		}
		seen[s.id] = true
		out = append(out, s)
	}
	return out
}

// findBuffers finds the vertex buffer of vertexBytes and the index buffer of at least indexCount indices behind it.
func findBuffers(data []byte, vertexBytes, indexCount int) (vertices, indices []byte, err error) {
	for at := 0; at+4 <= len(data); at += 4 {
		if int(binary.LittleEndian.Uint32(data[at:])) != vertexBytes {
			continue
		}
		ib := at + 4 + vertexBytes
		if ib+4 > len(data) {
			continue
		}
		indexBytes := int(binary.LittleEndian.Uint32(data[ib:]))
		if indexBytes < indexCount*2 || ib+4+indexBytes > len(data) {
			continue
		}
		return data[at+4 : ib], data[ib+4 : ib+4+indexBytes], nil
	}
	return nil, nil, errors.New("xbg:the mesh's buffers are not where its submeshes say")
}

// materialNames maps a material's index to its name, such as "InGameMap_Road_Default_SF".
func materialNames(data []byte) map[int]string {
	names := map[int]string{}
	for at := 8; at+8 < len(data); at++ {
		n := int(binary.LittleEndian.Uint32(data[at:]))
		start := at + 4
		index := (start + n + 3) &^ 3
		if n < 4 || n > 128 || index+4 > len(data) || data[start+n-1] != 0 ||
			!bytes.HasPrefix(data[start:], []byte("InGameMap_")) {
			continue
		}
		names[int(binary.LittleEndian.Uint32(data[index:]))] = string(data[start : start+n-1])
		at = index
	}
	return names
}
