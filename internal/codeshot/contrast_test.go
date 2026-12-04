package codeshot

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// P8: every colour codeshot draws meets WCAG 2.x contrast on what it sits on:
// 3:1 for strokes (WCAG 1.4.11 non-text), 4.5:1 for text (1.4.3). The colours
// come from the source itself, not a hand list, so a new literal can't skip
// the check.
var colourLitRe = regexp.MustCompile(`(fillcolor="|fill:|fontcolor="|color:)?#([0-9a-fA-F]{6})\b`)

func relLuminance(hex string) float64 {
	var c [3]float64
	for i := range c {
		v, _ := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
		x := float64(v) / 255
		if x <= 0.03928 {
			c[i] = x / 12.92
		} else {
			c[i] = math.Pow((x+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func contrast(a, b string) float64 {
	la, lb := relLuminance(strings.TrimPrefix(a, "#")), relLuminance(strings.TrimPrefix(b, "#"))
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func TestEveryDrawnColourMeetsWCAGContrast(t *testing.T) {
	// The backgrounds a stroke or text can sit on: the canvas and the node fill.
	backgrounds := []string{"#ffffff", "#f8fafc"}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range colourLitRe.FindAllStringSubmatch(string(src), -1) {
			kind, hex := m[1], "#"+strings.ToLower(m[2])
			min, what := 3.0, "stroke"
			switch kind {
			case `fillcolor="`, "fill:":
				continue // a background, checked from the other side
			case `fontcolor="`, "color:":
				min, what = 4.5, "text"
			}
			for _, bg := range backgrounds {
				if r := contrast(hex, bg); r < min {
					t.Errorf("%s: %s %s is %.2f:1 on %s, want >= %.1f:1", f, what, hex, r, bg, min)
				}
			}
			checked++
		}
	}
	if checked < 8 {
		t.Fatalf("checked only %d colour literals; the scan is not finding them", checked)
	}

	// The root node has its own fill; its border must stand out from it too.
	fill := regexp.MustCompile(`fillcolor="(#[0-9a-f]{6})"`).FindStringSubmatch(rootStyle)[1]
	border := regexp.MustCompile(`\bcolor="(#[0-9a-f]{6})"`).FindStringSubmatch(rootStyle)[1]
	if r := contrast(border, fill); r < 3 {
		t.Errorf("root border %s is %.2f:1 on its fill %s, want >= 3:1", border, r, fill)
	}
}
