package i18next

import (
	"regexp"
	"strconv"
	"strings"
)

var entityReplacer = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

const maxJoinedSegments = 100

func cleanKey(key string) string {
	if strings.Contains(key, "###") {
		return strings.ReplaceAll(key, "###", ".")
	}
	return key
}

// container is a place that holds a value and can write a new one back (so
// a slice that grows is put back into its parent).
type container struct {
	value any
	put   func(any)
}

// lastOfPath returns the object that holds the last part of the path and
// that part, or ok=false when the path runs into a leaf. With create, empty
// objects are added on the way, as i18next does.
func lastOfPath(root *container, path []string, create bool) (*container, string, bool) {
	cur := root
	for index := 0; index < len(path)-1; index++ {
		if !isObject(cur.value) {
			return nil, "", false
		}
		k := cleanKey(path[index])
		if create && !truthy(get(cur.value, k)) {
			if o, ok := cur.value.(*Object); ok {
				o.Set(k, NewObject())
			}
		}
		value := get(cur.value, k)
		if isUndefined(value) {
			cur = &container{value: NewObject(), put: func(any) {}}
			continue
		}
		parent := cur
		cur = &container{value: value, put: func(v any) {
			parent.value = setValue(parent.value, k, v)
			parent.put(parent.value)
		}}
	}
	if !isObject(cur.value) || len(path) == 0 {
		return nil, "", false
	}
	return cur, cleanKey(path[len(path)-1]), true
}

func setPath(obj *Object, path []string, newValue any) {
	root := &container{value: obj, put: func(any) {}}
	target, key, ok := lastOfPath(root, path, true)
	_, isArr := func() (any, bool) {
		if !ok {
			return nil, false
		}
		v, b := target.value.([]any)
		return v, b
	}()
	if (ok && !(isArr && key == "length")) || len(path) == 1 {
		if ok {
			put(target, key, newValue)
		}
		return
	}
	lastKey := path[len(path)-1]
	prefix := path[:len(path)-1]
	lastObj, lastK, found := lastOfPath(root, prefix, true)
	for !found && len(prefix) > 0 {
		lastKey = prefix[len(prefix)-1] + "." + lastKey
		prefix = prefix[:len(prefix)-1]
		lastObj, lastK, found = lastOfPath(root, prefix, true)
		if found && isObject(lastObj.value) && !isUndefined(get(lastObj.value, lastK+"."+lastKey)) {
			found = false
		}
	}
	if found {
		put(lastObj, lastK+"."+lastKey, newValue)
	}
}

func put(c *container, key string, value any) {
	before := c.value
	c.value = setValue(c.value, key, value)
	if l, ok := c.value.([]any); ok {
		if b, ok := before.([]any); !ok || len(b) != len(l) || (len(l) > 0 && &b[0] != &l[0]) {
			c.put(c.value)
		}
	}
}

func splitPath(path any) []string {
	switch p := path.(type) {
	case string:
		return strings.Split(p, ".")
	case []string:
		return p
	}
	return nil
}

func getPath(obj any, path []string) any {
	n := len(path)
	if n == 0 {
		return Undefined
	}
	cur := obj
	for index := 0; index < n-1; index++ {
		if !isObject(cur) {
			return Undefined
		}
		v := get(cur, cleanKey(path[index]))
		if isUndefined(v) {
			cur = NewObject()
		} else {
			cur = v
		}
	}
	if !isObject(cur) {
		return Undefined
	}
	return get(cur, cleanKey(path[n-1]))
}

func getPathWithDefaults(data, defaultData any, key string) any {
	path := strings.Split(key, ".")
	if v := getPath(data, path); !isUndefined(v) {
		return v
	}
	return getPath(defaultData, path)
}

func isLeaf(v any) bool { return !isObject(v) }

// deepExtend copies source into target; the (possibly grown) target is returned.
func deepExtend(target any, source any, overwrite bool) any {
	for _, prop := range keysOf(source) {
		if prop == "__proto__" || prop == "constructor" {
			continue
		}
		sourceValue := get(source, prop)
		if own(target, prop) {
			targetValue := get(target, prop)
			if isLeaf(targetValue) || isLeaf(sourceValue) {
				if overwrite {
					target = setValue(target, prop, sourceValue)
				}
			} else {
				target = setValue(target, prop, deepExtend(targetValue, sourceValue, overwrite))
			}
		} else {
			target = setValue(target, prop, sourceValue)
		}
	}
	return target
}

