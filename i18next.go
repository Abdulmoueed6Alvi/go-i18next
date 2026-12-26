// Package i18next is a Go port of i18next (https://www.i18next.com), the
// JavaScript translation library: the same JSON files, keys, namespaces,
// fallbacks, CLDR plurals, context, interpolation, nesting and formats, and
// the same answers as i18next 27.2.15.
//
//	i18n := i18next.New(map[string]any{
//		"lng":         "de",
//		"fallbackLng": "en",
//		"resources": map[string]any{
//			"en": map[string]any{"translation": map[string]any{"hello": "Hello {{name}}!"}},
//			"de": map[string]any{"translation": map[string]any{"hello": "Hallo {{name}}!"}},
//		},
//	})
//	i18n.T("hello", map[string]any{"name": "Ada"}) // "Hallo Ada!"
package i18next

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Version is the i18next version whose behaviour this package follows.
const Version = "27.2.15"

var rtlLanguages = []string{"ar", "shu", "sqr", "ssh", "xaa", "yhd", "yud", "aao", "abh", "abv", "acm", "acq",
	"acw", "acx", "acy", "adf", "ads", "aeb", "aec", "afb", "ajp", "apc", "apd", "arb", "arq", "ars", "ary", "arz",
	"auz", "avl", "ayh", "ayl", "ayn", "ayp", "bbz", "pga", "he", "iw", "ps", "pbt", "pbu", "pst", "prp", "prd", "ug",
	"ur", "ydd", "yds", "yih", "ji", "yi", "hbo", "men", "xmn", "fa", "jpr", "peo", "pes", "prs", "dv", "sam", "ckb"}

// I18next is an i18next instance. Make one with New.
//
// An instance is not safe for use by several goroutines at once while it
// changes (ChangeLanguage, AddResource, ...); T itself only reads, but it
// keeps caches, so give each goroutine its own instance (CloneInstance shares
// the translations) or guard it with a mutex.
type I18next struct {
	EventEmitter
	// Options are the merged options, as i18next keeps them.
	Options          *Object
	userOptions      *Object
	postProcessors   map[string]PostProcessor
	configuredLngs   map[string]bool
	Language         any
	Languages        []any
	ResolvedLanguage any
	IsInitialized    bool
	Logger           *Logger
	Store            *ResourceStore
	Formatter        *Formatter
	Translator       *Translator
	LanguageUtils    *LanguageUtils
	PluralResolver   *PluralResolver
	Interpolator     *Interpolator
}

func defaults() *Object {
	o := NewObject()
	for _, kv := range [][2]any{
		{"debug", false}, {"ns", []any{"translation"}}, {"defaultNS", []any{"translation"}}, {"fallbackLng", false},
		{"fallbackNS", false}, {"supportedLngs", false}, {"nonExplicitSupportedLngs", false}, {"load", "all"},
		{"preload", false}, {"keySeparator", "."}, {"nsSeparator", ":"}, {"pluralSeparator", "_"},
		{"contextSeparator", "_"}, {"partialBundledLanguages", false}, {"saveMissing", false},
		{"updateMissing", false}, {"saveMissingTo", "fallback"}, {"saveMissingPlurals", true},
		{"missingKeyHandler", false}, {"missingInterpolationHandler", false}, {"postProcess", false},
		{"postProcessPassResolved", false}, {"returnNull", false}, {"returnEmptyString", false},
		{"returnObjects", false}, {"joinArrays", false}, {"returnedObjectHandler", false},
		{"parseMissingKeyHandler", false}, {"appendNamespaceToMissingKey", false}, {"appendNamespaceToCIMode", false},
	} {
		o.Set(kv[0].(string), kv[1])
	}
	o.Set("interpolation", defaultInterpolation())
	return o
}

