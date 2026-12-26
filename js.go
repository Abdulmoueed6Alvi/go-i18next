package i18next

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// undefinedType is the type of Undefined.
type undefinedType struct{}

func (undefinedType) String() string { return "undefined" }

// Undefined is JavaScript's undefined: a value that is missing, as opposed to
// nil (null). It shows up in Details and in data you read from the store.
var Undefined = undefinedType{}

func isUndefined(v any) bool {
	_, ok := v.(undefinedType)
	return ok
}

func isNullish(v any) bool { return v == nil || isUndefined(v) }

// Object is a JSON object that keeps its keys in order, as JavaScript does.
// Translations read with LoadDirectory or ParseJSON and t() results with
// returnObjects use it; maps you pass in are turned into Objects.
type Object struct {
	keys []string
	m    map[string]any
}

// NewObject returns an empty Object.
func NewObject() *Object { return &Object{m: map[string]any{}} }

// Get returns the value for key and whether it is there.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.m[key]
	return v, ok
}

// Set sets key to value, adding it at the end if it is new.
func (o *Object) Set(key string, value any) {
	if _, ok := o.m[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.m[key] = value
}

// Delete removes key.
func (o *Object) Delete(key string) {
	if _, ok := o.m[key]; !ok {
		return
	}
	delete(o.m, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			break
		}
	}
}

// Keys returns the keys in order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return append([]string(nil), o.keys...)
}

// Len returns the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Copy returns a shallow copy.
func (o *Object) Copy() *Object {
	c := &Object{keys: append([]string(nil), o.keys...), m: make(map[string]any, len(o.m))}
	for k, v := range o.m {
		c.m[k] = v
	}
	return c
}

// ToMap turns the Object, and Objects inside it, into plain maps and slices.
func (o *Object) ToMap() map[string]any {
	out := make(map[string]any, len(o.keys))
	for _, k := range o.keys {
		out[k] = Plain(o.m[k])
	}
	return out
}

// MarshalJSON writes the object with its keys in order.
func (o *Object) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		v := o.m[k]
		if isUndefined(v) {
			v = nil
		}
		vb, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// Plain turns Objects (and Objects inside slices) into map[string]any.
func Plain(v any) any {
	switch x := v.(type) {
	case *Object:
		return x.ToMap()
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = Plain(item)
		}
		return out
	}
	return v
}

// normalize turns Go data into the values this package works with: maps
// become Objects (keys sorted), slices []any, integers float64.
func normalize(v any) any {
	switch x := v.(type) {
	case nil, bool, string, float64, *Object, undefinedType:
		return v
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := NewObject()
		for _, k := range keys {
			o.Set(k, normalize(x[k]))
		}
		return o
	case map[string]string:
		m := make(map[string]any, len(x))
		for k, s := range x {
			m[k] = s
		}
		return normalize(m)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = normalize(item)
		}
		return out
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	case int:
		return float64(x)
	case int8:
		return float64(x)
	case int16:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case uint:
		return float64(x)
	case uint8:
		return float64(x)
	case uint16:
		return float64(x)
	case uint32:
		return float64(x)
	case uint64:
		return float64(x)
	case float32:
		return float64(x)
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return x.String()
		}
		return f
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map:
		if rv.Type().Key().Kind() == reflect.String {
			m := make(map[string]any, rv.Len())
			for _, k := range rv.MapKeys() {
				m[k.String()] = rv.MapIndex(k).Interface()
			}
			return normalize(m)
		}
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() != reflect.Uint8 || rv.Kind() == reflect.Array {
			out := make([]any, rv.Len())
			for i := range out {
				out[i] = normalize(rv.Index(i).Interface())
			}
			return out
		}
	}
	return v
}

func isObject(v any) bool {
	switch v.(type) {
	case *Object, []any:
		return true
	}
	return false
}

func isDict(v any) bool {
	_, ok := v.(*Object)
	return ok
}

func isList(v any) bool {
	_, ok := v.([]any)
	return ok
}

func isNumber(v any) bool {
	_, ok := v.(float64)
	return ok
}

func isString(v any) bool {
	_, ok := v.(string)
	return ok
}

func isFunc(v any) bool {
	return v != nil && reflect.ValueOf(v).Kind() == reflect.Func
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil, undefinedType:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return !(x == 0 || math.IsNaN(x))
	}
	return true
}

// pyTruthy is Python's truthiness (empty strings, lists and objects and zero
// are false), where the Python port this follows relied on it.
func pyTruthy(v any) bool {
	switch x := v.(type) {
	case []any:
		return len(x) > 0
	case *Object:
		return x.Len() > 0
	case float64:
		return x != 0
	}
	return truthy(v)
}

// present is Ruby-style truthiness: only nil, false and Undefined are false.
func present(v any) bool {
	return v != nil && v != false && !isUndefined(v)
}

func strictEqual(a, b any) bool {
	switch x := a.(type) {
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case nil:
		return b == nil
	case undefinedType:
		return isUndefined(b)
	case *Object:
		y, ok := b.(*Object)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		return ok && reflect.DeepEqual(x, y)
	}
	return false
}

var indexKey = regexp.MustCompile(`\A(?:0|[1-9][0-9]*)\z`)

// get is obj[key] for an Object or a slice; Undefined when absent.
func get(obj any, key string) any {
	switch x := obj.(type) {
	case *Object:
		if v, ok := x.Get(key); ok {
			return v
		}
	case []any:
		if key == "length" {
			return float64(len(x))
		}
		if indexKey.MatchString(key) {
			if i, err := strconv.Atoi(key); err == nil && i < len(x) {
				return x[i]
			}
		}
	}
	return Undefined
}

