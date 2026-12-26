package i18next

import (
	"encoding/json"
	"strings"
)

// Details is what T returns with the returnDetails option.
type Details struct {
	Res          any
	UsedKey      any
	ExactUsedKey any
	UsedLng      any
	UsedNS       any
	// UsedParams is the interpolation values that were used: the replace
	// object itself when that is all there is, as in i18next.
	UsedParams any
}

// MarshalJSON writes the fields under i18next's names.
func (d *Details) MarshalJSON() ([]byte, error) {
	o := NewObject()
	o.Set("res", d.Res)
	o.Set("usedKey", d.UsedKey)
	o.Set("exactUsedKey", d.ExactUsedKey)
	o.Set("usedLng", d.UsedLng)
	o.Set("usedNS", d.UsedNS)
	o.Set("usedParams", d.UsedParams)
	return json.Marshal(dropFuncs(o))
}

// hasKey is Object.prototype.hasOwnProperty: true also for a key set to Undefined.
func hasKey(obj any, key string) bool {
	if o, ok := obj.(*Object); ok && o != nil {
		_, found := o.m[key]
		return found
	}
	return !isUndefined(get(obj, key))
}

// orDefault is JavaScript's "a !== undefined ? a : b".
func orDefault(a, b any) any {
	if isUndefined(a) {
		return b
	}
	return a
}

// nullish is JavaScript's "a ?? b".
func nullish(a, b any) any {
	if isNullish(a) {
		return b
	}
	return a
}

// or is JavaScript's "a || b".
func or(values ...any) any {
	for _, v := range values[:len(values)-1] {
		if truthy(v) {
			return v
		}
	}
	return values[len(values)-1]
}

// spread is {...a, ...b, ...}: a new Object with the keys of each object in turn.
func spread(parts ...any) *Object {
	out := NewObject()
	for _, p := range parts {
		switch x := p.(type) {
		case *Object:
			if x == nil {
				continue
			}
			for _, k := range x.keys {
				out.Set(k, x.m[k])
			}
		case []any:
			for i, v := range x {
				out.Set(itoa(i), v)
			}
		}
	}
	return out
}

// jsTrim is String.prototype.trim().
func jsTrim(s string) string { return strings.Trim(s, jsSpace) }
