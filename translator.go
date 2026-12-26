package i18next

import (
	"fmt"
	"strings"
)

// MaxNestingDepth is how deep $t() nesting may go before T panics with a
// *NestingError (i18next itself runs out of stack).
const MaxNestingDepth = 100

// NestingError is the panic value when $t() nesting goes deeper than MaxNestingDepth.
type NestingError struct{ Key string }

func (e *NestingError) Error() string {
	return fmt.Sprintf("i18next: nesting is more than %d levels deep at key %s", MaxNestingDepth, e.Key)
}

// PostProcessor changes a translation: it gets the value, the keys, the t()
// options and the translator, and returns the new value (nil keeps it).
type PostProcessor = func(value any, keys []string, options *Object, t *Translator) any

// MissingKeyHandler is called with saveMissing for each missing key.
type MissingKeyHandler = func(lngs []any, ns any, key string, fallbackValue any, updateMissing bool, options *Object)

// ParseMissingKeyHandler returns what t() gives for a missing key; defaultValue
// is Undefined unless a default value was used.
type ParseMissingKeyHandler = func(key string, defaultValue any, options *Object) any

// ReturnedObjectHandler is called when a key holds an object and
// returnObjects is off; what it returns is the result.
type ReturnedObjectHandler = func(key any, value any, options *Object) any

var notParamKeys = []string{"defaultValue", "ordinal", "context", "replace", "lng", "lngs", "fallbackLng", "ns",
	"keySeparator", "nsSeparator", "returnObjects", "returnDetails", "joinArrays", "postProcess", "interpolation"}

// Translator does the key lookup with namespaces, fallbacks, plurals,
// context, objects, interpolation and nesting.
type Translator struct {
	EventEmitter
	options        *Object
	store          *ResourceStore
	languageUtils  *LanguageUtils
	pluralResolver *PluralResolver
	interpolator   *Interpolator
	postProcessors map[string]func(value any, keys []string, options *Object, t *Translator) any
	hasLoaded      func(ns any) bool
	logger         *Logger
	language       any
	depth          int
}

type resolved struct {
	res, usedKey, exactUsedKey, usedLng, usedNS any
}

func (t *Translator) opt(key string) any { return get(t.options, key) }

func (t *Translator) changeLanguage(lng any) {
	if truthy(lng) {
		t.language = lng
	}
}

func shouldHandleAsObject(res any) bool {
	switch res.(type) {
	case string, bool, float64:
		return false
	}
	return true
}

func hasDefaultValue(options *Object) bool {
	for _, k := range options.Keys() {
		if strings.HasPrefix(k, "defaultValue") && !isUndefined(get(options, k)) {
			return true
		}
	}
	return false
}

func (t *Translator) exists(key any, o *Object) bool {
	opt := spread(o)
	if isNullish(key) {
		return false
	}
	r := t.resolve(key, opt)
	if isUndefined(r.res) {
		return false
	}
	return !(get(opt, "returnObjects") == false && shouldHandleAsObject(r.res))
}

func (t *Translator) extractFromKey(key string, opt *Object) (string, []any) {
	nsSeparator := orDefault(get(opt, "nsSeparator"), t.opt("nsSeparator"))
	if isUndefined(nsSeparator) {
		nsSeparator = ":"
	}
	keySeparator := orDefault(get(opt, "keySeparator"), t.opt("keySeparator"))
	namespaces := or(get(opt, "ns"), t.opt("defaultNS"), []any{})
	nsSep := toJSString(nsSeparator)
	wouldCheck := truthy(nsSeparator) && strings.Contains(key, nsSep)
	seemsNatural := wouldCheck && !truthy(t.opt("userDefinedKeySeparator")) && !truthy(get(opt, "keySeparator")) &&
		!truthy(t.opt("userDefinedNsSeparator")) && !truthy(get(opt, "nsSeparator")) &&
		!looksLikeObjectPath(key, nsSeparator, keySeparator)
	if wouldCheck && !seemsNatural {
		if t.interpolator.nestingRegexp.MatchString(key) {
			return key, nsList(namespaces)
		}
		parts := strings.Split(key, nsSep)
		if !strictEqual(nsSeparator, keySeparator) || containsString(toList(t.opt("ns")), parts[0]) {
			namespaces = parts[0]
			parts = parts[1:]
		}
		joiner := ","
		switch {
		case keySeparator == false:
			joiner = nsSep
		case !isUndefined(keySeparator):
			joiner = toJSString(keySeparator)
		}
		key = strings.Join(parts, joiner)
	}
	return key, nsList(namespaces)
}

