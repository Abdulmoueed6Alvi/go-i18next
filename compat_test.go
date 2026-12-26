package i18next

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// These tests run the same scenarios through i18next 27.2.15 (in Node) and
// through this package and expect the same answer for every call. They are
// skipped without node and `npm install` in testdata/js, unless
// I18NEXT_REQUIRE_JS=1. I18NEXT_SEEDS picks the random seeds ("1,2,3" by
// default; ranges like "1-50" work), I18NEXT_CASES the cases per seed (300).

const jsDir = "testdata/js"

func nodeOrSkip(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	_, statErr := os.Stat(filepath.Join(jsDir, "node_modules", "i18next"))
	if err != nil || statErr != nil {
		if os.Getenv("I18NEXT_REQUIRE_JS") == "1" {
			t.Fatal("node and testdata/js/node_modules are needed: cd testdata/js && npm install")
		}
		t.Skip("needs node and `npm install` in testdata/js")
	}
	return node
}

func runNode(t *testing.T, script string, args ...string) []byte {
	t.Helper()
	node := nodeOrSkip(t)
	cmd := exec.Command(node, append([]string{filepath.Join(jsDir, script)}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v\n%s", script, err, stderr.String())
	}
	return out
}

func TestHandWrittenScenarios(t *testing.T) {
	calls := compareCases(t, runNode(t, "compat.mjs", "testdata/scenarios.json"))
	if calls < 200 {
		t.Fatalf("only %d calls", calls)
	}
}

func TestRandomScenarios(t *testing.T) {
	count := os.Getenv("I18NEXT_CASES")
	if count == "" {
		count = "300"
	}
	seeds := os.Getenv("I18NEXT_SEEDS")
	if seeds == "" {
		seeds = "1,2,3"
	}
	for _, part := range strings.Split(seeds, ",") {
		lo, hi, found := strings.Cut(strings.TrimSpace(part), "-")
		if !found {
			hi = lo
		}
		a, _ := strconv.Atoi(lo)
		b, _ := strconv.Atoi(hi)
		for seed := a; seed <= b; seed++ {
			calls := compareCases(t, runNode(t, "compat.mjs", "--random", strconv.Itoa(seed), count))
			if calls < 1000 {
				t.Fatalf("seed %d: only %d calls", seed, calls)
			}
		}
	}
}

// compareCases runs the cases that compat.mjs printed and compares every result.
func compareCases(t *testing.T, out []byte) int {
	t.Helper()
	parsed, err := ParseJSON(out)
	if err != nil {
		t.Fatal(err)
	}
	var plain []any
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.UseNumber()
	if err := dec.Decode(&plain); err != nil {
		t.Fatal(err)
	}
	calls, bad := 0, 0
	for ci, c := range parsed.([]any) {
		mine := runCase(c.(*Object))
		want := plain[ci].(map[string]any)["results"].([]any)
		for i, w := range want {
			calls++
			var got any
			if i < len(mine) {
				got = mine[i]
			}
			if !same(w, got, false) {
				bad++
				if bad <= 5 {
					init := spread(get(c, "init"))
					init.Delete("resources")
					callJSON, _ := json.Marshal(Plain(get(get(c, "calls"), itoa(i))))
					wantJSON, _ := json.Marshal(w)
					gotJSON, _ := json.Marshal(got)
					t.Errorf("%v: %s\ninit: %s\ni18next: %s\ngo:      %s", get(c, "name"), callJSON, toJSON(init), wantJSON, gotJSON)
				}
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d calls differ from i18next", bad, calls)
	}
	t.Logf("%d calls compared", calls)
	return calls
}

var ignoredOptKeys = []string{"interpolationkey", "lng", "lngs", "ns", "count", "context", "replace", "defaultValue",
	"formatParams", "interpolation", "returnObjects", "joinArrays", "keyPrefix", "nsSeparator", "keySeparator", "ordinal"}

func buildCompat(init *Object, log *[]any) *I18next {
	opts := spread(init)
	if get(opts, "missingKeyHandler") == "$record" {
		opts.Set("missingKeyHandler", MissingKeyHandler(func(lngs []any, ns any, key string, fallback any, update bool, _ *Object) {
			l := make([]any, len(lngs))
			for i, x := range lngs {
				l[i] = x
				if isUndefined(x) {
					l[i] = nil
				}
			}
			if isUndefined(fallback) {
				fallback = nil
			}
			*log = append(*log, []any{l, ns, key, fallback, update})
		}))
	}
	if get(opts, "parseMissingKeyHandler") == "$parse" {
		opts.Set("parseMissingKeyHandler", ParseMissingKeyHandler(func(key string, dv any, _ *Object) any {
			return "PARSED:" + key + ":" + toJSString(dv)
		}))
	}
	if get(opts, "missingInterpolationHandler") == "$mih" {
		opts.Set("missingInterpolationHandler", MissingInterpolationHandler(func(_ string, m []string, _ *Object) any {
			return "MISSING(" + m[1] + ")"
		}))
	}
	if get(opts, "returnedObjectHandler") == "$roh" {
		opts.Set("returnedObjectHandler", ReturnedObjectHandler(func(key any, value any, _ *Object) any {
			return "OBJECT:" + toJSString(key) + ":" + strconv.Itoa(len(keysOf(value)))
		}))
	}
	if io, ok := get(opts, "interpolation").(*Object); ok && get(io, "escape") == "$upper" {
		io = spread(io)
		io.Set("escape", EscapeFunc(func(v any) any { return strings.ToUpper(toJSString(v)) }))
		opts.Set("interpolation", io)
	}
	inst := New(opts)
	inst.AddPostProcessor("reverse", func(v any, _ []string, _ *Object, _ *Translator) any {
		s, ok := v.(string)
		if !ok {
			return v
		}
		r := []rune(s)
		for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
			r[i], r[j] = r[j], r[i]
		}
		return string(r)
	})
	inst.AddPostProcessor("bracket", func(v any, _ []string, _ *Object, _ *Translator) any { return "[" + toJSString(v) + "]" })
	inst.AddFormatter("uppercase", func(v, _ any, _ *Object) any { return strings.ToUpper(toJSString(v)) })
	inst.AddFormatter("wrap", func(v, _ any, o *Object) any {
		return toJSString(nullish(get(o, "left"), "(")) + toJSString(v) + toJSString(nullish(get(o, "right"), ")"))
	})
	inst.AddFormatter("lng", func(v, l any, _ *Object) any { return toJSString(v) + "@" + toJSString(l) })
	inst.AddFormatter("fixed", func(v, _ any, o *Object) any {
		digits := nullish(get(o, "digits"), 2.0)
		return toFixed(jsNumber(v), int(jsNumber(digits)))
	})
	inst.AddFormatter("opt", func(v, _ any, o *Object) any {
		var keys []string
		for _, k := range o.Keys() {
			x := get(o, k)
			skip := x == nil || isObject(x)
			for _, ig := range ignoredOptKeys {
				if k == ig {
					skip = true
				}
			}
			if !skip {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = "[" + jsJSON(k) + "," + jsJSON(get(o, k)) + "]"
		}
		return toJSString(v) + "|[" + strings.Join(parts, ",") + "]"
	})
	return inst
}

func jsNumber(v any) float64 {
	switch x := v.(type) {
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
	}
	return math.NaN()
}

// toFixed is Number.prototype.toFixed.
func toFixed(x float64, digits int) string {
	if math.IsNaN(x) {
		return "NaN"
	}
	if math.Abs(x) >= 1e21 || math.IsInf(x, 0) {
		return numberToString(x)
	}
	sign := ""
	if x < 0 {
		sign = "-"
		x = -x
	}
	exact := new(big.Float).SetFloat64(x).Text('f', 1100)
	intPart, frac, _ := strings.Cut(exact, ".")
	frac += strings.Repeat("0", digits+1)
	kept := intPart + frac[:digits]
	n, _ := new(big.Int).SetString(kept, 10)
	if frac[digits] >= '5' {
		n.Add(n, big.NewInt(1))
	}
	s := n.String()
	if len(s) <= digits {
		s = strings.Repeat("0", digits-len(s)+1) + s
	}
	if digits > 0 {
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if sign == "-" && strings.Trim(s, "0.") == "" {
		return "-" + s
	}
	return sign + s
}

// jsJSON is JSON.stringify for the scalar values the opt formatter prints.
func jsJSON(v any) string {
	switch x := v.(type) {
	case nil, undefinedType:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "null"
		}
		return numberToString(x)
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range toJSString(v) {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func runCase(c *Object) []any {
	var log []any
	inst := buildCompat(get(c, "init").(*Object), &log)
	var results []any
	for _, call := range get(c, "calls").([]any) {
		results = append(results, runCall(inst, &log, call.([]any)))
	}
	return results
}

func argAt(args []any, i int) any {
	if i < len(args) {
		return args[i]
	}
	return Undefined
}

func runCall(inst *I18next, log *[]any, call []any) (result any) {
	defer func() {
		if r := recover(); r != nil {
			if os.Getenv("COMPAT_DEBUG") != "" {
				fmt.Fprintln(os.Stderr, r)
			}
			result = map[string]any{"$error": true}
		}
	}()
	method := call[0].(string)
	args := call[1:]
	str := func(v any) string {
		s, ok := v.(string)
		if !ok {
			panic("not a string")
		}
		return s
	}
	var r any
	switch method {
	case "t":
		r = inst.T(argAt(args, 0), args[1:]...)
	case "exists":
		var o any
		if len(args) > 1 {
			o = args[1]
		}
		r = inst.Exists(argAt(args, 0), o)
	case "changeLanguage":
		inst.ChangeLanguage(argAt(args, 0))
		r = nil
	case "fixedT":
		fa := args[0].([]any)
		f := inst.GetFixedT(argAt(fa, 0), argAt(fa, 1), argAt(fa, 2))
		r = f.T(argAt(args, 1), args[2:]...)
	case "dir":
		l, _ := argAt(args, 0).(string)
		r = inst.Dir(l)
	case "state":
		o := NewObject()
		o.Set("language", nullish(inst.Language, nil))
		var langs any
		if inst.Languages != nil {
			langs = inst.Languages
		}
		o.Set("languages", langs)
		o.Set("resolvedLanguage", nullish(inst.ResolvedLanguage, nil))
		r = o
	case "missing":
		r = *log
		if r == nil {
			r = []any{}
		}
		*log = nil
	case "getResource":
		opts, _ := argAt(args, 3).(*Object)
		r = inst.Store.GetResource(argAt(args, 0), argAt(args, 1), argAt(args, 2), opts)
	case "addResourceBundle":
		inst.Store.AddResourceBundle(str(argAt(args, 0)), str(argAt(args, 1)), argAt(args, 2),
			truthy(argAt(args, 3)), truthy(argAt(args, 4)), silentOption(false))
		r = nil
	case "addResource":
		opts, _ := argAt(args, 4).(*Object)
		if opts == nil {
			opts = silentOption(false)
		}
		inst.Store.AddResource(str(argAt(args, 0)), str(argAt(args, 1)), str(argAt(args, 2)), argAt(args, 3), opts)
		r = nil
	case "store":
		r = inst.Store.Data
	default:
		panic("unknown call " + method)
	}
	return clean(r)
}

// clean turns a result into plain JSON values, as compat.mjs does.
func clean(v any) any {
	switch x := v.(type) {
	case undefinedType:
		return map[string]any{"$undefined": true}
	case *Details:
		return map[string]any{"res": clean(x.Res), "usedKey": clean(x.UsedKey), "exactUsedKey": clean(x.ExactUsedKey),
			"usedLng": clean(x.UsedLng), "usedNS": clean(x.UsedNS), "usedParams": clean(x.UsedParams)}
	case *Object:
		out := map[string]any{}
		for _, k := range x.Keys() {
			out[k] = clean(get(x, k))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = clean(item)
		}
		return out
	}
	if isFunc(v) {
		return map[string]any{"$undefined": true}
	}
	return v
}

func isUndefMarker(v any) bool {
	if v == nil {
		return true
	}
	m, ok := v.(map[string]any)
	return ok && len(m) == 1 && m["$undefined"] == true
}

// same compares like JSON (2 == 2.0); inside objects undefined and null match.
func same(a, b any, nested bool) bool {
	if nested && isUndefMarker(a) && isUndefMarker(b) {
		return true
	}
	if n, ok := a.(json.Number); ok {
		f, _ := n.Float64()
		a = f
	}
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !same(v, w, true) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !same(x[i], y[i], true) {
				return false
			}
		}
		return true
	case float64:
		y, ok := b.(float64)
		return ok && (x == y || math.IsNaN(x) && math.IsNaN(y))
	}
	return a == b
}
