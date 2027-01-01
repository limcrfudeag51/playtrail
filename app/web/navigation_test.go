package web

import (
	"os"
	"strings"
	"testing"
)

// Small things a browser showed to be wrong before; each line keeps one of them away.
func TestPagesKeepWhatYouChose(t *testing.T) {
	for _, c := range []struct{ file, need, never, why string }{
		{"history.js", "'.calbody .sel', '.calbody .td'", ".sel,.td", "the calendar opens on the chosen week, not on this week above it"},
		{"lib.js", "?.n > now.n", "", "a slow answer must not replace the answer to a later question"},
		{"app.js", "leaving = pictures()", "", "the window Pictures goes too when you are back before the next page is there"},
		{"app.js", "list: { period: state.period", "", "back shows the period you left there"},
		{"library.js", "trouble(grid", "load(true).catch(", "a search that failed says so"},
		{"history.js", "trouble(box", "", "a search that failed says so"},
		{"rankings.js", "if(!limit&&twice(items))", "", "no artist twice when the ranking moves between two parts"},
		{"homegrids.css", "#heatset{margin:0;padding:0;border:0", "", "a fieldset has a frame of its own"},
		{"year.css", "margin-inline:calc(var(--pad)*-1)", "50vw", "50vw counts the scrollbar"},
	} {
		b, err := os.ReadFile("static/" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(b); !strings.Contains(s, c.need) || (c.never != "" && strings.Contains(s, c.never)) {
			t.Errorf("%s: %s", c.file, c.why)
		}
	}
}
