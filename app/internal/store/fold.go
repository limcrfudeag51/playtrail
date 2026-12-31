package store

import (
	"database/sql/driver"
	"strings"

	"playtrail/internal/textnorm"

	"modernc.org/sqlite"
)

// SQLite's NOCASE only knows ASCII; this collation also folds accented letters.
// lgmatch(name, q) and lgany(name, q) search the way people type (textnorm.Match); q comes from typed().
func init() {
	sqlite.MustRegisterCollationUtf8("LGFOLD", func(a, b string) int { return strings.Compare(textnorm.Fold(a), textnorm.Fold(b)) })
	register := func(fn string, f func(name, q string) int64) {
		sqlite.MustRegisterDeterministicScalarFunction(fn, 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			name, _ := args[0].(string)
			q, _ := args[1].(string)
			return f(name, q), nil
		})
	}
	register("lgmatch", func(name, q string) int64 {
		if signs, ok := strings.CutPrefix(q, onlySigns); ok {
			switch name = Key(name); {
			case name == signs:
				return textnorm.MatchExact
			case strings.Contains(name, signs):
				return textnorm.MatchPart
			}
			return textnorm.NoMatch
		}
		return int64(textnorm.Match(textnorm.Searchable(name), q))
	})
	register("lgany", func(name, q string) int64 {
		if textnorm.MatchAny(textnorm.Searchable(name), q) {
			return 1
		}
		return 0
	})
}

const onlySigns = "=" // marks a search without letters or digits ("÷", "!!!"), which is compared as it is

// typed turns what someone typed into the q of lgmatch; "" when nothing was typed.
func typed(q string) string {
	if q = Key(q); q == "" {
		return ""
	}
	if s := textnorm.Searchable(q); s != "" {
		return s
	}
	return onlySigns + q
}
