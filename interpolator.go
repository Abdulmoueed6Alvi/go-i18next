package i18next

import (
	"fmt"
	"regexp"
	"strings"
)

// EscapeFunc escapes an interpolated value (interpolation.escape).
type EscapeFunc = func(value any) any

// MissingInterpolationHandler is called for {{name}} with no value: it gets
// the text, the match (the whole placeholder and its inside) and the t()
// options, and returns the text to put in (a non-string gives "").
type MissingInterpolationHandler = func(text string, match []string, options *Object) any

const anyChar = `[^\n\r\x{2028}\x{2029}]`

// Interpolator replaces {{variables}} and resolves $t(nested) keys.
type Interpolator struct {
	options *Object
	logger  *Logger
	format  func(value any, format any, lng any, options *Object) any

	escape                  EscapeFunc
	escapeValue             any
	useRawValueToEscape     any
	formatSeparator         string
	prefixText              string
	nestingPrefixText       string
	nestingOptionsSeparator string
	maxReplaces             int
	alwaysFormat            any
	regexp                  *regexp.Regexp
	regexpUnescape          *regexp.Regexp
	nestingRegexp           *regexp.Regexp
	prefixPattern           string
}

var (
	reHasBraces = regexp.MustCompile(`(?s)\{.*\}`)
	reNestOptCh = regexp.MustCompile(`["'\\&<>\x00-\x1f]`)
)

func newInterpolator(options *Object, logger *Logger) *Interpolator {
	ip := &Interpolator{logger: logger.create("interpolator"), options: options}
	ip.init(options)
	return ip
}

func (ip *Interpolator) init(options *Object) {
	if !truthy(get(options, "interpolation")) {
		o := NewObject()
		o.Set("escapeValue", true)
		options.Set("interpolation", o)
	}
	io := get(options, "interpolation")
	g := func(k string) any { return get(io, k) }
	ip.escape = escapeHTML
	if fn, ok := g("escape").(EscapeFunc); ok {
		ip.escape = fn
	} else if fn, ok := g("escape").(func(string) string); ok {
		ip.escape = func(v any) any {
			if s, ok := v.(string); ok {
				return fn(s)
			}
			return fn(makeString(v))
		}
	}
	ip.escapeValue = orDefault(g("escapeValue"), true)
	ip.useRawValueToEscape = orDefault(g("useRawValueToEscape"), false)
	prefix, suffix := g("prefix"), g("suffix")
	prefixRe, suffixRe := `\{\{`, `\}\}`
	if truthy(prefix) {
		prefixRe = regexEscape(toJSString(prefix))
	}
	if truthy(suffix) {
		suffixRe = regexEscape(toJSString(suffix))
	}
	ip.prefixPattern = "{{"
	if truthy(prefix) {
		ip.prefixPattern = prefixRe
	}
	ip.formatSeparator = ","
	if truthy(g("formatSeparator")) {
		ip.formatSeparator = toJSString(g("formatSeparator"))
	}
	unescapePrefix, unescapeSuffix := g("unescapePrefix"), g("unescapeSuffix")
	unPre, unSuf := "-", ""
	if truthy(unescapeSuffix) {
		unPre = ""
	} else if truthy(unescapePrefix) {
		unPre = regexEscape(toJSString(unescapePrefix))
	}
	if unPre == "" && truthy(unescapeSuffix) {
		unSuf = regexEscape(toJSString(unescapeSuffix))
	}
	ip.prefixText = "{{"
	if truthy(prefix) {
		ip.prefixText = toJSString(prefix)
	}
	ip.nestingPrefixText = "$t("
	if truthy(g("nestingPrefix")) {
		ip.nestingPrefixText = toJSString(g("nestingPrefix"))
	}
	nestingSuffix := ")"
	if truthy(g("nestingSuffix")) {
		nestingSuffix = toJSString(g("nestingSuffix"))
	}
	ip.nestingOptionsSeparator = ","
	if truthy(g("nestingOptionsSeparator")) {
		ip.nestingOptionsSeparator = toJSString(g("nestingOptionsSeparator"))
	}
	ip.maxReplaces = 1000
	if n, ok := g("maxReplaces").(float64); ok && truthy(n) {
		ip.maxReplaces = int(n)
	}
	ip.alwaysFormat = orDefault(g("alwaysFormat"), false)
	ip.regexp = regexp.MustCompile(prefixRe + "(" + anyChar + "+?)" + suffixRe)
	ip.regexpUnescape = regexp.MustCompile(prefixRe + unPre + "(" + anyChar + "+?)" + unSuf + suffixRe)
	ip.nestingRegexp = regexp.MustCompile(regexEscape(ip.nestingPrefixText) +
		`((?:[^()"']|"[^"]*"|'[^']*'|\((?:[^()"']|"[^"]*"|'[^']*')*\))*?)` + regexEscape(nestingSuffix))
}

