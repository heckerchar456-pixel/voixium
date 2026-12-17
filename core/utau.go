package syllafmt

// UTAU CV/VCV concatenative TTS (flat pitch, kana input).

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
)

type otoEntry struct {
	file                                string
	offset, consonant, cutoff, pre, ovl float64 // ms
}

type UtauBank struct {
	fsys     fs.FS
	names    map[string]string    // decoded name -> name inside fsys
	zfiles   map[string]*zip.File // decoded name -> zip entry (zip banks only)
	lower    map[string]string    // lowercase decoded name -> decoded name
	aliases  map[string]otoEntry
	suffixes []string
	closer   io.Closer
	colors   map[string][]utauAffix
	Color    string // selected voice color, "" = default
}

// sjis decodes legacy text (oto.ini, character.txt...): UTF-8 as is, then
// Shift-JIS, then GBK for Chinese banks.
func sjis(b []byte) string {
	if utf8.Valid(b) {
		return strings.TrimPrefix(string(b), "\ufeff")
	}
	if out, err := japanese.ShiftJIS.NewDecoder().Bytes(b); err == nil && !strings.ContainsRune(string(out), utf8.RuneError) {
		return string(out)
	}
	if out, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil && !strings.ContainsRune(string(out), utf8.RuneError) {
		return string(out)
	}
	out, err := japanese.ShiftJIS.NewDecoder().Bytes(b)
	if err != nil {
		out, _ = charmap.ISO8859_1.NewDecoder().Bytes(b)
	}
	return string(out)
}

// cleanZipPath normalizes an archive member name: Windows backslashes,
// leading "./" or "/" and doubled slashes.
func cleanZipPath(n string) string {
	n = strings.ReplaceAll(n, "\\", "/")
	for strings.Contains(n, "//") {
		n = strings.ReplaceAll(n, "//", "/")
	}
	for strings.HasPrefix(n, "./") || strings.HasPrefix(n, "/") {
		n = strings.TrimPrefix(strings.TrimPrefix(n, "./"), "/")
	}
	return n
}

// zipEntryName returns the readable, normalized name of a zip member. Zips
// made on Japanese Windows store the raw Shift-JIS bytes without the UTF-8
// flag, so they are not valid UTF-8 and have to be decoded by hand.
func zipEntryName(f *zip.File) string {
	return cleanZipPath(sjis([]byte(f.Name)))
}

// OpenUtauBank opens a voicebank folder or .zip.
func OpenUtauBank(p string) (*UtauBank, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	b := &UtauBank{names: map[string]string{}, aliases: map[string]otoEntry{}}
	if st.IsDir() {
		b.fsys = os.DirFS(p)
		err = fs.WalkDir(b.fsys, ".", func(n string, d fs.DirEntry, e error) error {
			if e == nil && !d.IsDir() {
				b.names[n] = n
			}
			return e
		})
	} else {
		var z *zip.ReadCloser
		if z, err = zip.OpenReader(p); err == nil {
			b.fsys, b.closer = z, z
			b.zfiles = map[string]*zip.File{}
			for _, f := range z.File {
				n := zipEntryName(f)
				if f.FileInfo().IsDir() || n == "" || strings.HasSuffix(n, "/") {
					continue
				}
				if strings.HasPrefix(n, "__MACOSX/") || strings.HasPrefix(path.Base(n), "._") {
					continue // macOS resource forks, not real files
				}
				b.names[n] = f.Name
				b.zfiles[n] = f
			}
		}
	}
	if err != nil {
		return nil, err
	}
	b.lower = make(map[string]string, len(b.names))
	var all []string
	for n := range b.names {
		all = append(all, n)
		b.lower[strings.ToLower(n)] = n
	}
	sort.Strings(all)
	for _, n := range all {
		switch strings.ToLower(path.Base(n)) {
		case "oto.ini":
			raw, err := b.read(n)
			if err != nil {
				return nil, err
			}
			b.parseOto(path.Dir(n), sjis(raw))
		case "character.yaml":
			raw, err := b.read(n)
			if err != nil {
				return nil, err
			}
			b.parseSubbanks(sjis(raw))
		case "prefix.map":
			raw, err := b.read(n)
			if err != nil {
				return nil, err
			}
			for _, l := range strings.Split(sjis(raw), "\n") {
				if f := strings.Split(strings.TrimRight(l, "\r"), "\t"); len(f) == 3 && f[2] != "" {
					b.suffixes = append(b.suffixes, f[2])
				}
			}
		}
	}
	if len(b.aliases) == 0 {
		b.Close()
		return nil, fmt.Errorf("utau %s: no usable oto.ini", p)
	}
	return b, nil
}

func (b *UtauBank) Close() error {
	if b.closer != nil {
		return b.closer.Close()
	}
	return nil
}

