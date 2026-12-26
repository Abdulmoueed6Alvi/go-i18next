package i18next

import (
	"fmt"
	"math"
	"strings"
)

// FormatFunc formats a value for "{{value, name}}": it gets the value, the
// language and the options (the format's own options, the t() options and
// any formatParams for the value) and returns the formatted value.
type FormatFunc = func(value any, lng any, options *Object) any

// FormatFactory returns a function that formats one value; AddCached caches it
// per language and options.
type FormatFactory = func(lng any, options *Object) func(value any) any

// Formatter runs "{{value, format(options)}}" formats.
//
// i18next's built-in formats (number, currency, datetime, relativetime and
// list) use the JavaScript Intl API, which Go does not have, so register the
// ones you use with Add or AddCached.
type Formatter struct {
	logger          *Logger
	formatSeparator string
	formats         map[string]FormatFunc
}

func newFormatter(logger *Logger, options *Object) *Formatter {
	sep := get(get(options, "interpolation"), "formatSeparator")
	f := &Formatter{logger: logger.create("formatter"), formatSeparator: ",", formats: map[string]FormatFunc{}}
	if truthy(sep) {
		f.formatSeparator = toJSString(sep)
	}
	return f
}

// Add registers a format.
func (f *Formatter) Add(name string, fn FormatFunc) {
	f.formats[strings.ToLower(jsTrim(name))] = fn
}

// AddCached registers a format made by factory, cached per language and options.
func (f *Formatter) AddCached(name string, factory FormatFactory) {
	cache := map[string]func(any) any{}
	var order []string
	f.formats[strings.ToLower(jsTrim(name))] = func(value any, lng any, options *Object) any {
		keyOptions := options
		ikey := get(options, "interpolationkey")
		if truthy(ikey) && !isUndefined(get(options, toJSString(ikey))) {
			keyOptions = options.Copy()
			keyOptions.Set(toJSString(ikey), Undefined)
		}
		key := rstr(lng) + toJSON(keyOptions)
		if isUndefined(lng) {
			key = "undefined" + toJSON(keyOptions)
		}
		fn, ok := cache[key]
		if !ok {
			fn = factory(cleanedCode(lng), options)
			if len(order) >= 1000 {
				delete(cache, order[0])
				order = order[1:]
			}
			cache[key] = fn
			order = append(order, key)
		}
		return fn(value)
	}
}

// Format applies the formats in fmtText (separated by the format separator) to value.
func (f *Formatter) Format(value any, fmtText any, lng any, options *Object) any {
	if !truthy(fmtText) || isNullish(value) {
		return value
	}
	memo := value
	for _, part := range splitFormats(toJSString(fmtText), f.formatSeparator) {
		name, formatOptions := parseFormat(part)
		fn, ok := f.formats[name]
		if !ok {
			f.logger.warn("there was no format function for " + name)
			continue
		}
		memo = f.call(fn, memo, lng, formatOptions, options)
	}
	return memo
}

func (f *Formatter) call(fn FormatFunc, memo, lng any, formatOptions, options *Object) (out any) {
	out = memo
	defer func() {
		if r := recover(); r != nil {
			// A failing format keeps the value, as in i18next.
			f.logger.warn(fmt.Sprint(r))
			out = memo
		}
	}()
	valOptions := get(get(options, "formatParams"), toJSString(get(options, "interpolationkey")))
	if !truthy(valOptions) || !isDict(valOptions) {
		valOptions = NewObject()
	}
	l := or(get(valOptions, "locale"), get(valOptions, "lng"), get(options, "locale"), get(options, "lng"), lng)
	return fn(memo, l, spread(formatOptions, options, valOptions))
}

// parseFormat reads "currency(EUR)" or "number(minimumFractionDigits: 2)".
func parseFormat(text string) (string, *Object) {
	trimmed := jsTrim(text)
	name := strings.ToLower(trimmed)
	options := NewObject()
	openAt := strings.Index(trimmed, "(")
	if openAt < 0 {
		return name, options
	}
	name = jsTrim(strings.ToLower(trimmed[:openAt]))
	closeAt := strings.LastIndex(trimmed, ")")
	optStr := trimmed[openAt+1:]
	if closeAt > openAt {
		optStr = trimmed[openAt+1 : closeAt]
	}
	switch {
	case name == "currency" && !strings.Contains(optStr, ":"):
		options.Set("currency", jsTrim(optStr))
	case name == "relativetime" && !strings.Contains(optStr, ":"):
		options.Set("range", jsTrim(optStr))
	default:
		for _, opt := range strings.Split(optStr, ";") {
			if opt == "" {
				continue
			}
			pieces := strings.Split(opt, ":")
			val := strings.Trim(jsTrim(strings.Join(pieces[1:], ":")), "'")
			k := jsTrim(pieces[0])
			if !truthy(get(options, k)) {
				options.Set(k, val)
			}
			if val == "false" {
				options.Set(k, false)
			}
			if val == "true" {
				options.Set(k, true)
			}
			if _, ok := toNumber(val); ok && jsTrim(val) != "" {
				if n, ok := parseFloat(val); ok {
					options.Set(k, n)
				} else {
					options.Set(k, math.NaN())
				}
			}
		}
	}
	return name, options
}
