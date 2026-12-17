package gui

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	syllafmt "voixium/core"
)

func TestInstallAndSpeakUtau(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "demo.zip")
	f, _ := os.Create(src)
	z := zip.NewWriter(f)
	w, _ := z.Create("demo/oto.ini")
	w.Write([]byte("s.wav=a,10,80,-300,60,20\ns.wav=か,10,80,-300,60,20\n"))
	w, _ = z.Create("demo/s.wav")
	w.Write(syllafmt.WriteWavMono16(make([]float32, 22050), 44100))
	z.Close()
	f.Close()
	voices := filepath.Join(d, "voices")
	if _, err := installBank(src, voices); err != nil {
		t.Fatal(err)
	}
	l := listUtau(voices)
	if len(l) != 1 {
		t.Fatalf("listed %d", len(l))
	}
	if pcm, _, err := synthUtau(l[0].Path, "", "", "かか", "", 100); err != nil || len(pcm) == 0 {
		t.Fatal(len(pcm), err)
	}
}

func writeTestZip(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, data := range files {
		w, _ := z.Create(n)
		w.Write(data)
	}
	z.Close()
	f.Close()
}

// Phone pickers hand over files with the wrong or no extension: an .ovpk named
// .zip, an UTAU zip called just "file". The contents decide, not the name.
func TestInstallBankIgnoresExtension(t *testing.T) {
	d := t.TempDir()
	voices := filepath.Join(d, "voices")

	ovpk := filepath.Join(d, "pretend.zip")
	writeTestZip(t, ovpk, map[string][]byte{"voices/Teto.json": []byte(`{"name":"Teto"}`)})
	if name, err := installBank(ovpk, voices); err != nil || name != "Teto" {
		t.Fatalf("ovpk renamed to .zip: name=%q err=%v", name, err)
	}
	if _, err := os.Stat(filepath.Join(voices, "Teto.ovpk")); err != nil {
		t.Fatal("ovpk not installed as Teto.ovpk:", err)
	}

	utau := filepath.Join(d, "file")
	writeTestZip(t, utau, map[string][]byte{
		"bank/oto.ini":       []byte("s.wav=か,10,80,-300,60,20\n"),
		"bank/character.txt": []byte("name=Demo\n"),
		"bank/s.wav":         syllafmt.WriteWavMono16(make([]float32, 22050), 44100),
	})
	if name, err := installBank(utau, voices); err != nil || name != "Demo" {
		t.Fatalf("utau without extension: name=%q err=%v", name, err)
	}
	if l := listUtau(voices); len(l) != 1 || l[0].Name != "Demo" {
		t.Fatalf("listed %+v", l)
	}
	if _, err := installBank(filepath.Join(d, "missing"), voices); err == nil {
		t.Fatal("expected error for a missing file")
	}
}
