package store

import (
	"strings"

	"playtrail/internal/textnorm"

	"modernc.org/sqlite"
)

// SQLite's NOCASE only knows ASCII; this collation also folds accented letters.
func init() {
	sqlite.MustRegisterCollationUtf8("LGFOLD", func(a, b string) int { return strings.Compare(textnorm.Fold(a), textnorm.Fold(b)) })
}
