package gui

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	syllafmt "voixium/core"
)

func utauDir(voicesDir string) string { return filepath.Join(voicesDir, "utau") }

// installBank installs a .zip as UTAU and anything else as OVPK.
func installBank(src, voicesDir string) (string, error) {
	if !strings.EqualFold(filepath.Ext(src), ".zip") {
		name, _, err := syllafmt.InstallOVPKFile(src, voicesDir)
		return name, err
	}
	b, err := syllafmt.OpenUtauBank(src)
	if err != nil {
		return "", err
	}
	b.Close()
	if err := os.MkdirAll(utauDir(voicesDir), 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(filepath.Join(utauDir(voicesDir), filepath.Base(src)))
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)), err
}

func listUtau(voicesDir string) []syllafmt.VoicebankInfo {
	paths, _ := filepath.Glob(filepath.Join(utauDir(voicesDir), "*.zip"))
	var out []syllafmt.VoicebankInfo
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".zip")
		info := syllafmt.VoicebankInfo{Name: name, Format: "utau", Path: p}
		if b, err := syllafmt.OpenUtauBank(p); err == nil {
			info.Emotions = b.Colors()
			b.Close()
		}
		out = append(out, info)
	}
	return out
}

func synthUtau(path, dicDir, userDic, text, emo string, speed int) ([]float32, int, error) {
	kana, err := syllafmt.KanaReading(dicDir, userDic, text)
	if err != nil {
		return nil, 0, err
	}
	b, err := syllafmt.OpenUtauBank(path)
	if err != nil {
		return nil, 0, err
	}
	defer b.Close()
	return b.SynthesizeMix(kana, 180*100/float64(max(speed, 50)), emo)
}
