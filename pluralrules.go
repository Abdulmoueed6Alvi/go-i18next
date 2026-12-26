package i18next

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// pluralOrder is i18next's suffix order.
var pluralOrder = []string{"zero", "one", "two", "few", "many", "other"}

type relation struct {
	operand string
	mod     int
	negate  bool
	ranges  [][2]int64
}

type pluralRule struct {
	category string
	ors      [][]relation
}

// PluralRules picks a CLDR plural category the way Intl.PluralRules does in Node.
//
//	r, _ := i18next.NewPluralRules("ru", "cardinal")
//	r.Select(3) // "few"
type PluralRules struct {
	Type       string
	Locale     string
	RuleKey    string
	rules      []pluralRule
	categories []string
}

var (
	pluralCacheMu sync.Mutex
	pluralCache   = map[string]*PluralRules{}
	reOr          = regexp.MustCompile(`\s+or\s+`)
	reAnd         = regexp.MustCompile(`\s+and\s+`)
	reRelation    = regexp.MustCompile(`\A([niftvwce])\s*(?:%\s*([0-9]+))?\s*(!=|=)\s*(.+)\z`)
)

// NewPluralRules builds the rules for locale; typ is "cardinal" or "ordinal".
func NewPluralRules(locale, typ string) (*PluralRules, error) {
	if typ != "ordinal" {
		typ = "cardinal"
	}
	canonical, err := Canonicalize(locale)
	if err != nil {
		return nil, err
	}
	p := &PluralRules{Type: typ, Locale: canonical}
	table := data().types[typ]
	p.RuleKey = p.findRules(table)
	rules := table.rules[p.RuleKey]
	for _, cat := range rules.Keys() {
		if cat == "other" {
			continue
		}
		expr, _ := get(rules, cat).(string)
		ors, err := parseRule(expr)
		if err != nil {
			return nil, err
		}
		p.rules = append(p.rules, pluralRule{cat, ors})
	}
	for _, c := range pluralOrder {
		if own(rules, c) {
			p.categories = append(p.categories, c)
		}
	}
	return p, nil
}

func pluralRulesFor(locale, typ string) (*PluralRules, error) {
	if typ != "ordinal" {
		typ = "cardinal"
	}
	key := locale + "\x00" + typ
	pluralCacheMu.Lock()
	defer pluralCacheMu.Unlock()
	if r, ok := pluralCache[key]; ok {
		return r, nil
	}
	r, err := NewPluralRules(locale, typ)
	if err != nil {
		return nil, err
	}
	if len(pluralCache) >= 1000 {
		pluralCache = map[string]*PluralRules{}
	}
	pluralCache[key] = r
	return r, nil
}

// SelectPlural returns the plural category of number in locale.
func SelectPlural(locale string, number float64, typ string) (string, error) {
	r, err := pluralRulesFor(locale, typ)
	if err != nil {
		return "", err
	}
	return r.Select(number), nil
}

// PluralCategories lists locale's categories in i18next's suffix order.
func PluralCategories(locale, typ string) ([]string, error) {
	r, err := pluralRulesFor(locale, typ)
	if err != nil {
		return nil, err
	}
	return r.Categories(), nil
}

// Categories lists the categories in i18next's order (zero, one, two, few, many, other).
func (p *PluralRules) Categories() []string { return append([]string(nil), p.categories...) }

// Select returns the category of number.
func (p *PluralRules) Select(number float64) string {
	o, ok := pluralOperands(number)
	if !ok {
		return "other"
	}
	for _, rule := range p.rules {
		for _, ands := range rule.ors {
			all := true
			for _, rel := range ands {
				if !rel.test(o) {
					all = false
					break
				}
			}
			if all {
				return rule.category
			}
		}
	}
	return "other"
}

type operands struct {
	whole string
	milli int
	vals  map[string]int64
}

