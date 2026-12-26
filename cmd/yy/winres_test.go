package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// yy.exe's Windows resources are the committed rsrc_windows_amd64.syso: the
// icon set of app.ico and a version resource describing the app. Task
// Manager, Explorer and the file's Properties page read the version
// resource; without it Windows shows yy as the hex id the shell derives
// from the exe's path and the file has no description or version. go tool
// mygo build keeps a .syso of the app's own instead of generating one, and
// go build links the committed file as it is, so the object lives in the
// repo. After changing app.ico or mygo.json, rewrite it with
//
//	YY_WINRES_UPDATE=1 go test ./cmd/yy -run TestWindowsResources -count=1
//
// and commit the result.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	// winResLang is en-US, the language the version strings are tagged
	// with; Windows shows them whatever the system's language.
	winResLang = 0x0409
)

func TestWindowsResources(t *testing.T) {
	icon, err := os.ReadFile("app.ico")
	if err != nil {
		t.Fatalf("read app.ico: %v", err)
	}
	images, err := parseICO(icon)
	if err != nil {
		t.Fatalf("app.ico: %v", err)
	}
	cfg := readManifest(t)
	want, err := buildWinRes(images, winVersion{
		description: cfg.Name,
		product:     cfg.Name,
		company:     "huangyuanyuan",
		copyright:   "Copyright (c) 2026 huangyuanyuan",
		version:     cfg.Version,
		exe:         cfg.Name + ".exe",
	})
	if err != nil {
		t.Fatalf("build resources: %v", err)
	}
	const path = "rsrc_windows_amd64.syso"
	if os.Getenv("YY_WINRES_UPDATE") == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is stale (committed %d bytes, generated %d); run YY_WINRES_UPDATE=1 go test ./cmd/yy -run TestWindowsResources -count=1", path, len(got), len(want))
	}
	types := resTypes(want)
	if types[rtIcon] != len(images) || types[rtGroupIcon] != 1 || types[rtVersion] != 1 {
		t.Fatalf("resources = %v, want %d icons, 1 group icon and 1 version resource", types, len(images))
	}
	for _, s := range []string{"FileDescription", cfg.Name, "FileVersion", cfg.Version} {
		if !bytes.Contains(want, utf16LE(s)) {
			t.Fatalf("version resource does not carry %q", s)
		}
	}
}

// appManifest is the part of mygo.json the resources repeat.
type appManifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func readManifest(t *testing.T) appManifest {
	t.Helper()
	raw, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var cfg appManifest
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse mygo.json: %v", err)
	}
	if cfg.Name == "" || cfg.Version == "" {
		t.Fatalf("mygo.json names no app (name %q, version %q)", cfg.Name, cfg.Version)
	}
	return cfg
}