func (ip *Interpolator) deepFindWithDefaults(data, defaultData any, key string) any {
	path := getPathWithDefaults(data, defaultData, key)
	if isNullish(path) && truthy(get(ip.options, "ignoreJSONStructure")) {
		sep := orDefault(get(ip.options, "keySeparator"), ".")
		path = deepFind(data, key, sep)
		if isUndefined(path) {
			path = deepFind(defaultData, key, sep)
		}
	}
	return path
}

func (ip *Interpolator) callFormat(value, format, lng any, options *Object) any {
	if ip.format == nil {
		return value
	}
	return ip.format(value, format, lng, options)
}

// Interpolate replaces the {{variables}} in text with values from data.
func (ip *Interpolator) Interpolate(text any, data any, lng any, options *Object) any {
	return ip.interpolate(text, data, lng, options, nil)
}

func (ip *Interpolator) interpolate(text any, data any, lng any, options *Object, escape EscapeFunc) any {
	original := text
	defaultData := get(get(ip.options, "interpolation"), "defaultVariables")
	if !truthy(defaultData) {
		defaultData = NewObject()
	}
	handleFormat := func(key string) any {
		if !strings.Contains(key, ip.formatSeparator) {
			path := ip.deepFindWithDefaults(data, defaultData, key)
			if truthy(ip.alwaysFormat) {
				merged := spread(options, data)
				merged.Set("interpolationkey", key)
				return ip.callFormat(path, Undefined, lng, merged)
			}
			return path
		}
		p := strings.Split(key, ip.formatSeparator)
		k := jsTrim(p[0])
		f := jsTrim(strings.Join(p[1:], ip.formatSeparator))
		merged := spread(options, data)
		merged.Set("interpolationkey", k)
		return ip.callFormat(ip.deepFindWithDefaults(data, defaultData, k), f, lng, merged)
	}
	missingHandler := missingInterpolationHandler(get(options, "missingInterpolationHandler"))
	if missingHandler == nil {
		missingHandler = missingInterpolationHandler(get(ip.options, "missingInterpolationHandler"))
	}
	skipOnVariables := orDefault(get(get(options, "interpolation"), "skipOnVariables"),
		get(get(ip.options, "interpolation"), "skipOnVariables"))
	str, isStr := text.(string)
	if isStr && !strings.Contains(str, ip.prefixText) {
		return text
	}
	if escape == nil {
		escape = func(v any) any {
			if truthy(ip.escapeValue) {
				return ip.escape(v)
			}
			return v
		}
		if isStr && strings.Contains(str, ip.nestingPrefixText) {
			optionsRegexp := regexp.MustCompile(regexEscape(ip.nestingOptionsSeparator) + `[ ]*\{`)
			var out strings.Builder
			lastEnd := 0
			for _, m := range ip.nestingRegexp.FindAllStringSubmatchIndex(str, -1) {
				inner := m[0] + len(ip.nestingPrefixText)
				group := str[m[2]:m[3]]
				start := -1
				if om := optionsRegexp.FindStringIndex(group); om != nil {
					start = inner + om[1] - 1
				}
				end := inner + strings.LastIndex(group, "}") + 1
				if start != -1 && end > start && !strings.HasPrefix(str[start:], ip.prefixText) {
					out.WriteString(makeString(ip.interpolate(str[lastEnd:start], data, lng, options, escape)))
					out.WriteString(str[start:end])
					lastEnd = end
				}
			}
			if lastEnd > 0 {
				return out.String() + makeString(ip.interpolate(str[lastEnd:], data, lng, options, escape))
			}
		}
	}
	if !isStr {
		return text
	}
	type todo struct {
		re       *regexp.Regexp
		safe     EscapeFunc
		unescape bool
	}
	todos := []todo{{ip.regexpUnescape, func(v any) any { return v }, true}, {ip.regexp, escape, false}}
	var unescaped [][2]int
	shift := 0
	for _, td := range todos {
		replaces := 0
		lastIndex := 0
		for lastIndex <= len(str) {
			loc := td.re.FindStringSubmatchIndex(str[lastIndex:])
			if loc == nil {
				break
			}
			for i := range loc {
				if loc[i] >= 0 {
					loc[i] += lastIndex
				}
			}
			matchIndex, matchEnd := loc[0], loc[1]
			whole := str[matchIndex:matchEnd]
			at := matchIndex - shift
			written := -1
			for _, w := range unescaped {
				if at >= w[0] && at < w[1] {
					written = w[1]
					break
				}
			}
			if written >= 0 {
				lastIndex = written + shift
				continue
			}
			group := str[loc[2]:loc[3]]
			matchedVar := jsTrim(group)
			value := handleFormat(matchedVar)
			lastIndex = matchEnd
			if isUndefined(value) {
				if missingHandler != nil {
					temp := missingHandler(str, []string{whole, group}, options)
					if s, ok := temp.(string); ok {
						value = s
					} else {
						value = ""
					}
				} else if options != nil && hasKey(options, jsTrim(strings.Split(matchedVar, ip.formatSeparator)[0])) {
					value = ""
				} else if truthy(skipOnVariables) {
					ip.logger.once(makeString(original)+"\x00"+whole, "warn",
						"missed to pass in variable "+matchedVar+" for interpolating "+makeString(original))
					continue
				} else {
					ip.logger.warn("missed to pass in variable " + matchedVar + " for interpolating " + str)
					value = ""
				}
			} else if _, ok := value.(string); !ok && !truthy(ip.useRawValueToEscape) {
				value = makeString(value)
			}
			safeValue := makeString(td.safe(value))
			str = str[:matchIndex] + safeValue + str[matchEnd:]
			if truthy(skipOnVariables) {
				if td.unescape {
					unescaped = append(unescaped, [2]int{matchIndex, matchIndex + len(safeValue)})
				} else {
					shift += len(safeValue) - len(whole)
				}
				lastIndex = matchEnd + len(safeValue) - len(whole)
			} else {
				lastIndex = 0
			}
			replaces++
			if replaces >= ip.maxReplaces {
				break
			}
		}
	}
	return str
}

