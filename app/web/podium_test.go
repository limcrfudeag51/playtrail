package web

import (
	"os"
	"strings"
	"testing"
)

// Safari gives a picture on the podium in Charts no width at all unless the stylesheet does: the photos were gone on an iPad and
// the one of number one on an iPhone. It also lets the blurred glow through the round corners without a clip-path.
func TestPodiumPicturesHaveAWidth(t *testing.T) {
	b, err := os.ReadFile("static/charts.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	for rule, needs := range map[string]string{"\n.cpimage{": "width:100%;", "\n.cppodium{align-items:end;": "clip-path:inset(0 round 26px)"} {
		_, body, found := strings.Cut(css, rule)
		body, _, _ = strings.Cut(body, "}")
		if !found || !strings.Contains(body, needs) {
			t.Errorf("%s lost %s", strings.TrimSpace(rule), needs)
		}
	}
}
