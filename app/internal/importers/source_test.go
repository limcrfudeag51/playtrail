package importers

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"playtrail/internal/store"
)

// blanks gives n spaces.
type blanks int64

func (b *blanks) Read(p []byte) (int, error) {
	if *b <= 0 {
		return 0, io.EOF
	}
	n := min(len(p), int(*b))
	for i := range p[:n] {
		p[i] = ' '
	}
	*b -= blanks(n)
	return n, nil
}

// What comes after 512 MB counts too, and a file that does not come in whole is never "done".
func TestNothingOfAFileIsLeftOutInSilence(t *testing.T) {
	cut := errors.New("cut off")
	for source, data := range map[string][2]string{
		"lastfm": {"uts,artist,album,track\n1700000000,Rain,R,A\n", "1700000900,Rain,R,B\n"},
		"maloja": {`{"scrobbles":[{"time":1700000000,"track":{"artists":["Rain"],"title":"A"}}`, `,{"time":1700000900,"track":{"artists":["Rain"],"title":"B"}}]}`},
		"koito":  {`{"listens":[{"listened_at":"2023-11-14T10:00:00Z","track":{"aliases":[{"alias":"A"}]},"artists":[{"aliases":[{"alias":"Rain"}]}]}`, `,{"listened_at":"2023-11-14T11:00:00Z","track":{"aliases":[{"alias":"B"}]},"artists":[{"aliases":[{"alias":"Rain"}]}]}]}`},
	} {
		t.Run(source, func(t *testing.T) {
			t.Parallel()
			st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			imp, _ := Get(source)
			if sum, err := Run(st, imp, io.MultiReader(strings.NewReader(data[0]), iotest.ErrReader(cut)), nil); !errors.Is(err, cut) {
				t.Errorf("cut off: %+v %v", sum, err)
			}
			if testing.Short() {
				return
			}
			gap := blanks(513 << 20)
			var filler io.Reader = &gap
			if source == "lastfm" { // blanks would be part of a field there
				filler = io.LimitReader(lines{}, 513<<20)
			}
			sum, err := Run(st, imp, io.MultiReader(strings.NewReader(data[0]), filler, strings.NewReader(data[1])), nil)
			if err != nil || sum.Added != 2 {
				t.Errorf("a large file: %+v %v", sum, err)
			}
		})
	}
}

type lines struct{}

func (lines) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '\n'
	}
	return len(p), nil
}
