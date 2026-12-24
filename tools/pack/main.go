// Package the two Go Mach-O files into a universal bundle without needing Xcode.
// Only the Mach-O payload is executable inside the distribution zip.
package main

import (
	"archive/zip"
	"bytes"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func load(path string) []byte { b, e := os.ReadFile(path); must(e); return b }
func save(path string, b []byte) {
	must(os.MkdirAll(filepath.Dir(path), 0755))
	must(os.WriteFile(path, b, 0644))
}
func big(w io.Writer, x any)    { must(binary.Write(w, binary.BigEndian, x)) }
func little(w io.Writer, x any) { must(binary.Write(w, binary.LittleEndian, x)) }
func icon(size int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, n int
			for i := 0; i < 4; i++ {
				for j := 0; j < 4; j++ {
					u := (float64(x) + float64(i)/4 + .125) * 100 / float64(size)
					v := (float64(y) + float64(j)/4 + .125) * 100 / float64(size)
					if math.Hypot(max(math.Abs(u-50)-27, 0), max(math.Abs(v-50)-27, 0)) > 21 {
						continue
					}
					n++
					// MunarLabs mark in its native 42 by 30 view box.
					mx, my := (u-50)/1.72+21, (v-50)/1.72+15
					shift := (28 - my) * 12 / 26
					slashes := my >= 2 && my <= 28 && ((mx >= shift && mx <= shift+8) || (mx >= shift+11 && mx <= shift+19))
					peak := my >= 4 && my <= 28 && mx >= 22+(28-my)*11/24 && mx <= 42-(28-my)*9/24
					if my > 21 && mx > 32-(my-21)*3/7 && mx < 32+(my-21)*2/7 {
						peak = false
					}
					switch {
					case slashes:
						r += 237
						g += 234
						b += 225
					case peak:
						r += 255
						g += 197
						b += 145
					default:
						shade := int(9 + 14*(100-v)/100)
						r += shade
						g += shade
						b += shade - 1
					}
				}
			}
			if n != 0 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(n * 255 / 16)})
			}
		}
	}
	var out bytes.Buffer
	must(png.Encode(&out, img))
	return out.Bytes()
}
func icons(build, resources string) {
	var ico, blobs, icns bytes.Buffer
	sizes := []int{16, 32, 48, 64, 128, 256}
	little(&ico, [3]uint16{0, 1, uint16(len(sizes))})
	for _, s := range sizes {
		b := icon(s)
		ico.Write([]byte{byte(s), byte(s), 0, 0})
		little(&ico, [2]uint16{1, 32})
		little(&ico, [2]uint32{uint32(len(b)), uint32(6 + 16*len(sizes) + blobs.Len())})
		blobs.Write(b)
	}
	ico.Write(blobs.Bytes())
	save(filepath.Join(build, "EdgeHop.ico"), ico.Bytes())
	for i, k := range []string{"icp4", "icp5", "icp6", "ic07", "ic08", "ic09", "ic10"} {
		b := icon(16 << i)
		icns.WriteString(k)
		big(&icns, uint32(len(b)+8))
		icns.Write(b)
	}
	var iconset bytes.Buffer
	iconset.WriteString("icns")
	big(&iconset, uint32(icns.Len()+8))
	iconset.Write(icns.Bytes())
	save(filepath.Join(resources, "EdgeHop.icns"), iconset.Bytes())
}
func universal(build, app string) {
	var out bytes.Buffer
	big(&out, [2]uint32{0xcafebabe, 2})
	offset := uint32(16384)
	var all [][]byte
	for i, name := range []string{"amd64", "arm64"} {
		b := load(filepath.Join(build, "edgehop-"+name))
		f, e := macho.NewFile(bytes.NewReader(b))
		must(e)
		if f.Cpu != []macho.Cpu{macho.CpuAmd64, macho.CpuArm64}[i] || f.Type != macho.TypeExec {
			panic("wrong architecture")
		}
		big(&out, [5]uint32{uint32(f.Cpu), f.SubCpu, offset, uint32(len(b)), 14})
		all = append(all, b)
		offset = (offset + uint32(len(b)) + 16383) &^ 16383
	}
	for _, b := range all {
		out.Write(make([]byte, (-out.Len())&16383))
		out.Write(b)
	}
	save(filepath.Join(app, "Contents", "MacOS", "EdgeHop"), out.Bytes())
}
func archive(app, dest string) {
	f, e := os.Create(dest)
	must(e)
	w := zip.NewWriter(f)
	must(filepath.WalkDir(app, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(filepath.Dir(app), path)
		must(e)
		h := &zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate}
		h.SetMode(0644)
		if h.Name == "EdgeHop.app/Contents/MacOS/EdgeHop" {
			h.SetMode(0755)
		}
		h.ModifiedDate = (2026-1980)<<9 | 12<<5 | 24
		z, e := w.CreateHeader(h)
		must(e)
		_, e = z.Write(load(path))
		return e
	}))
	must(w.Close())
	must(f.Close())
}
func verify(build, dest string) {
	exe, e := pe.Open(filepath.Join(build, "EdgeHop.exe"))
	must(e)
	defer exe.Close()
	if exe.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || exe.OptionalHeader.(*pe.OptionalHeader64).Subsystem != 2 || exe.Section(".rsrc") == nil {
		panic("Windows GUI resources missing")
	}
	z, e := zip.OpenReader(dest)
	must(e)
	defer z.Close()
	files := map[string]bool{}
	for _, f := range z.File {
		r, e := f.Open()
		must(e)
		b, e := io.ReadAll(r)
		must(e)
		must(r.Close())
		files[f.Name] = true
		if f.Name == "EdgeHop.app/Contents/MacOS/EdgeHop" {
			if f.Mode().Perm() != 0755 {
				panic("missing executable bit")
			}
			mac, e := macho.NewFatFile(bytes.NewReader(b))
			must(e)
			seen := map[macho.Cpu]bool{}
			for _, a := range mac.Arches {
				if a.Type != macho.TypeExec {
					panic("not executable")
				}
				for _, load := range a.Loads {
					if a.ByteOrder.Uint32(load.Raw()) == 0x1d {
						checkSignature(b[a.Offset:a.Offset+a.Size], a.ByteOrder.Uint32(load.Raw()[8:]), build)
						seen[a.Cpu] = true
					}
				}
			}
			if !seen[macho.CpuArm64] || !seen[macho.CpuAmd64] {
				panic("missing signed architecture")
			}
		}
	}
	for _, s := range []string{"Info.plist", "MacOS/EdgeHop", "Resources/EdgeHop.icns", "_CodeSignature/CodeResources"} {
		if !files["EdgeHop.app/Contents/"+s] {
			panic("missing " + s)
		}
	}
	fmt.Println("Verified Windows GUI resources and Mac zip, universal Mach-O signatures and executable mode.")
}
func main() {
	build := os.Args[2]
	app := filepath.Join(build, "EdgeHop.app")
	dest := filepath.Join(os.Args[3], "EdgeHop-Mac.zip")
	switch os.Args[1] {
	case "prepare":
		icons(build, filepath.Join(app, "Contents", "Resources"))
		universal(build, app)
	case "zip":
		archive(app, dest)
		verify(build, dest)
	default:
		panic("expected prepare or zip")
	}
}
