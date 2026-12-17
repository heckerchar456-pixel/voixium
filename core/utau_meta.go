package syllafmt

// UTAU / OpenUtau voicebank metadata: character.yaml and character.txt give
// the name, the author and the icon of a bank.

import (
	"bytes"
	"image"
	"image/png"
	"path"
	"sort"
	"strings"

	_ "image/gif"
	_ "image/jpeg"

	_ "golang.org/x/image/bmp"
)

// utauMeta is what one character.yaml / character.txt declares.
type utauMeta struct {
	found                              bool
	dir                                string // folder of the file; image paths are relative to it
	name, image, portrait, author, web string
}

// merge keeps the metadata closest to the bank root when a zip has several.
func (m *utauMeta) merge(n utauMeta) {
	if !n.found {
		return
	}
	if !m.found || len(n.dir) < len(m.dir) {
		*m = n
	}
}

// parseUtauMeta reads top-level "key: value" (yaml, sep ':') or "key=value"
// (character.txt, sep '=') lines.
func parseUtauMeta(dir, text string, sep byte) utauMeta {
	m := utauMeta{dir: dir}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '-' || line[0] == '#' {
			continue // nested yaml, list items and comments
		}
		k, v, ok := strings.Cut(line, string(sep))
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if i := strings.Index(v, " #"); i >= 0 && sep == ':' && !strings.HasPrefix(v, `"`) && !strings.HasPrefix(v, "'") {
			v = strings.TrimSpace(v[:i])
		}
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if v == "" || v == "null" || v == "~" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "name":
			m.name = v
		case "image", "icon":
			m.image = v
		case "portrait":
			m.portrait = v
		case "author":
			m.author = v
		case "web", "website":
			m.web = v
		default:
			continue
		}
		m.found = true
	}
	return m
}

// Name is the bank's name from character.yaml, else character.txt ("" if none).
func (b *UtauBank) Name() string {
	if b.yamlMeta.name != "" {
		return b.yamlMeta.name
	}
	return b.txtMeta.name
}

// Author is the bank's author from character.yaml, else character.txt.
func (b *UtauBank) Author() string {
	if b.yamlMeta.author != "" {
		return b.yamlMeta.author
	}
	return b.txtMeta.author
}

// Avatar returns the bank's icon as PNG or JPEG bytes (nil if it has none).
// It follows "image:" then "portrait:" of character.yaml, then character.txt,
// then falls back to an icon.* / image.* / portrait.* file near the root.
// UTAU icons are often BMP, which the UI cannot decode, so BMP becomes PNG.
func (b *UtauBank) Avatar() []byte {
	for _, m := range []utauMeta{b.yamlMeta, b.txtMeta} {
		for _, img := range []string{m.image, m.portrait} {
			if img == "" {
				continue
			}
			if raw, err := b.read(path.Join(m.dir, cleanZipPath(sjis([]byte(img))))); err == nil && len(raw) > 0 {
				return avatarBytes(raw)
			}
		}
	}
	var cands []string
	for n := range b.names {
		base := strings.ToLower(path.Base(n))
		stem := strings.TrimSuffix(base, path.Ext(base))
		switch path.Ext(base) {
		case ".png", ".jpg", ".jpeg", ".bmp", ".gif":
			if stem == "icon" || stem == "image" || stem == "portrait" || stem == "character" {
				cands = append(cands, n)
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		di, dj := strings.Count(cands[i], "/"), strings.Count(cands[j], "/")
		if di != dj {
			return di < dj
		}
		return cands[i] < cands[j]
	})
	for _, n := range cands {
		if raw, err := b.read(n); err == nil && len(raw) > 0 {
			return avatarBytes(raw)
		}
	}
	return nil
}

// avatarBytes keeps PNG/JPEG as they are and converts the rest to PNG.
func avatarBytes(raw []byte) []byte {
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil || format == "png" || format == "jpeg" {
		return raw
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return raw
	}
	return out.Bytes()
}
