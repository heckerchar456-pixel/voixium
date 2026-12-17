package syllafmt

// Japanese CVVC, adapted from OpenUtau's JapaneseCVVCPhonemizer
// (MIT, (c) 2014 StAkira; see LICENSE.OpenUtau).

import (
	"math"
	"strings"
)

var cvvcConsonants = map[string]string{
	"k": "かくけこ", "g": "がぐげご", "s": "さすせそ", "z": "ざずぜぞ", "t": "たてと",
	"d": "だでど", "n": "なぬねの", "h": "はへほ", "b": "ばぶべぼ", "p": "ぱぷぺぽ",
	"m": "まむめも", "r": "らるれろ", "y": "やゆよ", "w": "わを", "sh": "し", "j": "じぢ",
	"ch": "ち", "ts": "つ", "f": "ふ", "v": "ゔ", "ky": "き", "gy": "ぎ", "ny": "に",
	"hy": "ひ", "by": "び", "py": "ぴ", "my": "み", "ry": "り",
}

var cvvcSubstitute = map[string]string{
	"ch": "t", "ts": "t", "j": "d", "gy": "g", "ky": "k", "py": "p", "ny": "n",
	"ry": "r", "my": "m", "hy": "h", "f": "h", "by": "b", "v": "b",
}

func consonantOf(mora string) string {
	first := string([]rune(mora)[0])
	for c, set := range cvvcConsonants {
		if strings.Contains(set, first) {
			return c
		}
	}
	return ""
}

// addVC inserts "v c" transitions before consonants when the bank has them.
func (b *UtauBank) addVC(notes []utauNote, entries []otoEntry, moraMS float64) ([]utauNote, []otoEntry) {
	var ns []utauNote
	var es []otoEntry
	for i, n := range notes {
		ns, es = append(ns, n), append(es, entries[i])
		if n.mora == "" || i+1 >= len(notes) || notes[i+1].mora == "" {
			continue
		}
		v, next := vowelOf(n.mora), notes[i+1].mora
		c := consonantOf(next)
		if _, vcv := b.lookupAlias(v + " " + next); vcv || c == "" {
			continue
		}
		label := v + " " + c
		vc, ok := b.lookupAlias(label)
		if !ok {
			label = v + " " + cvvcSubstitute[c]
			vc, ok = b.lookupAlias(label)
		}
		if !ok {
			continue
		}
		nx := entries[i+1]
		ms := nx.pre
		if nx.ovl < 0 {
			ms -= nx.ovl
		}
		beats := math.Min(ms/moraMS, n.beats/2)
		if beats <= 0 {
			continue
		}
		ns[len(ns)-1].beats -= beats
		ns, es = append(ns, utauNote{label, beats}), append(es, vc)
	}
	return ns, es
}