func defaultInterpolation() *Object {
	io := NewObject()
	for _, kv := range [][2]any{
		{"escapeValue", true}, {"prefix", "{{"}, {"suffix", "}}"}, {"formatSeparator", ","}, {"unescapePrefix", "-"},
		{"nestingPrefix", "$t("}, {"nestingSuffix", ")"}, {"nestingOptionsSeparator", ","}, {"maxReplaces", 1000.0},
		{"skipOnVariables", true},
	} {
		io.Set(kv[0].(string), kv[1])
	}
	return io
}

func toOptions(v any) *Object {
	if o, ok := normalize(v).(*Object); ok && o != nil {
		return o
	}
	return NewObject()
}

// New makes an instance and initialises it with options (a map[string]any or
// an *Object; see i18next's documentation for the option names).
func New(options any) *I18next {
	i := &I18next{postProcessors: map[string]func(any, []string, *Object, *Translator) any{}, configuredLngs: map[string]bool{}}
	i.userOptions = transformOptions(spread(toOptions(options)))
	i.Options = withDefaults(i.userOptions)
	i.Init(options)
	return i
}

func transformOptions(o *Object) *Object {
	for _, k := range []string{"ns", "fallbackLng", "fallbackNS"} {
		if s, ok := get(o, k).(string); ok {
			o.Set(k, []any{s})
		}
	}
	switch s := get(o, "supportedLngs").(type) {
	case []any:
		if !containsString(s, "cimode") {
			o.Set("supportedLngs", append(append([]any(nil), s...), "cimode"))
		}
	case string:
		if s != "" && !strings.Contains(s, "cimode") {
			o.Set("supportedLngs", s+"cimode")
		}
	}
	return o
}

func withDefaults(options *Object) *Object {
	merged := spread(defaults(), options)
	merged.Set("interpolation", spread(defaultInterpolation(), get(options, "interpolation")))
	return merged
}

// Init sets (more) options and rebuilds the instance, as i18next.init does.
func (i *I18next) Init(options any) *I18next {
	opts := spread(toOptions(options))
	if ns := get(opts, "ns"); isNullish(get(opts, "defaultNS")) && truthy(ns) {
		if s, ok := ns.(string); ok {
			opts.Set("defaultNS", s)
		} else if list, ok := ns.([]any); ok && !containsString(list, "translation") {
			if len(list) > 0 {
				opts.Set("defaultNS", list[0])
			} else {
				opts.Set("defaultNS", Undefined)
			}
		}
	}
	transformOptions(opts)
	userOptions := spread(i.userOptions, opts)
	i.Options = withDefaults(spread(i.Options, opts))
	if !isUndefined(get(userOptions, "keySeparator")) {
		i.Options.Set("userDefinedKeySeparator", get(userOptions, "keySeparator"))
	}
	if !isUndefined(get(userOptions, "nsSeparator")) {
		i.Options.Set("userDefinedNsSeparator", get(userOptions, "nsSeparator"))
	}
	for _, code := range configuredCodes(userOptions) {
		i.configuredLngs[code] = true
	}
	i.userOptions = userOptions

	output, _ := get(i.Options, "logger").(LogFunc)
	if fn, ok := get(i.Options, "logger").(func(string, string)); ok {
		output = fn
	}
	i.Logger = newLogger(output, truthy(get(i.Options, "debug")))
	i.LanguageUtils = newLanguageUtils(i.Options, i.Logger)
	i.Store = newResourceStore(get(i.Options, "resources"), i.Options)
	i.Formatter = newFormatter(i.Logger, i.Options)
	i.PluralResolver = newPluralResolver(i.LanguageUtils, get(i.Options, "pluralSeparator"), i.Logger)
	i.Interpolator = newInterpolator(i.Options, i.Logger)
	i.Interpolator.format = i.Formatter.Format
	i.Translator = &Translator{
		options:        i.Options,
		store:          i.Store,
		languageUtils:  i.LanguageUtils,
		pluralResolver: i.PluralResolver,
		interpolator:   i.Interpolator,
		postProcessors: i.postProcessors,
		hasLoaded:      func(ns any) bool { return i.HasLoadedNamespace(ns) },
		logger:         i.Logger.create("translator"),
	}
	if !own(i.Options, "keySeparator") {
		i.Options.Set("keySeparator", ".")
	}
	i.Translator.On("*", func(args ...any) { i.Emit(args[0].(string), args[1:]...) })
	i.Store.On("*", func(args ...any) { i.Emit(args[0].(string), args[1:]...) })

	if truthy(get(i.Options, "fallbackLng")) && !truthy(get(i.Options, "lng")) {
		codes := seq(i.LanguageUtils.GetFallbackCodes(get(i.Options, "fallbackLng"), Undefined))
		if len(codes) > 0 && codes[0] != "dev" {
			i.Options.Set("lng", codes[0])
		}
	}
	if !truthy(get(i.Options, "lng")) {
		i.Logger.warn("init: no languageDetector is used and no lng is defined")
	}
	i.IsInitialized = true
	i.ChangeLanguage(get(i.Options, "lng"))
	i.Emit("initialized", i.Options)
	return i
}

