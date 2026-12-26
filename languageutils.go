package i18next

import "strings"

// FallbackFunc is a fallbackLng function: it gets the language code
// (Undefined when there is none) and returns a code, a list of codes or an
// Object of them.
type FallbackFunc = func(code any) any

// LanguageUtils formats language codes and works out the lookup order
// ("de-AT" -> "de" -> fallbacks).
type LanguageUtils struct {
	options         *Object
	logger          *Logger
	formatted       map[string]any
	hierarchyCache  map[string][]any
	cachedFallback  any
	cachedFallbackS bool
}

func newLanguageUtils(options *Object, logger *Logger) *LanguageUtils {
	return &LanguageUtils{options: options, logger: logger.create("languageUtils"),
		formatted: map[string]any{}, hierarchyCache: map[string][]any{}, cachedFallback: Undefined}
}

func (l *LanguageUtils) opt(key string) any { return get(l.options, key) }

// ClearCache empties the caches.
func (l *LanguageUtils) ClearCache() {
	l.formatted = map[string]any{}
	l.hierarchyCache = map[string][]any{}
}

// GetScriptPartFromCode is "zh-Hant" for "zh-Hant-TW", nil when there is none.
func (l *LanguageUtils) GetScriptPartFromCode(code any) any {
	code = cleanedCode(code)
	s, ok := code.(string)
	if !ok || !strings.Contains(s, "-") {
		return nil
	}
	p := strings.Split(s, "-")
	if len(p) == 2 {
		return nil
	}
	p = p[:len(p)-1]
	if strings.ToLower(p[len(p)-1]) == "x" {
		return nil
	}
	return l.FormatLanguageCode(strings.Join(p, "-"))
}

// GetLanguagePartFromCode is "de" for "de-AT".
func (l *LanguageUtils) GetLanguagePartFromCode(code any) any {
	code = cleanedCode(code)
	s, ok := code.(string)
	if !ok || s == "" {
		return code
	}
	if !strings.Contains(s, "-") {
		return l.FormatLanguageCode(s)
	}
	return l.FormatLanguageCode(strings.Split(s, "-")[0])
}

// FormatLanguageCode puts a code in canonical form ("en-us" -> "en-US").
func (l *LanguageUtils) FormatLanguageCode(code any) any {
	s, ok := code.(string)
	if !ok {
		return code
	}
	if f, ok := l.formatted[s]; ok {
		return f
	}
	f := l.formatUncached(s)
	if len(l.formatted) >= 1000 {
		l.formatted = map[string]any{}
	}
	l.formatted[s] = f
	return f
}

func (l *LanguageUtils) formatUncached(code string) string {
	hasSubtags := strings.Contains(code, "-")
	if hasSubtags || l.opt("cleanCode") != false {
		canonical, err := Canonicalize(code)
		if err == nil && canonical != "" && (hasSubtags || strings.ToLower(canonical) == strings.ToLower(code)) {
			if truthy(l.opt("lowerCaseLng")) {
				return strings.ToLower(canonical)
			}
			return canonical
		}
		if err == nil && canonical != "" {
			return strings.ToLower(code)
		}
	}
	if truthy(l.opt("lowerCaseLng")) || truthy(l.opt("cleanCode")) && !hasSubtags {
		return strings.ToLower(code)
	}
	return code
}

func (l *LanguageUtils) isSupportedCode(code any) bool {
	if l.opt("load") == "languageOnly" || truthy(l.opt("nonExplicitSupportedLngs")) {
		code = l.GetLanguagePartFromCode(code)
	}
	lst := l.opt("supportedLngs")
	if !truthy(lst) {
		return true
	}
	switch x := lst.(type) {
	case string:
		c, ok := code.(string)
		return ok && strings.Contains(x, c)
	case []any:
		if len(x) == 0 {
			return true
		}
		formatted := l.FormatLanguageCode(code)
		for _, s := range x {
			if strictEqual(l.FormatLanguageCode(s), formatted) {
				return true
			}
		}
		return false
	}
	return true
}

// GetBestMatchFromCodes picks the first supported code, or the first fallback.
func (l *LanguageUtils) GetBestMatchFromCodes(codes any) any {
	if !present(codes) {
		return nil
	}
	list := toList(codes)
	var found any = Undefined
	supported := l.opt("supportedLngs")
	for _, code := range list {
		if truthy(found) {
			break
		}
		cleaned := l.FormatLanguageCode(code)
		if !truthy(supported) || l.isSupportedCode(cleaned) {
			found = cleaned
		}
	}
	if !truthy(found) && truthy(supported) {
		for _, code := range list {
			if truthy(found) {
				break
			}
			scOnly := l.GetScriptPartFromCode(code)
			if l.isSupportedCode(scOnly) {
				found = scOnly
				continue
			}
			lngOnly := l.GetLanguagePartFromCode(code)
			if l.isSupportedCode(lngOnly) {
				found = lngOnly
				continue
			}
			lngText := rstr(lngOnly)
			found = Undefined
			for _, x := range toList(supported) {
				s := rstr(l.FormatLanguageCode(x))
				if strictEqual(s, lngOnly) {
					found = s
					break
				}
				if !strings.Contains(s, "-") && !strings.Contains(lngText, "-") {
					continue
				}
				if strings.Contains(s, "-") && !strings.Contains(lngText, "-") && s[:strings.Index(s, "-")] == lngText {
					found = s
					break
				}
			}
		}
	}
	if !truthy(found) {
		fb := seq(l.GetFallbackCodes(l.opt("fallbackLng"), Undefined))
		if len(fb) > 0 {
			return fb[0]
		}
		return Undefined
	}
	return found
}

