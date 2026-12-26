package i18next

import (
	"math"
	"strings"
)

// ResourceStore holds the translations: Data[lng][ns] is a nested Object of
// strings. It emits "added" and "removed".
type ResourceStore struct {
	EventEmitter
	Data    *Object
	options *Object
}

func newResourceStore(data any, options *Object) *ResourceStore {
	d, ok := data.(*Object)
	if !ok || d == nil {
		d = NewObject()
	}
	s := &ResourceStore{Data: d, options: options}
	if !own(options, "keySeparator") {
		options.Set("keySeparator", ".")
	}
	if !own(options, "ignoreJSONStructure") {
		options.Set("ignoreJSONStructure", true)
	}
	return s
}

func (s *ResourceStore) namespaces() []any {
	list, _ := get(s.options, "ns").([]any)
	return list
}

func (s *ResourceStore) addNamespaces(ns string) {
	list := s.namespaces()
	if !containsString(list, ns) {
		s.options.Set("ns", append(append([]any(nil), list...), ns))
	}
}

func (s *ResourceStore) removeNamespaces(ns string) {
	list := s.namespaces()
	for i, x := range list {
		if x == ns {
			s.options.Set("ns", append(append([]any(nil), list[:i]...), list[i+1:]...))
			return
		}
	}
}

// GetResource returns the value at lng / ns / key (Undefined when there is none).
// key may be a string ("a.b") or a list of path parts; options may set
// keySeparator and ignoreJSONStructure.
func (s *ResourceStore) GetResource(lng, ns, key any, options *Object) any {
	keySeparator := orDefault(get(options, "keySeparator"), get(s.options, "keySeparator"))
	ignoreJSON := orDefault(get(options, "ignoreJSONStructure"), get(s.options, "ignoreJSONStructure"))
	path := []string{toJSString(lng), toJSString(ns)}
	if truthy(key) {
		switch k := key.(type) {
		case []any:
			for _, p := range k {
				path = append(path, toJSString(p))
			}
		case string:
			if truthy(keySeparator) {
				path = append(path, strings.Split(k, toJSString(keySeparator))...)
			} else {
				path = append(path, k)
			}
		default:
			path = append(path, toJSString(k))
		}
	}
	result := getPath(s.Data, path)
	k, keyIsString := key.(string)
	if !isNullish(result) || !truthy(ignoreJSON) || !keyIsString {
		return result
	}
	return deepFind(get(get(s.Data, toJSString(lng)), toJSString(ns)), k, keySeparator)
}

// AddResource sets one value; options may set keySeparator and silent.
func (s *ResourceStore) AddResource(lng, ns, key string, value any, options *Object) {
	keySeparator := orDefault(get(options, "keySeparator"), get(s.options, "keySeparator"))
	path := []string{lng, ns}
	if key != "" {
		if truthy(keySeparator) {
			path = append(path, strings.Split(key, toJSString(keySeparator))...)
		} else {
			path = append(path, key)
		}
	}
	s.addNamespaces(ns)
	setPath(s.Data, path, normalize(value))
	if !truthy(get(options, "silent")) {
		s.Emit("added", lng, ns, key, value)
	}
}

// AddResources sets several flat keys.
func (s *ResourceStore) AddResources(lng, ns string, resources any, options *Object) {
	res := normalize(resources)
	for _, k := range keysOf(res) {
		if k == "__proto__" || k == "constructor" {
			continue
		}
		silent := NewObject()
		silent.Set("silent", true)
		s.AddResource(lng, ns, k, get(res, k), silent)
	}
	if !truthy(get(options, "silent")) {
		s.Emit("added", lng, ns, res)
	}
}

// AddResourceBundle adds a namespace's translations: merged into what is
// there with deep, replacing values with overwrite.
func (s *ResourceStore) AddResourceBundle(lng, ns string, resources any, deep, overwrite bool, options *Object) {
	path := []string{lng, ns}
	s.addNamespaces(ns)
	pack := getPath(s.Data, path)
	if !truthy(pack) || !isObject(pack) {
		pack = NewObject()
	}
	res := normalize(resources)
	if !truthy(get(options, "skipCopy")) {
		res = jsonCopy(res)
	}
	if deep {
		pack = deepExtend(pack, res, overwrite)
	} else {
		pack = spread(pack, res)
	}
	setPath(s.Data, path, pack)
	if !truthy(get(options, "silent")) {
		s.Emit("added", lng, ns, res)
	}
}

// RemoveResourceBundle drops a namespace of a language.
func (s *ResourceStore) RemoveResourceBundle(lng, ns string) {
	if s.HasResourceBundle(lng, ns) {
		if o, ok := get(s.Data, lng).(*Object); ok {
			o.Delete(ns)
		}
	}
	s.removeNamespaces(ns)
	s.Emit("removed", lng, ns)
}

// HasResourceBundle reports whether lng has the namespace.
func (s *ResourceStore) HasResourceBundle(lng, ns string) bool {
	return !isUndefined(s.GetResource(lng, ns, Undefined, nil))
}

// GetResourceBundle returns a namespace of a language (the default namespace when ns is "").
func (s *ResourceStore) GetResourceBundle(lng string, ns any) any {
	if !truthy(ns) {
		ns = get(s.options, "defaultNS")
	}
	return s.GetResource(lng, ns, Undefined, nil)
}

// GetDataByLanguage returns all namespaces of a language.
func (s *ResourceStore) GetDataByLanguage(lng any) any {
	return get(s.Data, rstr(lng))
}

func (s *ResourceStore) hasLanguageSomeTranslations(lng any) bool {
	if !truthy(lng) {
		return false
	}
	data := s.GetDataByLanguage(lng)
	if !truthy(data) {
		return false
	}
	for _, k := range keysOf(data) {
		switch b := get(data, k).(type) {
		case *Object:
			if b.Len() > 0 {
				return true
			}
		case []any:
			if len(b) > 0 {
				return true
			}
		case string:
			if b != "" {
				return true
			}
		}
	}
	return false
}

// jsonCopy is JSON.parse(JSON.stringify(v)).
func jsonCopy(v any) any {
	switch x := v.(type) {
	case *Object:
		o := NewObject()
		for _, k := range x.keys {
			item := x.m[k]
			if isUndefined(item) || isFunc(item) {
				continue
			}
			o.Set(k, jsonCopy(item))
		}
		return o
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			if isUndefined(item) || isFunc(item) {
				out[i] = nil
			} else {
				out[i] = jsonCopy(item)
			}
		}
		return out
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
	case undefinedType:
		return nil
	}
	if isFunc(v) {
		return nil
	}
	return v
}
