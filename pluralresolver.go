package i18next

import "math"

// PluralResolver picks the plural suffix (_one, _few, _ordinal_two, ...)
// for a language and count.
type PluralResolver struct {
	languageUtils *LanguageUtils
	prepend       any
	logger        *Logger
	cache         map[string]*PluralRules // nil value = the dummy rule
}

func newPluralResolver(lu *LanguageUtils, prepend any, logger *Logger) *PluralResolver {
	return &PluralResolver{languageUtils: lu, prepend: prepend, logger: logger.create("pluralResolver"), cache: map[string]*PluralRules{}}
}

// ClearCache empties the rule cache.
func (p *PluralResolver) ClearCache() { p.cache = map[string]*PluralRules{} }

func ordinalOption(options *Object) bool { return truthy(get(options, "ordinal")) }

func (p *PluralResolver) rule(code any, ordinal bool) *PluralRules {
	// Intl.PluralRules(undefined) uses the default locale (en in Node).
	text := "en"
	if !isNullish(code) {
		text = toJSString(code)
	}
	src := text
	if text == "dev" {
		src = "en"
	}
	cleaned := rstr(cleanedCode(src))
	kind := "cardinal"
	if ordinal {
		kind = "ordinal"
	}
	key := cleaned + "\x00" + kind
	if r, ok := p.cache[key]; ok {
		return r
	}
	found, err := pluralRulesFor(cleaned, kind)
	if err != nil {
		if !containsAny(text, "-_") {
			return nil
		}
		return p.rule(p.languageUtils.GetLanguagePartFromCode(text), ordinal)
	}
	if len(p.cache) >= 1000 {
		p.cache = map[string]*PluralRules{}
	}
	p.cache[key] = found
	return found
}

func containsAny(s, chars string) bool {
	for i := 0; i < len(chars); i++ {
		for j := 0; j < len(s); j++ {
			if s[j] == chars[i] {
				return true
			}
		}
	}
	return false
}

func categoriesOf(r *PluralRules) []string {
	if r == nil {
		return []string{"one", "other"}
	}
	return r.Categories()
}

// countNumber is ToNumber(count), as Intl.PluralRules.select applies it.
func countNumber(count any) float64 {
	switch x := count.(type) {
	case float64:
		return x
	case bool:
		if x {
			return 1
		}
		return 0
	case nil:
		return 0
	case string:
		if f, ok := toNumber(x); ok {
			return f
		}
	case []any:
		if f, ok := toNumber(toJSString(x)); ok {
			return f
		}
	}
	return math.NaN()
}

func (p *PluralResolver) prefix(ordinal bool) string {
	pre := rstr(p.prepend)
	if isUndefined(p.prepend) {
		pre = "undefined"
	}
	if ordinal {
		return pre + "ordinal" + pre
	}
	return pre
}

// NeedsPlural reports whether the language has more than one plural form.
func (p *PluralResolver) NeedsPlural(code any, options *Object) bool {
	return len(categoriesOf(p.rule(code, ordinalOption(options)))) > 1
}

// GetSuffixes lists the plural suffixes of a language in i18next's order.
func (p *PluralResolver) GetSuffixes(code any, options *Object) []string {
	ordinal := ordinalOption(options)
	pre := p.prefix(ordinal)
	cats := categoriesOf(p.rule(code, ordinal))
	out := make([]string, len(cats))
	for i, c := range cats {
		out[i] = pre + c
	}
	return out
}

// GetPluralFormsOfKey is the key with each plural suffix.
func (p *PluralResolver) GetPluralFormsOfKey(code any, key string, options *Object) []string {
	out := p.GetSuffixes(code, options)
	for i, s := range out {
		out[i] = key + s
	}
	return out
}

// GetSuffix is the suffix for count ("_one", "_ordinal_two", ...).
func (p *PluralResolver) GetSuffix(code any, count any, options *Object) string {
	ordinal := ordinalOption(options)
	r := p.rule(code, ordinal)
	cat := "other"
	if r == nil {
		if c, ok := count.(float64); ok && c == 1 {
			cat = "one"
		}
	} else {
		cat = r.Select(countNumber(count))
	}
	return p.prefix(ordinal) + cat
}
