package syllafmt

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

func sjisBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// writeZip stores names exactly as given. rawSJIS writes Shift-JIS bytes
// without the UTF-8 flag, like zips made on Japanese Windows.
func writeZip(t *testing.T, path string, files map[string][]byte, rawSJIS bool) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		if rawSJIS {
			h.Name, h.NonUTF8 = string(sjisBytes(t, name)), true
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func utauZipFiles(t *testing.T, dir, sep string) map[string][]byte {
	tone := make([]float32, 22050)
	for i := range tone {
		tone[i] = float32(i%100)/200 - 0.25
	}
	wav := WriteWavMono16(tone, 44100)
	oto := sjisBytes(t, "あ.wav=- あ,10,80,-300,60,20\r\nか.WAV=- か,10,80,-300,60,20\r\n")
	return map[string][]byte{
		dir + sep + "oto.ini":       oto,
		dir + sep + "character.txt": sjisBytes(t, "name=テスト\r\n"),
		dir + sep + "あ.wav":         wav,
		dir + sep + "か.wav":         wav, // oto.ini says か.WAV: case must not matter
	}
}

func TestUtauZipLegacyNames(t *testing.T) {
	for name, tc := range map[string]struct {
		dir, sep string
		sjis     bool
	}{
		"shiftjis-folder": {"重音テト", "/", true},
		"backslashes":     {"TetoBank", "\\", false},
		"utf8":            {"テト", "/", false},
		"root-files":      {"", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "bank.zip")
			files := utauZipFiles(t, tc.dir, tc.sep)
			if tc.dir == "" {
				files = map[string][]byte{}
				for k, v := range utauZipFiles(t, "x", "/") {
					files[k[2:]] = v
				}
			}
			writeZip(t, p, files, tc.sjis)
			if k, err := DetectBankKind(p); err != nil || k != "utau" {
				t.Fatalf("kind=%q err=%v", k, err)
			}
			b, err := OpenUtauBank(p)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			if n := b.Name(); n != "テスト" {
				t.Fatalf("name %q", n)
			}
			if out, _, err := b.Synthesize("あか", 180); err != nil || len(out) == 0 {
				t.Fatalf("synth len=%d err=%v", len(out), err)
			}
		})
	}
}

func TestDetectBankKind(t *testing.T) {
	d := t.TempDir()
	ovpk := filepath.Join(d, "voice") // no extension on purpose
	writeZip(t, ovpk, map[string][]byte{"voices\\Teto.json": []byte(`{"name":"Teto"}`)}, false)
	if k, err := DetectBankKind(ovpk); err != nil || k != "ovpk" {
		t.Fatalf("ovpk: kind=%q err=%v", k, err)
	}
	vb, err := OpenVoicebank(ovpk)
	if err != nil || vb.JSON.Name != "Teto" {
		t.Fatalf("OpenVoicebank backslash names: %v", err)
	}
	vb.Close()

	junk := filepath.Join(d, "junk.zip")
	writeZip(t, junk, map[string][]byte{"readme.txt": []byte("hi")}, false)
	if _, err := DetectBankKind(junk); err == nil {
		t.Fatal("expected error for a zip that is neither ovpk nor utau")
	}
	notzip := filepath.Join(d, "a.ovpk")
	os.WriteFile(notzip, []byte("not a zip"), 0o644)
	if _, err := DetectBankKind(notzip); err == nil {
		t.Fatal("expected error for a non-zip file")
	}
}