func configuredCodes(opts *Object) []string {
	var codes []any
	for _, k := range []string{"supportedLngs", "preload"} {
		if v := get(opts, k); truthy(v) {
			codes = append(codes, toList(v)...)
		}
	}
	for _, k := range keysOf(get(opts, "resources")) {
		codes = append(codes, k)
	}
	switch fb := get(opts, "fallbackLng").(type) {
	case string, []any:
		codes = append(codes, toList(fb)...)
	case *Object:
		for _, k := range fb.Keys() {
			if k != "default" {
				codes = append(codes, k)
			}
			codes = append(codes, toList(get(fb, k))...)
		}
	}
	out := make([]string, len(codes))
	for j, c := range codes {
		out[j] = toJSString(c)
	}
	return out
}

// overloadOptions turns T's extra arguments into options, as i18next's
// overloadTranslationOptionHandler does: T(key, options), T(key,
// defaultValue), T(key, defaultValue, options).
func overloadOptions(args []any) *Object {
	if len(args) == 0 {
		return NewObject()
	}
	first := normalize(args[0])
	if first == nil {
		return NewObject()
	}
	if o, ok := first.(*Object); ok {
		return o
	}
	ret := NewObject()
	if s, ok := first.(string); ok {
		ret.Set("defaultValue", s)
	}
	var a2, a3 any = Undefined, Undefined
	if len(args) > 1 {
		a2 = normalize(args[1])
	}
	if len(args) > 2 {
		a3 = normalize(args[2])
	}
	if s, ok := a2.(string); ok {
		ret.Set("tDescription", s)
	}
	if isObject(a2) || isObject(a3) {
		extra := or(a3, a2)
		for _, k := range keysOf(extra) {
			ret.Set(k, get(extra, k))
		}
	}
	return ret
}

// T translates keys (a key, or a list of keys of which the first that
// exists is used). args is the options (a map[string]any or *Object with
// count, context, lng, ns, defaultValue, returnObjects, ... and the
// interpolation values), or a default value string, optionally followed by
// options.
//
// The result is usually a string; with returnObjects it can be an *Object
// or a []any, and with returnDetails a *Details. TS returns a string.
func (i *I18next) T(keys any, args ...any) any {
	return i.Translator.translate(normalize(keys), overloadOptions(args), nil)
}

// TS is T for a string result (makeString of what T returns).
func (i *I18next) TS(keys any, args ...any) string {
	return makeString(i.T(keys, args...))
}

// Exists reports whether a key has a translation.
func (i *I18next) Exists(key any, options any) bool {
	o := NewObject()
	if options != nil {
		o = toOptions(options)
	} else {
		o.Set("interpolation", NewObject())
	}
	return i.Translator.exists(normalize(key), o)
}

