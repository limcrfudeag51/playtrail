package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A :has() that looks at the style attribute makes the browser go over the whole page again whenever the style of anything
// changes: 5 ms for each step of each animation on the year overview, in every look. Give the element a class instead.
func TestNoHasLooksInsideStyle(t *testing.T) {
	files, err := filepath.Glob("static/*.css")
	if err != nil || len(files) == 0 {
		t.Fatal("no stylesheets", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range strings.Split(string(b), ":has(")[1:] {
			depth, end := 1, 0
			for end < len(part) && depth > 0 {
				switch part[end] {
				case '(':
					depth++
				case ')':
					depth--
				}
				end++
			}
			if strings.Contains(part[:end], "[style") {
				t.Errorf("%s: :has(%s", f, part[:end])
			}
			if strings.Contains(part[:end], "img.on") { // set on every picture that comes in: 3.5 ms each on a long history
				t.Errorf("%s: :has(%s", f, part[:end])
			}
		}
	}
}

// A cover that is scrolled out of view may not fly: it would drop in from above, right across the page.
func TestOnlyCoversInViewFly(t *testing.T) {
	b, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"if (near) flyAs(from, 'hero')", "if (!h || !inSight(h)) return;\n      flyAs(h, 'hero')"} {
		if !strings.Contains(s, want) {
			t.Errorf("app.js no longer looks whether a cover is in view: %q", want)
		}
	}
	if n := strings.Count(s, ", 'hero')"); n != 2 {
		t.Errorf("%d places let a cover fly, want 2: check that the new one asks inSight first", n)
	}
}

// Choosing a photo turns "Choose photo" into "Change photo" while the button is busy; putting the old text back undid that.
func TestBusyButtonKeepsItsNewText(t *testing.T) {
	b, err := os.ReadFile("static/lib.js")
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(b), "export async function morph(")
	body, _, _ = strings.Cut(body, "\n}")
	done, read := strings.Index(body, "await fn()"), strings.LastIndex(body, "was = label(btn)")
	if show := strings.Index(body, "relabel(btn, CHECK"); done < 0 || read < done || show < read {
		t.Error("morph() must read the text of the button again after fn() and before it says it is done")
	}
}

// Only the chosen language is loaded: boot.js names the files, i18n.js the languages. A new one has to be in both.
func TestEveryLanguageLoads(t *testing.T) {
	boot, err := os.ReadFile("static/boot.js")
	if err != nil {
		t.Fatal(err)
	}
	words, err := os.ReadFile("static/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"nl", "fr", "zh-TW"} {
		if !strings.Contains(string(boot), "'"+l+"'") || !strings.Contains(string(words), "['"+l+"', ") {
			t.Errorf("%s is missing in boot.js or i18n.js", l)
		}
		if strings.Contains(string(words), "'./"+l+".js'") {
			t.Errorf("i18n.js loads %s for everyone", l)
		}
		b, err := os.ReadFile("static/" + l + ".js")
		if err != nil || !strings.Contains(string(b), "export default globalThis.playtrailWords = {") {
			t.Errorf("%s.js does not hand over its words: %v", l, err)
		}
	}
}