func utf16LE(s string) []byte {
	out := make([]byte, 0, 2*len(s))
	for _, u := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

// icoImage is one image of an .ico file, kept as the file stores it: a BMP
// without its header or a PNG.
type icoImage struct {
	width, height, colors, reserved byte
	planes, bits                    uint16
	data                            []byte
}

// parseICO reads the images of an .ico file in directory order. Sizes of
// 256 are stored as 0 in the directory and stay 0, as RT_GROUP_ICON wants.
func parseICO(src []byte) ([]icoImage, error) {
	le := binary.LittleEndian
	if len(src) < 6 {
		return nil, errors.New("too short")
	}
	if reserved, typ := le.Uint16(src[0:]), le.Uint16(src[2:]); reserved != 0 || typ != 1 {
		return nil, fmt.Errorf("not an icon (reserved %d, type %d)", reserved, typ)
	}
	count := int(le.Uint16(src[4:]))
	if count == 0 || len(src) < 6+16*count {
		return nil, fmt.Errorf("bad image count %d", count)
	}
	images := make([]icoImage, 0, count)
	for i := 0; i < count; i++ {
		e := src[6+16*i:]
		size, off := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
		if size <= 0 || off < 0 || off+size > len(src) {
			return nil, fmt.Errorf("image %d out of bounds (offset %d, %d bytes)", i, off, size)
		}
		images = append(images, icoImage{
			width: e[0], height: e[1], colors: e[2], reserved: e[3],
			planes: le.Uint16(e[4:]), bits: le.Uint16(e[6:]),
			data: src[off : off+size],
		})
	}
	return images, nil
}

// winVersion is what the version resource says about yy.exe.
type winVersion struct {
	description string // FileDescription: the name Task Manager shows
	product     string // ProductName and InternalName
	company     string
	copyright   string
	version     string // "0.2.2"
	exe         string // OriginalFilename
}

// buildWinRes returns a COFF object with one .rsrc section: the icon images
// as RT_ICON, their directory as RT_GROUP_ICON and the version resource as
// RT_VERSION, all in winResLang. The Go linker of a Windows build folds the
// .rsrc sections of the main package's .syso files into the executable's
// resources. The object layout and the VS_VERSIONINFO encoding follow
// mygo's own generator (cmd/mygo/winres.go), a package main yy cannot
// import.
func buildWinRes(images []icoImage, v winVersion) ([]byte, error) {
	if len(images) == 0 || len(images) > 0xfffe {
		return nil, fmt.Errorf("%d icon images", len(images))
	}
	res := map[uint16]map[uint16][]byte{
		rtIcon:    {},
		rtVersion: {1: versionResource(v)},
	}
	var group bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&group, le, [3]uint16{0, 1, uint16(len(images))})
	for i, img := range images {
		id := uint16(i + 1)
		res[rtIcon][id] = img.data
		group.Write([]byte{img.width, img.height, img.colors, img.reserved})
		_ = binary.Write(&group, le, [2]uint16{img.planes, img.bits})
		_ = binary.Write(&group, le, uint32(len(img.data)))
		_ = binary.Write(&group, le, id)
	}
	res[rtGroupIcon] = map[uint16][]byte{1: group.Bytes()}

	// Three levels of directories (type, id, language), then the data
	// entries, then the data. Directory entries point at subdirectories by
	// section offset; data entries hold offsets the linker turns into
	// virtual addresses through the relocations listed for them.
	types := sortedResKeys(res)
	dirSize := func(n int) int { return 16 + 8*n }
	size := dirSize(len(types))
	count := 0
	for _, t := range types {
		size += dirSize(len(res[t])) + len(res[t])*dirSize(1)
		count += len(res[t])
	}
	dataAt := size + 16*count
	raw := make([]byte, dataAt)
	var relocs []uint32
	var data bytes.Buffer
	next := dirSize(len(types))
	entry := size
	le.PutUint16(raw[14:], uint16(len(types)))
	for i, t := range types {
		le.PutUint32(raw[16+8*i:], uint32(t))
		le.PutUint32(raw[20+8*i:], uint32(next)|0x80000000)
		ids := sortedResKeys(res[t])
		idDir := next
		le.PutUint16(raw[idDir+14:], uint16(len(ids)))
		next += dirSize(len(ids))
		for j, id := range ids {
			le.PutUint32(raw[idDir+16+8*j:], uint32(id))
			le.PutUint32(raw[idDir+20+8*j:], uint32(next)|0x80000000)
			le.PutUint16(raw[next+14:], 1)
			le.PutUint32(raw[next+16:], winResLang)
			le.PutUint32(raw[next+20:], uint32(entry))
			next += dirSize(1)
			for data.Len()%8 != 0 {
				data.WriteByte(0)
			}
			le.PutUint32(raw[entry:], uint32(dataAt+data.Len()))
			le.PutUint32(raw[entry+4:], uint32(len(res[t][id])))
			relocs = append(relocs, uint32(entry))
			entry += 16
			data.Write(res[t][id])
		}
	}
	raw = append(raw, data.Bytes()...)
	for len(raw)%4 != 0 {
		raw = append(raw, 0)
	}

	const headerSize, sectionHeaderSize = 20, 40
	var out bytes.Buffer
	rawAt := headerSize + sectionHeaderSize
	relocAt := rawAt + len(raw)
	symbolsAt := relocAt + 10*len(relocs)
	_ = binary.Write(&out, le, struct {
		Machine, Sections                   uint16
		Time, Symbols, SymbolCount          uint32
		OptionalHeaderSize, Characteristics uint16
	}{0x8664, 1, 0, uint32(symbolsAt), 1, 0, 0}) // amd64
	_ = binary.Write(&out, le, struct {
		Name                                        [8]byte
		VirtualSize, VirtualAddress, RawSize, RawAt uint32
		RelocAt, LineNumbersAt                      uint32
		Relocs, LineNumbers                         uint16
		Characteristics                             uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(len(raw)), uint32(rawAt), uint32(relocAt), 0, uint16(len(relocs)), 0, 0x40000040})
	out.Write(raw)
	for _, r := range relocs {
		_ = binary.Write(&out, le, r)         // VirtualAddress
		_ = binary.Write(&out, le, uint32(0)) // symbol 0: the section
		_ = binary.Write(&out, le, uint16(0x0003))
	}
	// The section symbol, then an empty string table.
	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&out, le, uint32(0)) // Value
	_ = binary.Write(&out, le, uint16(1)) // SectionNumber
	_ = binary.Write(&out, le, uint16(0)) // Type
	out.Write([]byte{3, 0})               // IMAGE_SYM_CLASS_STATIC, no aux symbols
	_ = binary.Write(&out, le, uint32(4))
	return out.Bytes(), nil
}