// GetFallbackCodes returns the fallback codes for code. Like i18next, with no
// code and a {"default": "en"} table this is the string itself.
func (l *LanguageUtils) GetFallbackCodes(fallbacks any, code any) any {
	if !truthy(fallbacks) {
		return []any{}
	}
	if fn, ok := fallbacks.(FallbackFunc); ok {
		fallbacks = normalize(fn(code))
	} else if fn, ok := fallbacks.(func(string) any); ok {
		fallbacks = normalize(fn(rstr(code)))
	} else if fn, ok := fallbacks.(func(string) []string); ok {
		fallbacks = normalize(fn(rstr(code)))
	}
	if s, ok := fallbacks.(string); ok {
		fallbacks = []any{s}
	}
	if list, ok := fallbacks.([]any); ok {
		return list
	}
	table, ok := fallbacks.(*Object)
	if !ok {
		return []any{}
	}
	ownFallback := func(k any) any {
		s, ok := k.(string)
		if !ok {
			return Undefined
		}
		return get(table, s)
	}
	if !truthy(code) {
		d := ownFallback("default")
		if truthy(d) {
			return d
		}
		return []any{}
	}
	found := ownFallback(code)
	if !truthy(found) {
		found = ownFallback(l.GetScriptPartFromCode(code))
	}
	if !truthy(found) {
		found = ownFallback(l.FormatLanguageCode(code))
	}
	if !truthy(found) {
		found = ownFallback(l.GetLanguagePartFromCode(code))
	}
	if !truthy(found) {
		found = ownFallback("default")
	}
	if !truthy(found) {
		return []any{}
	}
	return found
}

// ToResolveHierarchy is the list of codes to look a key up in, in order.
func (l *LanguageUtils) ToResolveHierarchy(code any, fallbackCode any) []any {
	fallback := l.opt("fallbackLng")
	var fallbackKey any = fallback
	if list, ok := fallback.([]any); ok {
		parts := make([]string, len(list))
		for i, x := range list {
			parts[i] = rstr(x)
		}
		fallbackKey = strings.Join(parts, "|")
	}
	if !l.sameFallbackKey(fallbackKey) {
		l.hierarchyCache = map[string][]any{}
		l.cachedFallback = fallbackKey
	}
	codeText, codeIsString := code.(string)
	_, fcIsString := fallbackCode.(string)
	cacheable := codeIsString && (isUndefined(fallbackCode) || fallbackCode == false || fcIsString) &&
		!(isUndefined(fallbackCode) && isFunc(fallback))
	cacheKey := ""
	if cacheable {
		fk := "undefined"
		if fallbackCode == false {
			fk = "boolean:false"
		} else if fcIsString {
			fk = "string:" + fallbackCode.(string)
		}
		cacheKey = itoa(len(codeText)) + ":" + codeText + "|" + fk
		if cached, ok := l.hierarchyCache[cacheKey]; ok {
			return append([]any{}, cached...)
		}
	}
	var source any = fallbackCode
	if fallbackCode == false {
		source = []any{}
	}
	if !truthy(source) {
		source = or(fallback, []any{})
	}
	fallbacks := seq(l.GetFallbackCodes(source, code))
	codes := []any{}
	add := func(c any) {
		if !truthy(c) {
			return
		}
		if l.isSupportedCode(c) {
			codes = append(codes, c)
		} else {
			l.logger.warn("rejecting language code not found in supportedLngs: " + rstr(c))
		}
	}
	load := l.opt("load")
	if codeIsString && (strings.Contains(codeText, "-") || strings.Contains(codeText, "_")) {
		if load != "languageOnly" {
			add(l.FormatLanguageCode(code))
		}
		if load != "languageOnly" && load != "currentOnly" {
			add(l.GetScriptPartFromCode(code))
		}
		if load != "currentOnly" {
			add(l.GetLanguagePartFromCode(code))
		}
	} else if codeIsString {
		add(l.FormatLanguageCode(code))
	}
	for _, fc := range fallbacks {
		formatted := l.FormatLanguageCode(fc)
		dup := false
		for _, c := range codes {
			if strictEqual(c, formatted) {
				dup = true
				break
			}
		}
		if !dup {
			add(formatted)
		}
	}
	if cacheable {
		if len(l.hierarchyCache) >= 1000 {
			l.hierarchyCache = map[string][]any{}
		}
		l.hierarchyCache[cacheKey] = codes
		return append([]any{}, codes...)
	}
	return codes
}

// sameFallbackKey is "fallbackLngKey === this._cachedFallbackLng".
func (l *LanguageUtils) sameFallbackKey(k any) bool {
	switch x := k.(type) {
	case string, bool, float64, nil, undefinedType:
		return strictEqual(x, l.cachedFallback)
	case *Object:
		y, ok := l.cachedFallback.(*Object)
		return ok && x == y
	}
	return false
}
