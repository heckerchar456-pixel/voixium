package syllafmt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUtauCVAndVCV(t *testing.T) {
	d := t.TempDir()
	tone := make([]float32, 22050)
	for i := range tone {
		tone[i] = float32(i%100)/200 - 0.25
	}
	os.WriteFile(filepath.Join(d, "s.wav"), WriteWavMono16(tone, 44100), 0o644)
	os.WriteFile(filepath.Join(d, "oto.ini"), []byte("s.wav=- か,10,80,-300,60,20\ns.wav=a き,10,80,-300,60,20\n"), 0o644)
	b, err := OpenUtauBank(d)
	if err != nil {
		t.Fatal(err)
	}
	out, sr, err := b.Synthesize("かきー。", 180)
	if err != nil || sr != 44100 || len(out) < sr/2 {
		t.Fatalf("sr=%d len=%d err=%v", sr, len(out), err)
	}
	if _, _, err := b.Synthesize("ぬ", 180); err == nil {
		t.Fatal("expected missing alias error")
	}
}

func TestUtauCVVC(t *testing.T) {
	e := otoEntry{pre: 60, ovl: 20}
	b := &UtauBank{aliases: map[string]otoEntry{"a k": e}}
	n, _ := b.addVC([]utauNote{{"か", 1}, {"き", 1}}, []otoEntry{e, e}, 180)
	if len(n) != 3 || n[1].mora != "a k" {
		t.Fatalf("got %v", n)
	}
}

func TestUtauColors(t *testing.T) {
	b := &UtauBank{aliases: map[string]otoEntry{"か": {file: "n"}, "か_P": {file: "p"}}}
	b.parseSubbanks("name: x\nsubbanks:\n- color: ''\n  suffix: ''\n- color: Power\n  prefix: ''\n  suffix: _P\n  tone_ranges:\n  - C1-B7\n")
	if c := b.Colors(); len(c) != 1 || c[0] != "Power" {
		t.Fatalf("colors %v", c)
	}
	b.Color = "Power"
	if e, _ := b.lookup("-", "か"); e.file != "p" {
		t.Fatal("color not applied")
	}
}

func TestUtauColorWeights(t *testing.T) {
	w := colorWeights("Power=60,Soft=40,x=9", []string{"Power", "Soft"})
	if len(w) != 2 || w["Power"] != 60 || w["Soft"] != 40 {
		t.Fatalf("weights %v", w)
	}
}