// pluralOperands are the CLDR operands of a number as Intl.PluralRules sees
// it (at most 3 fraction digits).
func pluralOperands(number float64) (operands, bool) {
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return operands{}, false
	}
	zero := map[string]int64{"i": 0, "v": 0, "w": 0, "f": 0, "t": 0, "e": 0}
	if number == 0 {
		return operands{whole: "0", vals: zero}, true
	}
	digits, point := shortestDigits(math.Abs(number))
	k := len(digits)
	var intPart, frac string
	switch {
	case point >= k:
		intPart = digits + strings.Repeat("0", point-k)
	case point > 0:
		intPart, frac = digits[:point], digits[point:]
	default:
		intPart = "0"
		frac = strings.Repeat("0", -point) + digits
	}
	padded := frac + "0000"
	milli, _ := strconv.Atoi(padded[:3])
	if padded[3] >= '5' {
		milli++
		if milli == 1000 {
			milli = 0
			intPart = incrementDigits(intPart)
		}
	}
	whole := strings.TrimLeft(intPart, "0")
	if whole == "" {
		whole = "0"
	}
	fracText := ""
	if milli != 0 {
		fracText = strings.TrimRight(fmt.Sprintf("%03d", milli), "0")
	}
	iText := whole
	if len(iText) > 18 {
		iText = iText[len(iText)-18:] // ICU keeps the lowest 18 digits for i
	}
	i, _ := strconv.ParseInt(iText, 10, 64)
	var f int64
	if fracText != "" {
		f, _ = strconv.ParseInt(fracText, 10, 64)
	}
	v := int64(len(fracText))
	return operands{whole: whole, milli: milli, vals: map[string]int64{"i": i, "v": v, "w": v, "f": f, "t": f, "e": 0}}, true
}

func incrementDigits(digits string) string {
	b := []byte(digits)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] != '9' {
			b[i]++
			return string(b)
		}
		b[i] = '0'
	}
	return "1" + string(b)
}

func modDigits(digits string, mod int) int64 {
	var r int64
	for i := 0; i < len(digits); i++ {
		r = (r*10 + int64(digits[i]-'0')) % int64(mod)
	}
	return r
}

func (rel relation) test(o operands) bool {
	hit := false
	inRanges := func(value int64) bool {
		for _, rg := range rel.ranges {
			if rg[0] <= value && value <= rg[1] {
				return true
			}
		}
		return false
	}
	if rel.operand == "n" {
		if o.milli == 0 {
			if rel.mod != 0 {
				hit = inRanges(modDigits(o.whole, rel.mod))
			} else if len(o.whole) <= 18 {
				value, _ := strconv.ParseInt(o.whole, 10, 64)
				hit = inRanges(value)
			}
		}
	} else {
		value := o.vals[rel.operand]
		if rel.mod != 0 {
			value %= int64(rel.mod)
		}
		hit = inRanges(value)
	}
	if rel.negate {
		return !hit
	}
	return hit
}

func parseRule(expr string) ([][]relation, error) {
	var ors [][]relation
	for _, andPart := range reOr.Split(expr, -1) {
		var ands []relation
		for _, rel := range reAnd.Split(andPart, -1) {
			m := reRelation.FindStringSubmatch(strings.TrimSpace(rel))
			if m == nil {
				return nil, fmt.Errorf("i18next: unsupported plural rule: %s", rel)
			}
			var ranges [][2]int64
			for _, item := range strings.Split(m[4], ",") {
				lo, hi, found := strings.Cut(strings.TrimSpace(item), "..")
				if !found {
					hi = lo
				}
				a, _ := strconv.ParseInt(strings.TrimSpace(lo), 10, 64)
				b, _ := strconv.ParseInt(strings.TrimSpace(hi), 10, 64)
				ranges = append(ranges, [2]int64{a, b})
			}
			operand := m[1]
			if operand == "c" {
				operand = "e"
			}
			mod := 0
			if m[2] != "" {
				mod, _ = strconv.Atoi(m[2])
			}
			ands = append(ands, relation{operand, mod, m[3] == "!=", ranges})
		}
		ors = append(ors, ands)
	}
	return ors, nil
}

func (p *PluralRules) findRules(table *pluralTable) string {
	base := reExtSplit.Split(p.Locale, 2)[0]
	if r, ok := table.overrides[base]; ok {
		return r
	}
	parts := strings.Split(base, "-")
	for n := len(parts); n > 0; n-- {
		candidate := strings.Join(parts[:n], "-")
		if r, ok := table.overrides[candidate]; ok {
			return r
		}
		if _, ok := table.rules[candidate]; candidate != "und" && ok {
			return candidate
		}
	}
	return "en"
}