// ChangeLanguage switches the language (a code, or a list of codes of which
// the best supported one is used).
func (i *I18next) ChangeLanguage(lng any) *I18next {
	lng = normalize(lng)
	lngs := lng
	supported := get(i.Options, "supportedLngs")
	if truthy(lngs) && !truthy(supported) {
		lst := toList(lngs)
		var kept []any
		for _, c := range lst {
			if !i.refusedCode(c) {
				kept = append(kept, c)
			}
		}
		if len(kept) < len(lst) {
			if kept == nil {
				kept = []any{}
			}
			lngs = kept
		}
	}
	var first any = Undefined
	if s, ok := lngs.(string); ok {
		first = s
	} else if list, ok := lngs.([]any); ok && len(list) > 0 {
		first = list[0]
	}
	var l any
	if i.Store.hasLanguageSomeTranslations(first) {
		l = first
	} else if s, ok := lngs.(string); ok {
		l = i.LanguageUtils.GetBestMatchFromCodes([]any{s})
	} else {
		l = i.LanguageUtils.GetBestMatchFromCodes(lngs)
	}
	if truthy(supported) && i.refusedCode(l) {
		l = i.LanguageUtils.GetBestMatchFromCodes([]any{})
	}
	if truthy(l) {
		i.Language = l
		i.Languages = i.LanguageUtils.ToResolveHierarchy(l, Undefined)
		i.ResolvedLanguage = nil
		i.setResolvedLanguage(l)
		i.Translator.changeLanguage(l)
		i.Emit("languageChanged", l)
		i.Logger.logf("languageChanged", l)
	}
	return i
}

func (i *I18next) refusedCode(code any) bool {
	s, ok := code.(string)
	if !ok || isSafeLanguageCode(s) || i.configuredLngs[s] {
		return false
	}
	short := s
	if r := []rune(s); len(r) > 64 {
		short = string(r[:64])
	}
	i.Logger.once("lng:"+s, "warn", "refused the language code '"+short+"'")
	return true
}

func (i *I18next) setResolvedLanguage(l any) {
	if !truthy(l) || i.Languages == nil || l == "cimode" || l == "dev" {
		return
	}
	for _, x := range i.Languages {
		if x == "cimode" || x == "dev" {
			continue
		}
		if i.Store.hasLanguageSomeTranslations(x) {
			i.ResolvedLanguage = x
			break
		}
	}
	if !truthy(i.ResolvedLanguage) {
		for _, x := range i.Languages {
			if strictEqual(x, l) {
				return
			}
		}
		if i.Store.hasLanguageSomeTranslations(l) {
			i.ResolvedLanguage = l
			i.Languages = append([]any{l}, i.Languages...)
		}
	}
}

// FixedT is a translate function bound to a language, namespace and/or key
// prefix; see GetFixedT.
type FixedT struct {
	i         *I18next
	Lng       any
	Lngs      any
	NS        any
	KeyPrefix any
}

// GetFixedT returns a T bound to lng (a code or a list of codes), ns and
// keyPrefix; pass nil for any of them to leave it open.
func (i *I18next) GetFixedT(lng, ns, keyPrefix any) *FixedT {
	f := &FixedT{i: i, Lng: Undefined, Lngs: Undefined, NS: normalize(ns), KeyPrefix: normalize(keyPrefix)}
	if s, ok := lng.(string); ok {
		f.Lng = s
	} else {
		f.Lngs = normalize(lng)
	}
	return f
}

// T translates like I18next.T with the bound language, namespace and key prefix.
func (f *FixedT) T(key any, args ...any) any {
	var o *Object
	if len(args) > 0 {
		if obj, ok := normalize(args[0]).(*Object); ok {
			o = spread(obj)
		} else if args[0] == nil {
			o = NewObject()
		}
	}
	if o == nil {
		o = overloadOptions(args)
		o = spread(o)
	}
	o.Set("lng", or(get(o, "lng"), f.Lng))
	o.Set("lngs", or(get(o, "lngs"), f.Lngs))
	o.Set("ns", or(get(o, "ns"), f.NS))
	if get(o, "keyPrefix") != "" {
		o.Set("keyPrefix", or(get(o, "keyPrefix"), f.KeyPrefix))
	}
	keySeparator := toJSString(or(get(f.i.Options, "keySeparator"), "."))
	prefix := get(o, "keyPrefix")
	key = normalize(key)
	var resultKey any = key
	if list, ok := key.([]any); ok && truthy(prefix) {
		out := make([]any, len(list))
		for j, k := range list {
			out[j] = toJSString(prefix) + keySeparator + toJSString(k)
		}
		resultKey = out
	} else if truthy(prefix) {
		resultKey = toJSString(prefix) + keySeparator + toJSString(key)
	}
	return f.i.Translator.translate(resultKey, o, nil)
}