func (b *UtauBank) read(n string) ([]byte, error) {
	n = cleanZipPath(n)
	if _, ok := b.names[n]; !ok {
		// oto.ini often disagrees with the real file name on case.
		if real, ok := b.lower[strings.ToLower(n)]; ok {
			n = real
		}
	}
	inner, ok := b.names[n]
	if !ok {
		return nil, fmt.Errorf("utau: missing file %q", n)
	}
	if zf := b.zfiles[n]; zf != nil {
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	return fs.ReadFile(b.fsys, inner)
}

// Name returns the voicebank name declared in character.txt ("" if none).
func (b *UtauBank) Name() string {
	raw, err := b.read(b.lower["character.txt"])
	if err != nil {
		for n := range b.names {
			if strings.EqualFold(path.Base(n), "character.txt") {
				raw, err = b.read(n)
				break
			}
		}
	}
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(sjis(raw), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok && strings.EqualFold(strings.TrimSpace(k), "name") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (b *UtauBank) parseOto(dir, text string) {
	for _, line := range strings.Split(text, "\n") {
		file, rest, ok := strings.Cut(strings.TrimSpace(line), "=")
		f := strings.Split(rest, ",")
		if !ok || len(f) < 6 {
			continue
		}
		var v [5]float64
		for i := range v {
			v[i], _ = strconv.ParseFloat(strings.TrimSpace(f[i+1]), 64)
		}
		file = strings.ReplaceAll(strings.TrimSpace(file), "\\", "/")
		alias := f[0]
		if alias == "" {
			alias = strings.TrimSuffix(file, path.Ext(file))
		}
		if _, dup := b.aliases[alias]; !dup {
			b.aliases[alias] = otoEntry{path.Join(dir, file), v[0], v[1], v[2], v[3], v[4]}
		}
	}
}

// lookup prefers VCV, then "- x", then CV.
func (b *UtauBank) lookup(prev, mora string) (otoEntry, bool) {
	kata := []rune(mora)
	for i, r := range kata {
		if r >= 'ぁ' && r <= 'ゖ' {
			kata[i] = r + 0x60
		}
	}
	for _, m := range []string{mora, string(kata)} {
		for _, a := range []string{prev + " " + m, "* " + m, m, "- " + m} {
			if e, ok := b.lookupAlias(a); ok {
				return e, true
			}
		}
	}
	return otoEntry{}, false
}

var utauVowels = map[string]string{
	"a": "あかがさざただなはばぱまやらわゃぁゎ", "i": "いきぎしじちぢにひびぴみりぃ",
	"u": "うくぐすずつづぬふぶぷむゆるゅぅゔ", "e": "えけげせぜてでねへべぺめれぇ",
	"o": "おこごそぞとどのほぼぽもよろをょぉ", "n": "ん",
}

func vowelOf(mora string) string {
	r, _ := utf8.DecodeLastRuneInString(mora)
	for v, set := range utauVowels {
		if strings.ContainsRune(set, r) {
			return v
		}
	}
	return "-"
}

type utauNote struct {
	mora  string // "" = rest
	beats float64
}

func utauNotes(text string) ([]utauNote, error) {
	var out []utauNote
	for _, r := range text {
		if r >= 'ァ' && r <= 'ヶ' {
			r -= 0x60
		}
		last := len(out) - 1
		switch {
		case strings.ContainsRune("ゃゅょぁぃぅぇぉゎ", r) && last >= 0 && out[last].mora != "":
			out[last].mora += string(r)
		case r == 'ー' && last >= 0:
			out[last].beats++
		case strings.ContainsRune("っ 　、,", r):
			out = append(out, utauNote{"", 1})
		case strings.ContainsRune("。.!?！？\n", r):
			out = append(out, utauNote{"", 2})
		case r >= 'ぁ' && r <= 'ゔ':
			out = append(out, utauNote{string(r), 1})
		default:
			return nil, fmt.Errorf("utau: solo kana, caracter no admitido %q", r)
		}
	}
	return out, nil
}

// decodeWav returns mono samples from PCM16/24 or float32 WAV.
func decodeWav(d []byte) ([]float32, int, error) {
	if len(d) < 12 || string(d[:4]) != "RIFF" || string(d[8:12]) != "WAVE" {
		return nil, 0, fmt.Errorf("not a WAV file")
	}
	var format, ch, bits, rate int
	for p := 12; p+8 <= len(d); {
		id, n := string(d[p:p+4]), int(binary.LittleEndian.Uint32(d[p+4:]))
		body := d[p+8:]
		if n >= 0 && n < len(body) {
			body = body[:n]
		}
		if id == "fmt " && len(body) >= 16 {
			format = int(binary.LittleEndian.Uint16(body))
			ch = int(binary.LittleEndian.Uint16(body[2:]))
			rate = int(binary.LittleEndian.Uint32(body[4:]))
			bits = int(binary.LittleEndian.Uint16(body[14:]))
		}
		if id == "data" {
			w := bits / 8
			if ch < 1 || rate < 1 || (w != 2 && w != 3 && !(w == 4 && format == 3)) {
				return nil, 0, fmt.Errorf("unsupported WAV (%d bit, format %d)", bits, format)
			}
			out := make([]float32, len(body)/(w*ch))
			for i := range out {
				for c := 0; c < ch; c++ {
					s := body[(i*ch+c)*w:]
					var v float32
					switch w {
					case 2:
						v = float32(int16(binary.LittleEndian.Uint16(s))) / 32768
					case 3:
						v = float32(int32(uint32(s[0])<<8|uint32(s[1])<<16|uint32(s[2])<<24)) / 2147483648
					default:
						v = math.Float32frombits(binary.LittleEndian.Uint32(s))
					}
					out[i] += v / float32(ch)
				}
			}
			return out, rate, nil
		}
		p += 8 + n + n&1
	}
	return nil, 0, fmt.Errorf("WAV without data chunk")
}

// Synthesize renders kana text; moraMS is the duration of one mora.
func (b *UtauBank) Synthesize(text string, moraMS float64) ([]float32, int, error) {
	notes, err := utauNotes(text)
	if err != nil {
		return nil, 0, err
	}
	if moraMS < 50 || moraMS > 1000 {
		return nil, 0, fmt.Errorf("utau: mora duration must be 50..1000 ms")
	}
	entries := make([]otoEntry, len(notes))
	prev := "-"
	for i, n := range notes {
		if n.mora == "" {
			prev = "-"
			continue
		}
		var ok bool
		if entries[i], ok = b.lookup(prev, n.mora); !ok {
			return nil, 0, fmt.Errorf("utau: the voicebank has no alias for %q", n.mora)
		}
		prev = vowelOf(n.mora)
	}
	notes, entries = b.addVC(notes, entries, moraMS)
	var out []float32
	rate, t := 0, 100.0 // ms; lead-in
	for i, n := range notes {
		dur := n.beats * moraMS
		if n.mora == "" {
			t += dur
			continue
		}
		e := entries[i]
		raw, err := b.read(e.file)
		if err != nil {
			return nil, 0, err
		}
		src, sr, err := decodeWav(raw)
		if err != nil {
			return nil, 0, fmt.Errorf("%s: %w", e.file, err)
		}
		if rate == 0 {
			rate = sr
		} else if sr != rate {
			return nil, 0, fmt.Errorf("utau: mixed sample rates (%d and %d)", rate, sr)
		}
		at := func(ms float64) int { return int(ms * float64(rate) / 1000) }
		start := min(max(at(e.offset), 0), len(src))
		end := len(src) - at(e.cutoff)
		if e.cutoff < 0 {
			end = start + at(-e.cutoff)
		}
		end = min(max(end, start), len(src))
		seg := src[start:end]
		if len(seg) == 0 {
			return nil, 0, fmt.Errorf("utau: empty sample for %q", n.mora)
		}
		tail, fadeOut := 0.0, 15.0
		if i+1 < len(notes) && notes[i+1].mora != "" {
			nx := entries[i+1]
			tail, fadeOut = nx.ovl-nx.pre, math.Max(nx.ovl, 5)
		}
		length := max(at(e.pre+dur+tail), 1)
		loop := min(max(at(e.consonant), 0), len(seg)-1)
		pos := at(t - e.pre)
		fi, fo := max(at(e.ovl), at(5)), max(at(fadeOut), 1)
		for k := 0; k < length; k++ {
			j := k
			if j >= len(seg) { // ping-pong over the stretchable region
				span := len(seg) - loop
				m := (j - len(seg)) % (2 * span)
				if m < span {
					j = len(seg) - 1 - m
				} else {
					j = loop + m - span
				}
			}
			g := min(1, float32(k)/float32(fi), float32(length-k)/float32(fo))
			x := pos + k
			if x < 0 {
				continue
			}
			if x >= len(out) {
				out = append(out, make([]float32, x+1-len(out))...)
			}
			out[x] += seg[j] * g
		}
		t += dur
	}
	if len(out) == 0 {
		return nil, 0, fmt.Errorf("utau: nothing to say")
	}
	return out, rate, nil
}

// KanaReading turns mixed text into kana using the MeCab dictionary.
func KanaReading(dicDir, userDic, text string) (string, error) {
	if _, err := utauNotes(text); err == nil {
		return text, nil
	}
	fe, err := LoadJapaneseFrontend(dicDir, userDic)
	if err != nil {
		return "", fmt.Errorf("sin diccionario MeCab solo se admite kana: %w", err)
	}
	var sb strings.Builder
	for _, m := range fe.Tokenize(text) {
		if _, e := utauNotes(m.Pron); e == nil && m.Pron != "" {
			sb.WriteString(m.Pron)
		} else if _, e := utauNotes(m.Surface); e == nil {
			sb.WriteString(m.Surface)
		} else {
			sb.WriteString("、")
		}
	}
	return sb.String(), nil
}
