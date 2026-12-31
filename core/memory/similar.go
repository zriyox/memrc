package memory

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/zriyox/memrc/internal/db"
	"github.com/zriyox/memrc/internal/text"
)

const (
	minSharedWords  = 2
	minSharedWeight = 5.5
	minWeightedDice = 0.35
	minShortCover   = 0.52
	glueChars       = "的了是我你他她它们这那个一吗呢吧啊呀把被给得地着和与就都也还再又很"
)

var (
	hexHash   = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	stopWords = func() map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields("a an the and or of to in on at by for from with is are was were be been it as that this use using") {
			m[w] = true
		}
		return m
	}()
)

type tokenRun struct {
	wide   bool
	tokens []string
}

type docShape struct {
	runs []tokenRun
	set  map[string]bool
}

// lookAlikes returns up to five existing memories that might be the same thing.
func lookAlikes(ctx context.Context, q db.Q, m Memory) ([]Memory, error) {
	near, err := neighbours(ctx, q, m.ProjectID)
	if err != nil {
		return nil, err
	}
	target := shapeOf(m.Title + " " + m.Summary)
	shapes := make([]docShape, len(near))
	df := map[string]int{}
	for t := range target.set {
		df[t]++
	}
	for i, n := range near {
		shapes[i] = shapeOf(n.Title + " " + n.Summary)
		for t := range shapes[i].set {
			df[t]++
		}
	}
	total := float64(len(near) + 1)
	idf := func(t string) float64 {
		if hexHash.MatchString(t) {
			return 0.3
		}
		return max(0.05, math.Log((total+1)/float64(df[t]+1)))
	}
	_, selfWeight := weighRuns(target.runs, target.set, idf)

	score := map[string]float64{}
	var hits []Memory
	for i, n := range near {
		raw := max(text.Overlap(m.Title, n.Title), text.Overlap(m.Title+" "+m.Summary, n.Title+" "+n.Summary))
		best := 0.0
		if raw >= similarEnough {
			best = raw
		}
		if w := weightedMatch(target, selfWeight, shapes[i], idf); w > best {
			best = w
		}
		if best > 0 {
			score[n.ID] = best
			hits = append(hits, n)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return score[hits[i].ID] > score[hits[j].ID] })
	return hits[:min(len(hits), 5)], nil
}

func weightedMatch(target docShape, selfWeight float64, cand docShape, idf func(string) float64) float64 {
	if selfWeight <= 0 {
		return 0
	}
	_, candWeight := weighRuns(cand.runs, cand.set, idf)
	if candWeight <= 0 {
		return 0
	}
	words, shared := weighRuns(target.runs, cand.set, idf)
	if words < minSharedWords || shared < minSharedWeight {
		return 0
	}
	dice := (2 * shared) / (selfWeight + candWeight)
	cover := shared / min(selfWeight, candWeight)
	if dice >= minWeightedDice || cover >= minShortCover {
		return max(dice, similarEnough)
	}
	return 0
}

func shapeOf(s string) docShape {
	var runs []tokenRun
	set := map[string]bool{}
	start, wide := 0, false
	add := func(chunk string, w bool) {
		ts := text.Tokens(chunk)
		if len(ts) == 0 {
			return
		}
		runs = append(runs, tokenRun{wide: w, tokens: ts})
		for _, t := range ts {
			if !noiseToken(t) {
				set[t] = true
			}
		}
	}
	for i, r := range s {
		if is := text.Wide(r); i > 0 && is != wide {
			add(s[start:i], wide)
			start = i
		}
		wide = text.Wide(r)
	}
	if start < len(s) {
		add(s[start:], wide)
	}
	return docShape{runs: runs, set: set}
}

func noiseToken(t string) bool {
	if stopWords[t] {
		return true
	}
	r := []rune(t)
	if len(r) < 2 {
		return true
	}
	if text.Wide(r[0]) {
		return strings.ContainsAny(t, glueChars)
	}
	return len(r) <= 3 && strings.Trim(t, "0123456789") == ""
}

// weighRuns sums non-overlapping tokens present in allowed so adjacent Chinese
// pairs do not count the same characters twice.
func weighRuns(runs []tokenRun, allowed map[string]bool, idf func(string) float64) (int, float64) {
	words, weight := 0, 0.0
	seen := map[string]bool{}
	for _, run := range runs {
		if !run.wide {
			for _, t := range run.tokens {
				if allowed[t] && !seen[t] && !noiseToken(t) {
					words++
					weight += idf(t)
					seen[t] = true
				}
			}
			continue
		}
		prevW, prevC, lastW, lastC := 0.0, 0, 0.0, 0
		local := map[string]bool{}
		for _, t := range run.tokens {
			bestW, bestC := lastW, lastC
			if allowed[t] && !seen[t] && !local[t] && !noiseToken(t) {
				if cand := prevW + idf(t); cand > bestW {
					bestW, bestC = cand, prevC+1
				}
				local[t] = true
			}
			prevW, prevC, lastW, lastC = lastW, lastC, bestW, bestC
		}
		for t := range local {
			seen[t] = true
		}
		words += lastC
		weight += lastW
	}
	return words, weight
}
