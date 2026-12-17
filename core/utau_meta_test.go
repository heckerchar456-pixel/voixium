package syllafmt

import (
	"bytes"
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"
)

func testBMP(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			img.Set(x, y, color.RGBA{200, 30, 60, 255})
		}
	}
	var buf bytes.Buffer
	if err := bmp.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUtauYamlNameAuthorAndIcon(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bank.zip")
	tone := WriteWavMono16(make([]float32, 22050), 44100)
	writeZip(t, p, map[string][]byte{
		"重音テト/oto.ini":        sjisBytes(t, "s.wav=か,10,80,-300,60,20\r\n"),
		"重音テト/s.wav":          tone,
		"重音テト/character.txt":  sjisBytes(t, "name=Old Name\r\nimage=nope.png\r\n"),
		"重音テト/character.yaml": sjisBytes(t, "name: 重音テト\r\nimage: Icon.BMP  # case differs\r\nauthor: \"Kasane Lab\"\r\nsubbanks:\r\n- color: ''\r\n  suffix: ''\r\n"),
		"重音テト/icon.bmp":       testBMP(t),
	}, true)
	b, err := OpenUtauBank(p)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.Name() != "重音テト" || b.Author() != "Kasane Lab" {
		t.Fatalf("name=%q author=%q", b.Name(), b.Author())
	}
	av := b.Avatar()
	img, format, err := image.Decode(bytes.NewReader(av))
	if err != nil || format != "png" || img.Bounds().Dx() != 8 {
		t.Fatalf("avatar format=%q err=%v len=%d", format, err, len(av))
	}
	info := VoicebankInfo{Name: "x", Format: "utau", Path: p}
	if raw, err := LoadVoicebankAvatar(info); err != nil || len(raw) == 0 {
		t.Fatalf("LoadVoicebankAvatar: len=%d err=%v", len(raw), err)
	}
}

func TestUtauIconFallbackAndTxtOnly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bank.zip")
	writeZip(t, p, map[string][]byte{
		"b/oto.ini":       []byte("s.wav=か,10,80,-300,60,20\n"),
		"b/s.wav":         WriteWavMono16(make([]float32, 22050), 44100),
		"b/character.txt": []byte("name=Solo Txt\nimage=pic.bmp\n"),
		"b/pic.bmp":       testBMP(t),
	}, false)
	b, err := OpenUtauBank(p)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.Name() != "Solo Txt" || len(b.Avatar()) == 0 {
		t.Fatalf("name=%q avatar=%d", b.Name(), len(b.Avatar()))
	}

	q := filepath.Join(t.TempDir(), "noyaml.zip")
	writeZip(t, q, map[string][]byte{
		"oto.ini":  []byte("s.wav=か,10,80,-300,60,20\n"),
		"s.wav":    WriteWavMono16(make([]float32, 22050), 44100),
		"icon.bmp": testBMP(t),
	}, false)
	b2, err := OpenUtauBank(q)
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Close()
	if b2.Name() != "" || len(b2.Avatar()) == 0 {
		t.Fatalf("fallback icon missing: name=%q avatar=%d", b2.Name(), len(b2.Avatar()))
	}
}