func own(obj any, key string) bool { return !isUndefined(get(obj, key)) }

// setValue is obj[key] = value. A slice may grow, so the (new) container is returned.
func setValue(obj any, key string, value any) any {
	switch x := obj.(type) {
	case *Object:
		x.Set(key, value)
		return x
	case []any:
		if indexKey.MatchString(key) {
			i, err := strconv.Atoi(key)
			if err != nil {
				return x
			}
			for len(x) <= i {
				x = append(x, Undefined)
			}
			x[i] = value
		}
		return x
	}
	return obj
}

func keysOf(obj any) []string {
	switch x := obj.(type) {
	case *Object:
		return x.Keys()
	case []any:
		out := make([]string, len(x))
		for i := range x {
			out[i] = strconv.Itoa(i)
		}
		return out
	}
	return nil
}

// makeString is String(value), with null and undefined as "".
func makeString(v any) string {
	if isNullish(v) {
		return ""
	}
	return toJSString(v)
}

func toJSString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return "null"
	case undefinedType:
		return "undefined"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return numberToString(x)
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			if !isNullish(item) {
				parts[i] = toJSString(item)
			}
		}
		return strings.Join(parts, ",")
	case *Object, *Details:
		return "[object Object]"
	case fmt.Stringer:
		return x.String()
	}
	n := normalize(v)
	if _, ok := n.(float64); ok {
		return toJSString(n)
	}
	if _, ok := n.([]any); ok {
		return toJSString(n)
	}
	return "[object Object]"
}

// rstr is text for building keys: nil and Undefined give "".
func rstr(v any) string {
	if isNullish(v) {
		return ""
	}
	return toJSString(v)
}

// shortestDigits returns the shortest round-trip digits of a positive float
// and the decimal point position (value = 0.digits * 10**point).
func shortestDigits(f float64) (string, int) {
	s := strconv.FormatFloat(f, 'e', -1, 64)
	mant, expText, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expText)
	digits := strings.TrimRight(strings.Replace(mant, ".", "", 1), "0")
	if digits == "" {
		return "0", 1
	}
	return digits, exp + 1
}

// numberToString is Number.prototype.toString().
func numberToString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	digits, point := shortestDigits(math.Abs(f))
	k := len(digits)
	var body string
	switch {
	case k <= point && point <= 21:
		body = digits + strings.Repeat("0", point-k)
	case 0 < point && point <= 21:
		body = digits[:point] + "." + digits[point:]
	case -6 < point && point <= 0:
		body = "0." + strings.Repeat("0", -point) + digits
	default:
		e := point - 1
		mantissa := digits
		if k > 1 {
			mantissa = digits[:1] + "." + digits[1:]
		}
		sign := "+"
		if e < 0 {
			sign = "-"
			e = -e
		}
		body = mantissa + "e" + sign + strconv.Itoa(e)
	}
	if f < 0 {
		return "-" + body
	}
	return body
}

const jsSpace = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

var (
	numberRe        = regexp.MustCompile(`\A[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?\z`)
	numberPrefixRe  = regexp.MustCompile(`\A[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)
	numberPrefix2Re = regexp.MustCompile(`\A[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)`)
)

// toNumber is Number(string); ok is false when the result would be NaN.
func toNumber(text string) (float64, bool) {
	s := strings.Trim(text, jsSpace)
	if s == "" {
		return 0, true
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1), true
	case "-Infinity":
		return math.Inf(-1), true
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			if n, err := strconv.ParseUint(s[2:], base, 64); err == nil {
				return float64(n), true
			}
			return 0, false
		}
	}
	if numberRe.MatchString(s) {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
				return f, true
			}
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// parseFloat is parseFloat(string); ok is false for NaN.
func parseFloat(text string) (float64, bool) {
	s := strings.TrimLeft(text, jsSpace)
	if strings.HasPrefix(s, "Infinity") || strings.HasPrefix(s, "+Infinity") {
		return math.Inf(1), true
	}
	if strings.HasPrefix(s, "-Infinity") {
		return math.Inf(-1), true
	}
	m := numberPrefixRe.FindString(s)
	if m == "" {
		m = numberPrefix2Re.FindString(s)
	}
	if m == "" {
		return 0, false
	}
	f, _ := strconv.ParseFloat(m, 64)
	return f, true
}

// toList is Ruby's Array(value) as the Ruby port used it.
func toList(v any) []any {
	switch x := v.(type) {
	case nil, undefinedType:
		return nil
	case []any:
		return x
	}
	return []any{v}
}

// seq iterates a value as the Python port did: a string gives its characters.
func seq(v any) []any {
	switch x := v.(type) {
	case string:
		out := make([]any, 0, len(x))
		for _, r := range x {
			out = append(out, string(r))
		}
		return out
	case []any:
		return x
	}
	return nil
}

func chars(s string) []string {
	out := make([]string, 0, utf8.RuneCountInString(s))
	for _, r := range s {
		out = append(out, string(r))
	}
	return out
}

func containsString(list []any, s string) bool {
	for _, item := range list {
		if x, ok := item.(string); ok && x == s {
			return true
		}
	}
	return false
}

// toJSON is JSON text for cache keys.
func toJSON(v any) string {
	b, err := json.Marshal(Plain(dropFuncs(v)))
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func dropFuncs(v any) any {
	switch x := v.(type) {
	case *Object:
		o := NewObject()
		for _, k := range x.keys {
			if !isFunc(x.m[k]) {
				o.Set(k, dropFuncs(x.m[k]))
			}
		}
		return o
	case undefinedType:
		return nil
	}
	if isFunc(v) {
		return nil
	}
	return v
}
