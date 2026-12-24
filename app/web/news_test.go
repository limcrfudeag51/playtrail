package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// A name in NEWS that no setting has can never be seen, so the dot on the gear would stay for ever.
func TestNewSettingsExist(t *testing.T) {
	read := func(name string) string {
		b, err := fs.ReadFile(FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	list := regexp.MustCompile(`const NEWS = \{(.*)\};`).FindStringSubmatch(read("ui.js"))
	if list == nil {
		t.Fatal("no NEWS in ui.js")
	}
	settings := read("settings.js")
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(list[1], -1) {
		if !strings.Contains(settings, "srow('"+m[1]+"'") {
			t.Errorf("NEWS has %q, which is not a setting", m[1])
		}
	}
}