func missingInterpolationHandler(v any) MissingInterpolationHandler {
	switch fn := v.(type) {
	case MissingInterpolationHandler:
		return fn
	case func(string, []string) any:
		return func(t string, m []string, _ *Object) any { return fn(t, m) }
	case func(string, []string) string:
		return func(t string, m []string, _ *Object) any { return fn(t, m) }
	}
	return nil
}

func escapeNestingOptionsValue(v any) string {
	return reNestOptCh.ReplaceAllStringFunc(makeString(v), func(c string) string {
		return fmt.Sprintf(`\u%04x`, c[0])
	})
}

// nestFunc translates a nested key with options.
type nestFunc func(key string, options *Object) any

// Nest resolves $t(key) in text; fc returns the nested translation. Like
// i18next, a replace object in options is changed in place.
func (ip *Interpolator) Nest(text any, fc nestFunc, options *Object) any {
	str, ok := text.(string)
	if !ok || !strings.Contains(str, ip.nestingPrefixText) {
		return text
	}
	var out strings.Builder
	lastEnd := 0
	for _, m := range ip.nestingRegexp.FindAllStringSubmatchIndex(str, -1) {
		inner := str[m[2]:m[3]]
		var cloned *Object
		if r := get(options, "replace"); truthy(r) && !isString(r) {
			// i18next changes the replace object itself here, so the change shows
			// wherever that object is used later in this call (usedParams too).
			if ro, ok := r.(*Object); ok {
				ro.Set("applyPostProcessor", false)
				ro.Delete("defaultValue")
				cloned = ro
			} else if isList(r) {
				cloned = spread(r)
				cloned.Set("applyPostProcessor", false)
			} else {
				cloned = NewObject()
			}
		} else {
			cloned = spread(options)
			cloned.Set("applyPostProcessor", false)
			cloned.Delete("defaultValue")
		}
		var formatters []string
		keyEnd := -1
		if reHasBraces.MatchString(inner) {
			keyEnd = strings.LastIndex(inner, "}") + 1
		} else {
			keyEnd = strings.Index(inner, ip.formatSeparator)
		}
		if keyEnd != -1 {
			for _, f := range splitFormats(inner[keyEnd:], ip.formatSeparator) {
				if t := jsTrim(f); t != "" {
					formatters = append(formatters, t)
				}
			}
			inner = inner[:keyEnd]
		}
		key, opts := ip.handleHasOptions(jsTrim(inner), cloned, options)
		value := fc(key, opts)
		if truthy(value) && str[m[0]:m[1]] == str && !isString(value) {
			return value
		}
		s, isStr := value.(string)
		if !isStr {
			s = makeString(value)
		}
		if s == "" {
			ip.logger.warn("missed to resolve " + inner + " for nesting " + str)
		}
		var result any = s
		if len(formatters) > 0 {
			fmtOptions := spread(options)
			fmtOptions.Set("interpolationkey", jsTrim(inner))
			result = jsTrim(s)
			for _, f := range formatters {
				result = ip.callFormat(result, f, get(options, "lng"), fmtOptions)
			}
		}
		out.WriteString(str[lastEnd:m[0]])
		out.WriteString(makeString(result))
		lastEnd = m[1]
	}
	if lastEnd > 0 {
		return out.String() + str[lastEnd:]
	}
	return str
}

