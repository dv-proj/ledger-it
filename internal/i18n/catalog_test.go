package i18n

import (
	"maps"
	"slices"
	"testing"
)

// Каждый язык должен содержать ровно те же ключи, что и базовый.
func TestLocalesComplete(t *testing.T) {
	base := slices.Sorted(maps.Keys(catalog[Default]))

	for lang, msgs := range catalog {
		for _, k := range base {
			if msgs[k] == "" {
				t.Errorf("%s: missing key %q", lang, k)
			}
		}

		for k := range msgs {
			if _, ok := catalog[Default][k]; !ok {
				t.Errorf("%s: key %q is absent in %s", lang, k, Default)
			}
		}
	}
}