func nsList(v any) []any {
	if s, ok := v.(string); ok {
		return []any{s}
	}
	return toList(v)
}

func lastOf(list []any) any {
	if len(list) == 0 {
		return Undefined
	}
	return list[len(list)-1]
}

func (t *Translator) translate(keysIn any, o *Object, lastKey []string) any {
	opt := spread(o)
	if isNullish(keysIn) {
		return ""
	}
	var keys []string
	if list, ok := keysIn.([]any); ok {
		for _, k := range list {
			keys = append(keys, toJSString(k))
		}
	} else if list, ok := keysIn.([]string); ok {
		keys = append(keys, list...)
	} else {
		keys = []string{toJSString(keysIn)}
	}
	if len(keys) == 0 {
		panic(fmt.Errorf("i18next: t() needs a key"))
	}
	returnDetails := orDefault(get(opt, "returnDetails"), t.opt("returnDetails"))
	keySeparator := orDefault(get(opt, "keySeparator"), t.opt("keySeparator"))
	key, namespaces := t.extractFromKey(keys[len(keys)-1], opt)
	namespace := lastOf(namespaces)
	nsSeparator := orDefault(get(opt, "nsSeparator"), t.opt("nsSeparator"))
	if isUndefined(nsSeparator) {
		nsSeparator = ":"
	}
	lng := or(get(opt, "lng"), t.language)
	appendNsCimode := or(get(opt, "appendNamespaceToCIMode"), t.opt("appendNamespaceToCIMode"))
	if l, ok := lng.(string); ok && strings.ToLower(l) == "cimode" {
		var res any = key
		if truthy(appendNsCimode) {
			res = toJSString(namespace) + toJSString(nsSeparator) + key
		}
		if truthy(returnDetails) {
			return &Details{Res: res, UsedKey: key, ExactUsedKey: key, UsedLng: lng, UsedNS: namespace, UsedParams: t.usedParams(opt)}
		}
		return res
	}

	r := t.resolve(keysToAny(keys), opt)
	res := r.res
	resUsedKey := or(r.usedKey, key)
	resExactUsedKey := or(r.exactUsedKey, key)
	joinArrays := orDefault(get(opt, "joinArrays"), t.opt("joinArrays"))
	count := get(opt, "count")
	needsPlural := !isUndefined(count) && !isString(count)
	hasDefault := hasDefaultValue(opt)
	ordinal := truthy(get(opt, "ordinal"))
	defaultSuffix := ""
	if needsPlural {
		defaultSuffix = t.pluralResolver.GetSuffix(lng, count, opt)
	}
	ordinalFallbackSuffix := ""
	if ordinal && needsPlural {
		noOrdinal := NewObject()
		noOrdinal.Set("ordinal", false)
		ordinalFallbackSuffix = t.pluralResolver.GetSuffix(lng, count, noOrdinal)
	}
	needsZero := needsPlural && !ordinal && count == 0.0
	sep := toJSString(t.opt("pluralSeparator"))
	var otherDefault any = Undefined
	if needsPlural {
		mid := sep
		if ordinal {
			mid = sep + "ordinal" + sep
		}
		otherDefault = get(opt, "defaultValue"+mid+"other")
	}
	otherDefault = nullish(get(opt, "defaultValue"), otherDefault)
	countDefault := nullish(get(opt, "defaultValue"+defaultSuffix), nullish(get(opt, "defaultValue"+ordinalFallbackSuffix), otherDefault))
	var zeroDefault any = Undefined
	if needsZero {
		zeroDefault = get(opt, "defaultValue"+sep+"zero")
	}
	defaultValue := nullish(zeroDefault, countDefault)

	resForObj := res
	if !truthy(res) && hasDefault {
		resForObj = defaultValue
	}
	_, joinIsString := joinArrays.(string)
	objectHit := truthy(resForObj) && isObject(resForObj) && !(joinIsString && isList(resForObj))
	objectNotReturned := objectHit && !truthy(get(opt, "returnObjects")) && !truthy(t.opt("returnObjects"))
	if handler := returnedObjectHandler(t.opt("returnedObjectHandler")); objectNotReturned && handler != nil {
		hopt := spread(opt)
		hopt.Set("ns", namespaces)
		out := handler(resUsedKey, resForObj, hopt)
		if truthy(returnDetails) {
			return t.details(r, out, opt)
		}
		return out
	}
	if objectNotReturned {
		t.logger.warn("accessing an object - but returnObjects options is not enabled!")
	}

	if objectHit && !objectNotReturned {
		if truthy(keySeparator) {
			_, isArray := resForObj.([]any)
			newKey := resUsedKey
			if isArray {
				newKey = resExactUsedKey
			}
			var copyObj any = NewObject()
			if isArray {
				copyObj = []any{}
			}
			for _, m := range keysOf(resForObj) {
				deepKey := toJSString(newKey) + toJSString(keySeparator) + m
				sub := spread(opt)
				if hasDefault && !truthy(res) {
					if shouldHandleAsObject(defaultValue) {
						sub.Set("defaultValue", get(defaultValue, m))
					} else {
						sub.Set("defaultValue", Undefined)
					}
				}
				sub.Set("joinArrays", false)
				sub.Set("ns", namespaces)
				value := t.translate(deepKey, sub, nil)
				if strictEqual(value, deepKey) {
					value = get(resForObj, m)
				}
				copyObj = setValue(copyObj, m, value)
			}
			res = copyObj
		}
	} else if list, ok := res.([]any); ok && joinIsString {
		parts := make([]string, len(list))
		for i, v := range list {
			parts[i] = makeString(v)
		}
		joined := strings.Join(parts, joinArrays.(string))
		res = joined
		if joined != "" {
			res = t.extendTranslation(joined, keys, opt, r, lastKey)
		}
	} else {
		usedDefault, usedKey := false, false
		if objectNotReturned {
			res = Undefined
		}
		if !t.isValidLookup(res) && hasDefault && !(objectNotReturned && shouldHandleAsObject(defaultValue)) {
			usedDefault = true
			res = defaultValue
		}
		if !t.isValidLookup(res) && !(usedDefault && res == "") {
			usedKey = true
			res = key
		}
		noValueFallback := truthy(get(opt, "missingKeyNoValueFallbackToKey")) || truthy(t.opt("missingKeyNoValueFallbackToKey"))
		resForMissing := res
		if noValueFallback && usedKey {
			resForMissing = Undefined
		}
		updateMissing := hasDefault && !strictEqual(defaultValue, res) && truthy(t.opt("updateMissing"))
		if !objectNotReturned && (usedKey || usedDefault || updateMissing) {
			shown := key
			if needsPlural && !updateMissing {
				shown = key + t.pluralResolver.GetSuffix(lng, count, opt)
			}
			if updateMissing {
				t.logger.logf("updateKey", lng, namespace, shown, defaultValue)
			} else {
				t.logger.logf("missingKey", lng, namespace, shown, res)
			}
			t.handleMissing(opt, lng, namespace, key, res, resForMissing, defaultValue, countDefault, otherDefault,
				defaultSuffix, needsPlural, needsZero, hasDefault, updateMissing)
		}
		res = t.extendTranslation(res, keys, opt, r, lastKey)
		if usedKey && res == key && truthy(t.opt("appendNamespaceToMissingKey")) {
			res = toJSString(namespace) + toJSString(nsSeparator) + key
		}
		if handler := parseMissingKeyHandler(t.opt("parseMissingKeyHandler")); (usedKey || usedDefault) && handler != nil {
			shownKey := key
			if truthy(t.opt("appendNamespaceToMissingKey")) {
				shownKey = toJSString(namespace) + toJSString(nsSeparator) + key
			}
			var dv any = Undefined
			if usedDefault {
				dv = res
			}
			res = handler(shownKey, dv, opt)
		}
	}
	if truthy(returnDetails) {
		return t.details(r, res, opt)
	}
	return res
}