func (ip *Interpolator) handleHasOptions(key string, inherited *Object, options *Object) (string, *Object) {
	sep := ip.nestingOptionsSeparator
	if !strings.Contains(key, sep) {
		return key, inherited
	}
	pieces := regexp.MustCompile(regexEscape(sep)+`[ ]*\{`).Split(key, -1)
	template := "{undefined"
	if len(pieces) > 1 {
		template = "{" + pieces[1]
	}
	key = pieces[0]
	optionsString := ""
	parse := func(escape EscapeFunc) (*Object, error) {
		s := makeString(ip.interpolate(template, inherited, get(options, "lng"), options, escape))
		singles := strings.Count(s, "'")
		doubles := strings.Count(s, `"`)
		if singles%2 == 0 && doubles == 0 || doubles%2 != 0 {
			s = strings.ReplaceAll(s, "'", `"`)
		}
		optionsString = s
		v, err := ParseJSON([]byte(s))
		if err != nil {
			return nil, err
		}
		o, ok := v.(*Object)
		if !ok {
			return nil, fmt.Errorf("not an object")
		}
		return o, nil
	}
	parsed, err := parse(func(v any) any { return escapeNestingOptionsValue(v) })
	if err == nil && truthy(ip.escapeValue) {
		var verbatim []string
		for _, k := range parsed.Keys() {
			if strings.HasPrefix(k, "defaultValue") || k == "joinArrays" {
				verbatim = append(verbatim, k)
			}
		}
		if len(verbatim) > 0 {
			escaped, err2 := parse(func(v any) any { return escapeNestingOptionsValue(ip.escape(v)) })
			if err2 != nil {
				err = err2
			} else {
				for _, k := range verbatim {
					parsed.Set(k, get(escaped, k))
				}
			}
		}
	}
	if err != nil {
		ip.logger.warn("failed parsing options string in nesting for key "+key, err.Error())
		return key + sep + optionsString, inherited
	}
	cloned := spread(inherited, parsed)
	if dv, ok := get(cloned, "defaultValue").(string); ok && strings.Contains(dv, ip.prefixPattern) {
		cloned.Delete("defaultValue")
	}
	return key, cloned
}
