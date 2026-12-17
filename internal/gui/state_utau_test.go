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
