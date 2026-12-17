package main

import (
	"flag"
	"fmt"
	"os"

	syllafmt "voixium/core"
)

func runUtau(args []string) error {
	fs := flag.NewFlagSet("utau", flag.ContinueOnError)
	bank := fs.String("bank", "", "UTAU voicebank folder or .zip")
	text := fs.String("s", "", "kana text")
	out := fs.String("o", "out.wav", "output WAV")
	mora := fs.Float64("mora", 180, "ms per mora")
	color := fs.String("color", "", "color mix, e.g. Power=60,Soft=40")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *bank == "" || *text == "" {
		return fmt.Errorf("usage: voixium utau -bank <dir|zip> -s <kana> [-o out.wav] [-mora 180]")
	}
	b, err := syllafmt.OpenUtauBank(*bank)
	if err != nil {
		return err
	}
	defer b.Close()
	pcm, sr, err := b.SynthesizeMix(*text, *mora, *color)
	if err != nil {
		return err
	}
	return os.WriteFile(*out, syllafmt.WriteWavMono16(pcm, sr), 0o644)
}