// TS is T for a string result.
func (f *FixedT) TS(key any, args ...any) string { return makeString(f.T(key, args...)) }

// --- resources ---

func silentOption(silent bool) *Object {
	o := NewObject()
	o.Set("silent", silent)
	return o
}

// AddResource sets one translation ("key" may be "a.b.c").
func (i *I18next) AddResource(lng, ns, key string, value any) *I18next {
	i.Store.AddResource(lng, ns, key, value, silentOption(false))
	return i
}

// AddResources sets several flat keys of a namespace.
func (i *I18next) AddResources(lng, ns string, resources any) *I18next {
	i.Store.AddResources(lng, ns, resources, silentOption(false))
	return i
}

// AddResourceBundle adds a namespace's translations; deep merges them into
// what is there, overwrite replaces existing values.
func (i *I18next) AddResourceBundle(lng, ns string, resources any, deep, overwrite bool) *I18next {
	i.Store.AddResourceBundle(lng, ns, resources, deep, overwrite, silentOption(false))
	return i
}

// RemoveResourceBundle drops a namespace of a language.
func (i *I18next) RemoveResourceBundle(lng, ns string) *I18next {
	i.Store.RemoveResourceBundle(lng, ns)
	return i
}

// GetResource returns the value at lng / ns / key, or Undefined.
func (i *I18next) GetResource(lng, ns, key string) any {
	return i.Store.GetResource(lng, ns, key, nil)
}

// HasResourceBundle reports whether lng has the namespace.
func (i *I18next) HasResourceBundle(lng, ns string) bool { return i.Store.HasResourceBundle(lng, ns) }

// GetResourceBundle returns a namespace of a language ("" for the default namespace).
func (i *I18next) GetResourceBundle(lng, ns string) any {
	var n any = ns
	if ns == "" {
		n = Undefined
	}
	return i.Store.GetResourceBundle(lng, n)
}

// GetDataByLanguage returns all namespaces of a language.
func (i *I18next) GetDataByLanguage(lng string) any { return i.Store.GetDataByLanguage(lng) }

