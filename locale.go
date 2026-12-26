package i18next

import (
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed data/plurals.json
var pluralsJSON []byte

// ErrInvalidLocale is wrapped by the errors that Canonicalize and the plural
// functions return for a tag that Intl would reject.
var ErrInvalidLocale = errors.New("i18next: invalid language tag")

type localeData struct {
	languageAliases map[string]string
	regionAliases   map[string]string
	types           map[string]*pluralTable
}

type pluralTable struct {
	overrides map[string]string
	rules     map[string]*Object
}

var (
	dataOnce   sync.Once
	bundled    *localeData
	reLang     = regexp.MustCompile(`(?i)\A(?:[a-z]{2,3}|[a-z]{5,8})\z`)
	reScript   = regexp.MustCompile(`(?i)\A[a-z]{4}\z`)
	reRegion   = regexp.MustCompile(`(?i)\A(?:[a-z]{2}|[0-9]{3})\z`)
	reVariant  = regexp.MustCompile(`(?i)\A(?:[a-z0-9]{5,8}|[0-9][a-z0-9]{3})\z`)
	rePrivate  = regexp.MustCompile(`(?i)\A[a-z0-9]{1,8}\z`)
	reSingle   = regexp.MustCompile(`(?i)\A[0-9a-wy-z]\z`)
	reExtPart  = regexp.MustCompile(`(?i)\A[a-z0-9]{2,8}\z`)
	reExtSplit = regexp.MustCompile(`(?i)-[a-wyz0-9]-|-x-`)
)

func stringMap(v any) map[string]string {
	out := map[string]string{}
	if o, ok := v.(*Object); ok {
		for _, k := range o.Keys() {
			if s, ok := get(o, k).(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

func data() *localeData {
	dataOnce.Do(func() {
		parsed, err := ParseJSON(pluralsJSON)
		if err != nil {
			panic(err)
		}
		d := &localeData{
			languageAliases: stringMap(get(parsed, "languageAliases")),
			regionAliases:   stringMap(get(parsed, "regionAliases")),
			types:           map[string]*pluralTable{},
		}
		for _, typ := range []string{"cardinal", "ordinal"} {
			t := get(parsed, typ)
			table := &pluralTable{overrides: stringMap(get(t, "overrides")), rules: map[string]*Object{}}
			if rules, ok := get(t, "rules").(*Object); ok {
				for _, k := range rules.Keys() {
					if o, ok := get(rules, k).(*Object); ok {
						table.rules[k] = o
					}
				}
			}
			d.types[typ] = table
		}
		bundled = d
	})
	return bundled
}

func invalidLocale(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidLocale, fmt.Sprintf(format, args...))
}

// Canonicalize is Intl.getCanonicalLocales(tag)[0]: it checks that a language
// tag is well formed, fixes its letter case and applies the common language
// and region aliases.
func Canonicalize(tag string) (string, error) {
	if tag == "" {
		return "", invalidLocale("%q", tag)
	}
	parts := strings.Split(tag, "-")
	language := parts[0]
	parts = parts[1:]
	if !reLang.MatchString(language) {
		return "", invalidLocale("%q", tag)
	}
	language = strings.ToLower(language)
	script, region := "", ""
	if len(parts) > 0 && reScript.MatchString(parts[0]) {
		p := strings.ToLower(parts[0])
		script = strings.ToUpper(p[:1]) + p[1:]
		parts = parts[1:]
	}
	if len(parts) > 0 && reRegion.MatchString(parts[0]) {
		region = strings.ToUpper(parts[0])
		parts = parts[1:]
	}
	var variants []string
	seen := map[string]bool{}
	for len(parts) > 0 && reVariant.MatchString(parts[0]) {
		v := strings.ToLower(parts[0])
		if seen[v] {
			return "", invalidLocale("duplicate variant in %q", tag)
		}
		seen[v] = true
		variants = append(variants, v)
		parts = parts[1:]
	}
	extensions, err := parseExtensions(parts, tag)
	if err != nil {
		return "", err
	}
	d := data()
	if aliasTo := d.languageAliases[language]; aliasTo != "" {
		aliasParts := strings.Split(aliasTo, "-")
		language = aliasParts[0]
		for _, p := range aliasParts[1:] {
			if reScript.MatchString(p) {
				if script == "" {
					script = p
				}
			} else if reRegion.MatchString(p) {
				if region == "" {
					region = p
				}
			}
		}
	}
	if region != "" {
		if r, ok := d.regionAliases[region]; ok {
			region = r
		}
	}
	sort.Strings(variants)
	var out []string
	for _, p := range append(append([]string{language, script, region}, variants...), extensions...) {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "-"), nil
}

func parseExtensions(parts []string, tag string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for len(parts) > 0 {
		singleton := parts[0]
		parts = parts[1:]
		if strings.ToLower(singleton) == "x" {
			if len(parts) == 0 {
				return nil, invalidLocale("invalid private use in %q", tag)
			}
			for _, p := range parts {
				if !rePrivate.MatchString(p) {
					return nil, invalidLocale("invalid private use in %q", tag)
				}
			}
			out = append(out, "x", strings.ToLower(strings.Join(parts, "-")))
			break
		}
		if !reSingle.MatchString(singleton) {
			return nil, invalidLocale("%q", tag)
		}
		singleton = strings.ToLower(singleton)
		if seen[singleton] {
			return nil, invalidLocale("duplicate extension in %q", tag)
		}
		seen[singleton] = true
		body := []string{singleton}
		for len(parts) > 0 && reExtPart.MatchString(parts[0]) {
			body = append(body, strings.ToLower(parts[0]))
			parts = parts[1:]
		}
		if len(body) == 1 {
			return nil, invalidLocale("empty extension in %q", tag)
		}
		out = append(out, strings.Join(body, "-"))
	}
	return out, nil
}

// IsValidLocale reports whether Canonicalize accepts tag.
func IsValidLocale(tag string) bool {
	_, err := Canonicalize(tag)
	return err == nil
}
