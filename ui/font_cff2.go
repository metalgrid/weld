package ui

import (
	"cmp"
	"encoding/binary"
	"slices"
)

// x/image/sfnt v0.49 only parses CFF1 outlines. For a trusted CFF2 face,
// check the container and the CFF2 header here. FreeType interprets the
// dictionaries, charstrings and variation data when the window uses the face.
func validCFF2Container(data []byte) bool {
	if len(data) < 12 || string(data[:4]) != "OTTO" {
		return false
	}
	be := binary.BigEndian
	count := int(be.Uint16(data[4:]))
	end := 12 + 16*count
	if end > len(data) {
		return false
	}
	type span struct{ start, end uint64 }
	tables := make(map[string][]byte, count)
	ranges := make([]span, 0, count)
	for i := range count {
		record := data[12+16*i:]
		tag := string(record[:4])
		start := uint64(be.Uint32(record[8:]))
		stop := start + uint64(be.Uint32(record[12:]))
		if _, duplicate := tables[tag]; duplicate || start%4 != 0 || start < uint64(end) || stop > uint64(len(data)) {
			return false
		}
		tables[tag] = data[start:stop]
		if stop > start {
			ranges = append(ranges, span{start, stop})
		}
	}
	slices.SortFunc(ranges, func(a, b span) int { return cmp.Compare(a.start, b.start) })
	for i := 1; i < len(ranges); i++ {
		if ranges[i].start < ranges[i-1].end {
			return false
		}
	}
	for tag, minimum := range map[string]int{"cmap": 12, "head": 54, "hhea": 36, "hmtx": 4, "maxp": 6, "name": 6, "OS/2": 78, "post": 32} {
		if len(tables[tag]) < minimum {
			return false
		}
	}
	cff := tables["CFF2"]
	if len(cff) < 5 || cff[0] != 2 || cff[1] != 0 || cff[2] != 5 || tables["CFF "] != nil || tables["glyf"] != nil {
		return false
	}
	top := int(be.Uint16(cff[3:]))
	if top == 0 || 5+top+4 > len(cff) {
		return false
	}
	// The Global Subrs INDEX follows the Top DICT. Its offsets are one-based.
	index := cff[5+top:]
	n := uint64(be.Uint32(index))
	if n == 0 {
		return true
	}
	if len(index) < 5 {
		return false
	}
	width := uint64(index[4])
	first := 5 + (n+1)*width
	if width < 1 || width > 4 || first > uint64(len(index)) {
		return false
	}
	var previous uint64
	for i := range n + 1 {
		var offset uint64
		for _, b := range index[5+i*width : 5+(i+1)*width] {
			offset = offset<<8 | uint64(b)
		}
		if i == 0 && offset != 1 || offset < previous || offset > uint64(len(index))-first+1 {
			return false
		}
		previous = offset
	}
	return true
}
