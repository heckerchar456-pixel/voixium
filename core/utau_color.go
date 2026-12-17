package syllafmt

// Voice colors from character.yaml "subbanks".

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type utauAffix struct{ prefix, suffix string }

func (b *UtauBank) parseSubbanks(text string) {
	if b.colors == nil {
		b.colors = map[string][]utauAffix{}
	}
	in := false
	item := map[string]string{}
	flush := func() {
		if c := item["color"]; c != "" {
			b.colors[c] = append(b.colors[c], utauAffix{item["prefix"], item["suffix"]})
		}
		item = map[string]string{}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r ")
		t := strings.TrimSpace(line)
		if t == "subbanks:" {
			in = true
			continue
		}
		if !in || t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '-' { // next top-level key
			break
		}
		key, val, ok := strings.Cut(strings.TrimPrefix(t, "- "), ":")
		if !ok {
			continue // tone_ranges values
		}
		if _, dup := item[key]; dup {
			flush()
		}
		val = strings.TrimSpace(val)
		if u, err := strconv.Unquote(val); err == nil {
			val = u
		} else {
			val = strings.Trim(val, "'")
		}
		item[key] = val
	}
	flush()
}

// Colors lists the voice colors declared by the bank.
func (b *UtauBank) Colors() []string {
	var out []string
	for c := range b.colors {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// lookupAlias tries the selected color first, then the default voice.
func (b *UtauBank) lookupAlias(a string) (otoEntry, bool) {
	for _, x := range b.colors[b.Color] {
		if e, ok := b.aliases[x.prefix+a+x.suffix]; ok {
			return e, true
		}
	}
	for _, s := range append([]string{""}, b.suffixes...) {
		if e, ok := b.aliases[a+s]; ok {
			return e, true
		}
	}
	return otoEntry{}, false
}

// colorWeights parses "Power=60,Soft=40" keeping known colors only.
func colorWeights(expr string, colors []string) map[string]float64 {
	w := map[string]float64{}
	for _, part := range strings.Split(expr, ",") {
		i := strings.LastIndex(part, "=")
		if i < 0 {
			continue
		}
		v, err := strconv.ParseFloat(part[i+1:], 64)
		if err == nil && v > 0 && v <= 100 && slices.Contains(colors, part[:i]) {
			w[part[:i]] = v
		}
	}
	return w
}

// SynthesizeMix layers one render per color, weighted. A total under 100
// is completed with the default voice.
func (b *UtauBank) SynthesizeMix(text string, moraMS float64, expr string) ([]float32, int, error) {
	w := colorWeights(expr, b.Colors())
	total := 0.0
	for _, v := range w {
		total += v
	}
	if total < 100 {
		w[""] = 100 - total
		total = 100
	}
	defer func(prev string) { b.Color = prev }(b.Color)
	var mix []float32
	rate := 0
	for _, c := range append([]string{""}, b.Colors()...) {
		if w[c] == 0 {
			continue
		}
		b.Color = c
		pcm, sr, err := b.Synthesize(text, moraMS)
		if err != nil {
			return nil, 0, err
		}
		if rate != 0 && sr != rate {
			return nil, 0, fmt.Errorf("utau: colors use different sample rates (%d and %d)", rate, sr)
		}
		rate = sr
		if len(pcm) > len(mix) {
			mix = append(mix, make([]float32, len(pcm)-len(mix))...)
		}
		g := float32(w[c] / total)
		for i, s := range pcm {
			mix[i] += s * g
		}
	}
	return mix, rate, nil
}