func sortedResKeys[V any](m map[uint16]V) []uint16 {
	keys := make([]uint16, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// resTypes reads the resource directory of a .rsrc object and counts the
// ids of each type.
func resTypes(obj []byte) map[uint16]int {
	le := binary.LittleEndian
	rawSize, rawAt := int(le.Uint32(obj[36:])), int(le.Uint32(obj[40:]))
	rsrc := obj[rawAt : rawAt+rawSize]
	out := map[uint16]int{}
	n := int(le.Uint16(rsrc[12:])) + int(le.Uint16(rsrc[14:]))
	for i := 0; i < n; i++ {
		typ := le.Uint32(rsrc[16+8*i:])
		off := le.Uint32(rsrc[20+8*i:]) &^ 0x80000000
		out[uint16(typ)] = int(le.Uint16(rsrc[off+12:])) + int(le.Uint16(rsrc[off+14:]))
	}
	return out
}

// versionResource encodes a VS_VERSIONINFO resource: fixed version numbers
// and one string table in winResLang.
func versionResource(v winVersion) []byte {
	nums := versionNumbers(v.version)
	fixed := make([]byte, 52)
	le := binary.LittleEndian
	le.PutUint32(fixed[0:], 0xFEEF04BD)                          // dwSignature
	le.PutUint32(fixed[4:], 0x00010000)                          // dwStrucVersion
	le.PutUint32(fixed[8:], uint32(nums[0])<<16|uint32(nums[1])) // dwFileVersionMS
	le.PutUint32(fixed[12:], uint32(nums[2])<<16|uint32(nums[3]))
	copy(fixed[16:24], fixed[8:16])      // dwProductVersion
	le.PutUint32(fixed[24:], 0x3F)       // dwFileFlagsMask
	le.PutUint32(fixed[32:], 0x00040004) // dwFileOS: VOS_NT_WINDOWS32
	le.PutUint32(fixed[36:], 1)          // dwFileType: VFT_APP

	var table []verNode
	for _, s := range [][2]string{
		{"CompanyName", v.company},
		{"FileDescription", v.description},
		{"FileVersion", v.version},
		{"InternalName", v.product},
		{"LegalCopyright", v.copyright},
		{"OriginalFilename", v.exe},
		{"ProductName", v.product},
		{"ProductVersion", v.version},
	} {
		if s[1] == "" {
			continue
		}
		text := utf16.Encode([]rune(s[1] + "\x00"))
		value := make([]byte, 2*len(text))
		for i, u := range text {
			le.PutUint16(value[2*i:], u)
		}
		table = append(table, verNode{key: s[0], text: true, value: value, valueLen: len(text)})
	}
	// A string table's key is its language and code page, 1200 for
	// Unicode, as 040904b0 for en-US.
	root := verNode{key: "VS_VERSION_INFO", value: fixed, valueLen: len(fixed), children: []verNode{
		{key: "StringFileInfo", text: true, children: []verNode{
			{key: fmt.Sprintf("%04x%04x", winResLang, 1200), text: true, children: table},
		}},
		{key: "VarFileInfo", text: true, children: []verNode{
			{key: "Translation", value: []byte{winResLang & 0xff, winResLang >> 8, 0xB0, 0x04}, valueLen: 4},
		}},
	}}
	return root.encode()
}

// versionNumbers turns "0.2.2" into four numbers, ignoring a suffix after
// a hyphen such as "0.2.2-beta".
func versionNumbers(v string) [4]uint16 {
	var out [4]uint16
	v, _, _ = strings.Cut(v, "-")
	for i, part := range strings.SplitN(v, ".", 4) {
		n, _ := strconv.Atoi(part)
		out[i] = uint16(n)
	}
	return out
}

// verNode is a node of a version resource: a length, the length of its
// value, its type, a UTF-16 key, the value and child nodes, each aligned
// on 32 bits.
type verNode struct {
	key      string
	text     bool
	value    []byte
	valueLen int // in bytes for binary values, in characters for text
	children []verNode
}

func (n verNode) encode() []byte {
	b := make([]byte, 6)
	for _, u := range utf16.Encode([]rune(n.key + "\x00")) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	pad := func() {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
	}
	pad()
	b = append(b, n.value...)
	for _, child := range n.children {
		pad()
		b = append(b, child.encode()...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], uint16(n.valueLen))
	if n.text {
		binary.LittleEndian.PutUint16(b[4:], 1)
	}
	return b
}