var regexSpecial = regexp.MustCompile(`[\-\[\]/{}()*+?.\\^$|]`)

func regexEscape(text string) string {
	return regexSpecial.ReplaceAllStringFunc(text, func(s string) string { return `\` + s })
}

// escapeHTML is i18next's default escape for interpolated values.
func escapeHTML(v any) any {
	if s, ok := v.(string); ok {
		return entityReplacer.Replace(s)
	}
	return v
}

var looksLikePathChars = []string{" ", ",", "?", "!", ";"}

func looksLikeObjectPath(key string, nsSeparator, keySeparator any) bool {
	nsSep, _ := nsSeparator.(string)
	keySep, _ := keySeparator.(string)
	var possible []string
	for _, c := range looksLikePathChars {
		if !strings.Contains(nsSep, c) && !strings.Contains(keySep, c) {
			possible = append(possible, c)
		}
	}
	if len(possible) == 0 {
		return true
	}
	has := func(s string) bool {
		for _, c := range possible {
			if strings.Contains(s, c) {
				return true
			}
		}
		return false
	}
	matched := !has(key)
	if !matched {
		ki := 0
		if keySep != "" {
			ki = strings.Index(key, keySep)
		}
		if ki > 0 && !has(key[:ki]) {
			matched = true
		}
	}
	return matched
}

func deepFind(obj any, path string, keySeparator any) any {
	if !truthy(obj) {
		return Undefined
	}
	direct := get(obj, path)
	if truthy(direct) {
		return direct
	}
	sep, ok := keySeparator.(string)
	if !ok || sep == "" {
		return get(obj, path)
	}
	tokens := strings.Split(path, sep)
	count := len(tokens)
	if count > maxJoinedSegments {
		return get(obj, path)
	}
	current := obj
	i := 0
	for i < count {
		if !isObject(current) {
			return Undefined
		}
		var next any = Undefined
		nextPath := ""
		j := i
		for j < count {
			if j != i {
				nextPath += sep
			}
			nextPath += tokens[j]
			next = get(current, nextPath)
			if !isUndefined(next) {
				switch next.(type) {
				case string, float64, bool:
					if j < count-1 {
						j++
						continue
					}
				}
				i += j - i + 1
				break
			}
			j++
		}
		current = next
		if j >= count && isUndefined(next) {
			break
		}
	}
	return current
}

func cleanedCode(code any) any {
	if s, ok := code.(string); ok {
		return strings.ReplaceAll(s, "_", "-")
	}
	return code
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func hasUnclosedParen(text string) bool {
	depth := 0
	quoted := false
	var prev byte
	n := len(text)
	for i := 0; i < n; i++ {
		c := text[i]
		if quoted {
			if c == '\'' {
				j := i + 1
				for j < n && isSpaceByte(text[j]) {
					j++
				}
				if j < n && (text[j] == ')' || text[j] == ';') {
					quoted = false
					prev = c
				}
			}
		} else if c == '\'' && (prev == '(' || prev == ':' || prev == ';') {
			quoted = true
		} else {
			if c == '(' {
				depth++
			} else if c == ')' && depth > 0 {
				depth--
			}
			if !isSpaceByte(c) {
				prev = c
			}
		}
	}
	return depth > 0
}

func splitFormats(text, separator string) []string {
	raw := strings.Split(text, separator)
	var formats []string
	for i := 0; i < len(raw); i++ {
		f := raw[i]
		for hasUnclosedParen(f) && i+1 < len(raw) {
			i++
			f = f + separator + raw[i]
		}
		formats = append(formats, f)
	}
	return formats
}

var safeLanguageCode = regexp.MustCompile(`\A[A-Za-z0-9_@.-]{1,128}\z`)

func isSafeLanguageCode(code any) bool {
	s, ok := code.(string)
	return ok && safeLanguageCode.MatchString(s) && !strings.Contains(s, "..") &&
		s != "__proto__" && s != "constructor" && s != "prototype"
}

func itoa(i int) string { return strconv.Itoa(i) }
