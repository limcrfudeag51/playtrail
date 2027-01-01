package web

import (
	"os"
	"strings"
	"testing"
)

// bindFilterMenu ends the listeners of the menus before it. Bound after the calendars in Charts, it also ended the one
// that closes an open calendar on a click beside it.
func TestChartsBindTheCalendarsLast(t *testing.T) {
	b, err := os.ReadFile("static/rankings.js")
	if err != nil {
		t.Fatal(err)
	}
	menu, cal := strings.Index(string(b), " bindFilterMenu("), strings.Index(string(b), " calHook(")
	if menu < 0 || cal < 0 || menu > cal {
		t.Fatalf("bindFilterMenu (at %d) has to come before calHook (at %d)", menu, cal)
	}
}
