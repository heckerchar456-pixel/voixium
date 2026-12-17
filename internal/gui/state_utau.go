package gui

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	syllafmt "voixium/core"
)

func utauDir(voicesDir string) string { return filepath.Join(voicesDir, "utau") }

// installBank looks inside the file (not at its extension, which phone file
// pickers rename or strip) and installs it as OVPK or as an UTAU bank.
func installBank(src, voicesDir string) (string, error) {
	kind, err := syllafmt.DetectBankKind(src)
	if err != nil {
		return "", err
	}
	if kind == "ovpk" {
		name, _, err := syllafmt.InstallOVPKFile(src, voicesDir)
		return name, err
	}
	b, err := syllafmt.OpenUtauBank(src)
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	if strings.TrimSpace(name) == "" || strings.EqualFold(name, "file") {
		if name = b.Name(); name == "" {
			name = "utau-bank"
		}
	}
	b.Close()
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if err := os.MkdirAll(utauDir(voicesDir), 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(filepath.Join(utauDir(voicesDir), name+".zip"))
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return name, err
}

func listUtau(voicesDir string) []syllafmt.VoicebankInfo {
	paths, _ := filepath.Glob(filepath.Join(utauDir(voicesDir), "*.zip"))
	var out []syllafmt.VoicebankInfo
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".zip")
		info := syllafmt.VoicebankInfo{Name: name, Format: "utau", Path: p}
		if b, err := syllafmt.OpenUtauBank(p); err == nil {
			info.Emotions = b.Colors()
			if n := b.Name(); n != "" {
				info.Name = n // character.yaml / character.txt name
			}
			if a := b.Author(); a != "" {
				info.Aliases = []string{a}
			}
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