// ReadDirectory reads translation files laid out as <dir>/<lng>/<ns>.json
// (pattern "{{lng}}/{{ns}}.json") into a resources Object. pattern can also
// be "{{lng}}.json" (one namespace, "translation") or "{{ns}}/{{lng}}.json".
func ReadDirectory(directory, pattern string) (*Object, error) {
	if pattern == "" {
		pattern = "{{lng}}/{{ns}}.json"
	}
	quoted := regexp.QuoteMeta(pattern)
	quoted = strings.ReplaceAll(quoted, regexp.QuoteMeta("{{lng}}"), `(?P<lng>[^/]+)`)
	quoted = strings.ReplaceAll(quoted, regexp.QuoteMeta("{{ns}}"), `(?P<ns>[^/]+)`)
	re := regexp.MustCompile(`\A` + quoted + `\z`)
	var files []string
	err := filepath.WalkDir(directory, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(directory, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	out := NewObject()
	for _, rel := range files {
		m := re.FindStringSubmatch(rel)
		if m == nil {
			continue
		}
		lng := m[re.SubexpIndex("lng")]
		ns := "translation"
		if idx := re.SubexpIndex("ns"); idx >= 0 && m[idx] != "" {
			ns = m[idx]
		}
		raw, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		data, err := ParseJSON(raw)
		if err != nil {
			return nil, err
		}
		lngObj, ok := get(out, lng).(*Object)
		if !ok {
			lngObj = NewObject()
			out.Set(lng, lngObj)
		}
		lngObj.Set(ns, data)
	}
	return out, nil
}

// LoadDirectory adds the bundles of ReadDirectory(directory, pattern).
func (i *I18next) LoadDirectory(directory, pattern string) error {
	res, err := ReadDirectory(directory, pattern)
	if err != nil {
		return err
	}
	for _, lng := range res.Keys() {
		nss := get(res, lng).(*Object)
		for _, ns := range nss.Keys() {
			i.AddResourceBundle(lng, ns, get(nss, ns), true, true)
		}
	}
	if !truthy(i.ResolvedLanguage) && truthy(i.Language) {
		i.ChangeLanguage(i.Language)
	}
	return nil
}

// LoadNamespaces adds namespaces to the ns option.
func (i *I18next) LoadNamespaces(ns ...string) *I18next {
	for _, n := range ns {
		i.Store.addNamespaces(n)
	}
	return i
}

// SetDefaultNamespace changes the default namespace.
func (i *I18next) SetDefaultNamespace(ns any) *I18next {
	i.Options.Set("defaultNS", normalize(ns))
	return i
}

// HasLoadedNamespace is true once the instance has a language (translations
// here are added directly, so they are always "loaded").
func (i *I18next) HasLoadedNamespace(ns any) bool {
	return i.IsInitialized && len(i.Languages) > 0
}

// Dir is "rtl" or "ltr" for a language (the current one when lng is "").
func (i *I18next) Dir(lng string) string {
	var l any = lng
	if lng == "" {
		l = i.ResolvedLanguage
		if !truthy(l) {
			if len(i.Languages) > 0 {
				l = i.Languages[0]
			} else {
				l = i.Language
			}
		}
	}
	s, ok := l.(string)
	if !ok || s == "" {
		return "ltr"
	}
	down := strings.ToLower(s)
	if strings.Index(down, "-latn") > 1 {
		return "ltr"
	}
	part := strings.ToLower(rstr(i.LanguageUtils.GetLanguagePartFromCode(s)))
	for _, r := range rtlLanguages {
		if r == part {
			return "rtl"
		}
	}
	if strings.Index(down, "-arab") > 1 {
		return "rtl"
	}
	return "ltr"
}

// AddFormatter registers a format for "{{value, name}}".
func (i *I18next) AddFormatter(name string, fn FormatFunc) *I18next {
	i.Formatter.Add(name, fn)
	return i
}

// AddCachedFormatter registers a format made by factory, cached per language and options.
func (i *I18next) AddCachedFormatter(name string, factory FormatFactory) *I18next {
	i.Formatter.AddCached(name, factory)
	return i
}

// AddPostProcessor registers a post-processor used with the postProcess option.
func (i *I18next) AddPostProcessor(name string, fn PostProcessor) *I18next {
	i.postProcessors[name] = fn
	return i
}

// CloneInstance makes a new instance with these options and the same
// translations ("forkResourceStore": true copies them instead of sharing them).
func (i *I18next) CloneInstance(options any) *I18next {
	opts := spread(toOptions(options))
	fork := truthy(get(opts, "forkResourceStore"))
	opts.Delete("forkResourceStore")
	base := spread(i.userOptions)
	base.Delete("resources")
	merged := spread(base, opts)
	merged.Set("resources", NewObject())
	c := New(merged)
	if fork {
		c.Store.Data = jsonCopy(i.Store.Data).(*Object)
	} else {
		c.Store = i.Store
		c.Translator.store = i.Store
	}
	for name, fn := range i.postProcessors {
		c.postProcessors[name] = fn
	}
	for name, fn := range i.Formatter.formats {
		c.Formatter.formats[name] = fn
	}
	lng := get(opts, "lng")
	if !truthy(lng) {
		lng = i.Language
	}
	c.ChangeLanguage(lng)
	return c
}