func keysToAny(keys []string) []any {
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = k
	}
	return out
}

func returnedObjectHandler(v any) ReturnedObjectHandler {
	switch fn := v.(type) {
	case ReturnedObjectHandler:
		return fn
	case func(string, any) any:
		return func(k any, value any, _ *Object) any { return fn(toJSString(k), value) }
	}
	return nil
}

func parseMissingKeyHandler(v any) ParseMissingKeyHandler {
	switch fn := v.(type) {
	case ParseMissingKeyHandler:
		return fn
	case func(string, any) any:
		return func(k string, dv any, _ *Object) any { return fn(k, dv) }
	case func(string) string:
		return func(k string, _ any, _ *Object) any { return fn(k) }
	}
	return nil
}

func missingKeyHandler(v any) MissingKeyHandler {
	switch fn := v.(type) {
	case MissingKeyHandler:
		return fn
	case func([]any, any, string, any):
		return func(l []any, ns any, k string, fb any, _ bool, _ *Object) { fn(l, ns, k, fb) }
	}
	return nil
}

func (t *Translator) handleMissing(opt *Object, lng, namespace any, key string, res, resForMissing, defaultValue,
	countDefault, otherDefault any, defaultSuffix string, needsPlural, needsZero, hasDefault, updateMissing bool) {
	if !truthy(t.opt("saveMissing")) {
		return
	}
	sep := toJSString(t.opt("pluralSeparator"))
	current := or(get(opt, "lng"), t.language)
	fallbackLngs := seq(t.languageUtils.GetFallbackCodes(t.opt("fallbackLng"), current))
	var lngs []any
	switch saveTo := t.opt("saveMissingTo"); {
	case saveTo == "fallback" && len(fallbackLngs) > 0 && truthy(fallbackLngs[0]):
		lngs = fallbackLngs
	case saveTo == "all":
		lngs = t.languageUtils.ToResolveHierarchy(current, Undefined)
	default:
		lngs = []any{current}
	}
	send := func(l []any, k string, specificDefault any) {
		defaultForMissing := resForMissing
		if hasDefault && !strictEqual(specificDefault, res) {
			defaultForMissing = specificDefault
		}
		if handler := missingKeyHandler(t.opt("missingKeyHandler")); handler != nil {
			handler(l, namespace, k, defaultForMissing, updateMissing, opt)
		} else if t.hasLoaded != nil && t.hasLoaded(namespace) && k != "" && len(l) > 0 && truthy(l[0]) {
			if l0, ok := l[0].(string); ok {
				if ns, ok := namespace.(string); ok {
					t.store.AddResource(l0, ns, k, defaultForMissing, nil)
				}
			}
		}
		t.Emit("missingKey", l, namespace, k, res)
	}
	if truthy(t.opt("saveMissingPlurals")) && needsPlural {
		for _, language := range lngs {
			suffixes := t.pluralResolver.GetSuffixes(language, opt)
			zeroDefault := get(opt, "defaultValue"+sep+"zero")
			if needsZero && !isNullish(zeroDefault) && !containsStr(suffixes, sep+"zero") {
				suffixes = append(suffixes, sep+"zero")
			}
			for _, suffix := range suffixes {
				alt := otherDefault
				if suffix == defaultSuffix {
					alt = countDefault
				}
				send([]any{language}, key+suffix, nullish(nullish(get(opt, "defaultValue"+suffix), alt), defaultValue))
			}
		}
	} else {
		send(lngs, key, defaultValue)
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (t *Translator) extendTranslation(res any, keys []string, opt *Object, r resolved, lastKey []string) any {
	if !truthy(get(opt, "skipInterpolation")) {
		res = t.interpolateAndNest(res, keys, opt, r, lastKey)
	}
	return t.postProcess(res, keys, opt, r)
}

func (t *Translator) interpolateAndNest(res any, keys []string, opt *Object, r resolved, lastKey []string) any {
	ip := t.interpolator
	if truthy(get(opt, "interpolation")) {
		previous := *ip
		defer func() { *ip = previous }()
		merged := spread(opt)
		merged.Set("interpolation", spread(t.opt("interpolation"), get(opt, "interpolation")))
		ip.init(merged)
	}
	text, isStr := res.(string)
	skipOnVariables := false
	if isStr {
		skipOnVariables = truthy(orDefault(get(get(opt, "interpolation"), "skipOnVariables"),
			get(t.opt("interpolation"), "skipOnVariables")))
	}
	nestBefore := 0
	if skipOnVariables && strings.Contains(text, ip.nestingPrefixText) {
		nestBefore = len(ip.nestingRegexp.FindAllStringIndex(text, -1))
	}
	var data any = opt
	if replace := get(opt, "replace"); truthy(replace) && !isString(replace) {
		data = replace
	}
	if defaults := get(t.opt("interpolation"), "defaultVariables"); truthy(defaults) {
		data = spread(defaults, data)
	}
	res = ip.Interpolate(res, data, or(get(opt, "lng"), t.language, r.usedLng), opt)
	if skipOnVariables {
		after := 0
		if s, ok := res.(string); ok && strings.Contains(s, ip.nestingPrefixText) {
			after = len(ip.nestingRegexp.FindAllStringIndex(s, -1))
		}
		if nestBefore < after {
			opt.Set("nest", false)
		}
	}
	if !truthy(get(opt, "lng")) && truthy(r.res) {
		opt.Set("lng", or(t.language, r.usedLng))
	}
	if get(opt, "nest") != false {
		res = ip.Nest(res, func(k string, o *Object) any {
			if len(lastKey) > 0 && lastKey[0] == k && !truthy(get(opt, "context")) {
				t.logger.warn("It seems you are nesting recursively key: " + k + " in key: " + keys[0])
				return nil
			}
			if t.depth+1 > MaxNestingDepth {
				panic(&NestingError{Key: k})
			}
			t.depth++
			defer func() { t.depth-- }()
			return t.translate(k, o, keys)
		}, opt)
	}
	return res
}

func (t *Translator) postProcess(res any, keys []string, opt *Object, r resolved) any {
	names := or(get(opt, "postProcess"), t.opt("postProcess"))
	if s, ok := names.(string); ok {
		names = []any{s}
	}
	list, ok := names.([]any)
	if isNullish(res) || !ok || len(list) == 0 || get(opt, "applyPostProcessor") == false {
		return res
	}
	ppOptions := opt
	if truthy(t.opt("postProcessPassResolved")) {
		info := NewObject()
		info.Set("res", r.res)
		info.Set("usedKey", r.usedKey)
		info.Set("exactUsedKey", r.exactUsedKey)
		info.Set("usedLng", r.usedLng)
		info.Set("usedNS", r.usedNS)
		info.Set("usedParams", t.usedParams(opt))
		head := NewObject()
		head.Set("i18nResolved", info)
		ppOptions = spread(head, opt)
	}
	for _, n := range list {
		name := toJSString(n)
		processor, ok := t.postProcessors[name]
		if !ok {
			t.logger.once("postProcess:"+name, "warn", "postProcess: '"+name+"' is not registered on this i18next instance; call use() with it on this instance")
			continue
		}
		if out := processor(res, keys, ppOptions, t); !isNullish(out) {
			res = out
		}
	}
	return res
}

func (t *Translator) resolve(keysIn any, opt *Object) resolved {
	var found any = Undefined
	var r resolved
	r.usedKey, r.exactUsedKey, r.usedLng, r.usedNS = Undefined, Undefined, Undefined, Undefined
	sep := toJSString(t.opt("pluralSeparator"))
	contextSep := "_"
	if truthy(t.opt("contextSeparator")) {
		contextSep = toJSString(t.opt("contextSeparator"))
	}
	ordinal := truthy(get(opt, "ordinal"))
	var keys []any
	if s, ok := keysIn.(string); ok {
		keys = []any{s}
	} else {
		keys = seq(keysIn)
	}
	for _, k := range keys {
		if t.isValidLookup(found) {
			break
		}
		key, namespaces := t.extractFromKey(rstr(k), opt)
		r.usedKey = key
		if fb := t.opt("fallbackNS"); truthy(fb) {
			namespaces = append(append([]any(nil), namespaces...), toList(fb)...)
		}
		count := get(opt, "count")
		needsPlural := !isUndefined(count) && !isString(count)
		needsZero := needsPlural && !ordinal && count == 0.0
		context := get(opt, "context")
		needsContext := !isUndefined(context) && (isString(context) || isNumber(context)) && context != ""
		contextText := makeString(context)
		var codes []any
		if lngs := get(opt, "lngs"); truthy(lngs) {
			codes = seq(lngs)
		} else {
			codes = t.languageUtils.ToResolveHierarchy(or(get(opt, "lng"), t.language), get(opt, "fallbackLng"))
		}
		for _, ns := range namespaces {
			if t.isValidLookup(found) {
				break
			}
			r.usedNS = ns
			for _, code := range codes {
				if t.isValidLookup(found) {
					break
				}
				r.usedLng = code
				finalKeys := []string{key}
				pluralSuffix := ""
				if needsPlural {
					pluralSuffix = t.pluralResolver.GetSuffix(code, count, opt)
				}
				zeroSuffix := sep + "zero"
				ordinalPrefix := sep + "ordinal" + sep
				replaceOrdinal := func(s string) string { return strings.Replace(s, ordinalPrefix, sep, 1) }
				if needsPlural {
					if ordinal && strings.HasPrefix(pluralSuffix, ordinalPrefix) {
						finalKeys = append(finalKeys, key+replaceOrdinal(pluralSuffix))
					}
					finalKeys = append(finalKeys, key+pluralSuffix)
					if needsZero {
						finalKeys = append(finalKeys, key+zeroSuffix)
					}
				}
				if needsContext {
					contextKey := key + contextSep + contextText
					finalKeys = append(finalKeys, contextKey)
					if needsPlural {
						if ordinal && strings.HasPrefix(pluralSuffix, ordinalPrefix) {
							finalKeys = append(finalKeys, contextKey+replaceOrdinal(pluralSuffix))
						}
						finalKeys = append(finalKeys, contextKey+pluralSuffix)
						if needsZero {
							finalKeys = append(finalKeys, contextKey+zeroSuffix)
						}
					}
				}
				if needsPlural {
					otherSuffix := sep + "other"
					if ordinal {
						otherSuffix = ordinalPrefix + "other"
					}
					if pluralSuffix != otherSuffix {
						if needsContext {
							finalKeys = append([]string{key + contextSep + contextText + otherSuffix}, finalKeys...)
						}
						finalKeys = append([]string{key + otherSuffix}, finalKeys...)
					}
				}
				for len(finalKeys) > 0 {
					possible := finalKeys[len(finalKeys)-1]
					finalKeys = finalKeys[:len(finalKeys)-1]
					if possible == "" {
						break
					}
					if t.isValidLookup(found) {
						continue
					}
					r.exactUsedKey = possible
					found = t.store.GetResource(code, ns, possible, opt)
				}
			}
		}
	}
	r.res = found
	return r
}

func (t *Translator) isValidLookup(res any) bool {
	return !isUndefined(res) && !(!truthy(t.opt("returnNull")) && res == nil) &&
		!(!truthy(t.opt("returnEmptyString")) && res == "")
}

func (t *Translator) usedParams(options *Object) any {
	replace := get(options, "replace")
	useReplace := truthy(replace) && !isString(replace)
	var data any = options
	if useReplace {
		data = replace
		if count := get(options, "count"); !isUndefined(count) {
			s := spread(data)
			s.Set("count", count)
			data = s
		}
	}
	if defaults := get(t.opt("interpolation"), "defaultVariables"); truthy(defaults) {
		data = spread(defaults, data)
	}
	if !useReplace {
		s := spread(data)
		for _, k := range notParamKeys {
			s.Delete(k)
		}
		data = s
	}
	return data
}

func (t *Translator) details(r resolved, res any, opt *Object) *Details {
	return &Details{Res: res, UsedKey: r.usedKey, ExactUsedKey: r.exactUsedKey, UsedLng: r.usedLng, UsedNS: r.usedNS, UsedParams: t.usedParams(opt)}
}
