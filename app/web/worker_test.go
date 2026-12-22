package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// sw.js keeps every script and stylesheet, and names nothing that is not there.
func TestWorkerKeepsEveryFile(t *testing.T) {
	read := func(f string) string {
		b, err := fs.ReadFile(FS(), f)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	worker := read("sw.js")
	list := worker[strings.Index(worker, "FILES = [")+len("FILES = ["):]
	for _, f := range regexp.MustCompile(`'/([^']+)'`).FindAllStringSubmatch(list[:strings.Index(list, "]")], -1) {
		if _, err := fs.Stat(FS(), f[1]); err != nil {
			t.Errorf("sw.js wants %s, which is not there: no browser would get the new version", f[1])
		}
	}
	for _, kind := range []string{"*.js", "*.css"} {
		files, _ := fs.Glob(FS(), kind)
		for _, f := range files {
			if f != "sw.js" && !strings.Contains(worker, "'/"+f+"'") {
				t.Errorf("sw.js does not keep %s", f)
			}
		}
	}
	// Safari holds on to preloaded modules: after an update it would run the new app.js with an old lib.js.
	if strings.Contains(read("index.html"), "modulepreload") {
		t.Error("index.html preloads modules")
	}
}
