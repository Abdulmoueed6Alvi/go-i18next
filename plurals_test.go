package i18next

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
)

func mustSelect(t *testing.T, locale string, n float64, typ string) string {
	t.Helper()
	cat, err := SelectPlural(locale, n, typ)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestEnglishPlurals(t *testing.T) {
	for n, want := range map[float64]string{1: "one", 0: "other", 1.5: "other"} {
		if got := mustSelect(t, "en", n, "cardinal"); got != want {
			t.Errorf("en %v: %s, want %s", n, got, want)
		}
	}
	ordinals := map[float64]string{1: "one", 2: "two", 3: "few", 4: "other", 11: "other", 12: "other", 13: "other",
		21: "one", 22: "two", 23: "few", 101: "one", 111: "other"}
	for n, want := range ordinals {
		if got := mustSelect(t, "en", n, "ordinal"); got != want {
			t.Errorf("en ordinal %v: %s, want %s", n, got, want)
		}
	}
}

func TestOtherLanguages(t *testing.T) {
	cases := []struct {
		locale string
		n      float64
		want   string
	}{
		{"ru", 21, "one"}, {"ru", 22, "few"}, {"ru", 11, "many"}, {"ru", 1.5, "other"},
		{"ar", 0, "zero"}, {"ar-EG", 11, "many"}, {"pt-BR", 0, "one"}, {"pt-PT", 0, "other"},
		{"en", 1.0004, "one"}, {"en", 1.0005, "other"},
	}
	for _, c := range cases {
		if got := mustSelect(t, c.locale, c.n, "cardinal"); got != c.want {
			t.Errorf("%s %v: %s, want %s", c.locale, c.n, got, c.want)
		}
	}
	for locale, want := range map[string]string{"ru": "one few many other", "ar": "zero one two few many other", "ja-JP": "other", "xx": "one other"} {
		cats, err := PluralCategories(locale, "cardinal")
		if err != nil || strings.Join(cats, " ") != want {
			t.Errorf("%s categories: %v %v, want %s", locale, cats, err, want)
		}
	}
}

func TestCanonicalize(t *testing.T) {
	for _, tag := range []string{"e", "en--US", "abcd", "en-a", "1234", "en-US-x", ""} {
		if _, err := Canonicalize(tag); !errors.Is(err, ErrInvalidLocale) {
			t.Errorf("%q should be rejected", tag)
		}
	}
	for tag, want := range map[string]string{"EN-us": "en-US", "zh-hant-tw": "zh-Hant-TW", "iw-IL": "he-IL", "de-DD": "de-DE"} {
		if got, err := Canonicalize(tag); err != nil || got != want {
			t.Errorf("%s: %q %v, want %s", tag, got, err, want)
		}
	}
}

func TestPluralRulesMatchIntlForEveryCldrLocale(t *testing.T) {
	var data struct {
		Nums []float64  `json:"nums"`
		Out  [][]string `json:"out"`
	}
	if err := json.Unmarshal(runNode(t, "plurals.mjs"), &data); err != nil {
		t.Fatal(err)
	}
	for _, row := range data.Out {
		locale, kind, categories := row[0], row[1], row[2]
		rules, err := NewPluralRules(locale, kind)
		if categories == "ERR" {
			if err == nil {
				t.Errorf("%s should be rejected", locale)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %s: %v", locale, kind, err)
			continue
		}
		cats := rules.Categories()
		sort.Strings(cats)
		if got := strings.Join(cats, " "); got != categories {
			t.Errorf("%s %s categories: %s, want %s", locale, kind, got, categories)
		}
		mine := make([]string, len(data.Nums))
		for i, n := range data.Nums {
			mine[i] = rules.Select(n)
		}
		if got := strings.Join(mine, ","); got != row[3] {
			t.Errorf("%s %s: %s\nwant %s", locale, kind, got, row[3])
		}
	}
	t.Logf("%d locale and type pairs compared", len(data.Out))
}

func TestCanonicalLocalesMatchIntl(t *testing.T) {
	var pairs [][]*string
	if err := json.Unmarshal(runNode(t, "locales.mjs"), &pairs); err != nil {
		t.Fatal(err)
	}
	// A few dozen rare composite aliases (sign languages, old variants) are not applied.
	same := 0
	for _, p := range pairs {
		got, err := Canonicalize(*p[0])
		if err != nil && p[1] == nil || err == nil && p[1] != nil && got == *p[1] {
			same++
		}
	}
	if float64(same)/float64(len(pairs)) <= 0.98 {
		t.Errorf("only %d of %d tags match", same, len(pairs))
	}
	t.Logf("%d of %d tags match", same, len(pairs))
}
