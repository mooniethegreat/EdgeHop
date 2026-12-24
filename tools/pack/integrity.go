package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"path/filepath"
)

// Check what was actually sealed, without assuming an ad hoc build has a
// developer certificate. This is an integrity check, not a Gatekeeper test.
func checkSignature(slice []byte, off uint32, build string) {
	be := binary.BigEndian.Uint32
	blob := slice[off:]
	if be(blob) != 0xfade0cc0 {
		panic("invalid embedded signature")
	}
	var dir, req []byte
	for i := uint32(0); i < be(blob[8:]); i++ {
		record := blob[12+i*8:]
		slot := blob[be(record[4:]):]
		slot = slot[:be(slot[4:])]
		switch be(record) {
		case 0:
			dir = slot
		case 2:
			req = slot
		}
	}
	if be(dir) != 0xfade0c02 || be(dir[12:])&2 == 0 || dir[36] != 32 || dir[37] != 2 {
		panic("expected ad hoc SHA-256")
	}
	start, count, limit := be(dir[16:]), be(dir[28:]), be(dir[32:])
	page := uint32(1) << dir[39]
	if limit != off || count != (limit+page-1)/page || be(dir[24:]) < 3 {
		panic("coverage")
	}
	check := func(offset uint32, data []byte) {
		sum := sha256.Sum256(data)
		if !bytes.Equal(dir[offset:offset+32], sum[:]) {
			panic("code directory hash mismatch")
		}
	}
	for i := uint32(0); i < count; i++ {
		check(start+i*32, slice[i*page:min(limit, (i+1)*page)])
	}
	root := filepath.Join(build, "EdgeHop.app", "Contents")
	check(start-32, load(filepath.Join(root, "Info.plist")))
	check(start-64, req)
	check(start-96, load(filepath.Join(root, "_CodeSignature", "CodeResources")))
	fmt.Printf("Matched %d code pages, Info.plist, requirements and resources.\n", count)
}
