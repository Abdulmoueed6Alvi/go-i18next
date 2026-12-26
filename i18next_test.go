package i18next

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func newTest(t *testing.T, extra map[string]any) *I18next {
	t.Helper()
	opts := map[string]any{
		"lng":         "en",
		"fallbackLng": "en",
		"resources": map[string]any{
			"en": map[string]any{"translation": map[string]any{
				"hello": "Hello {{name}}!",
				"deep":  map[string]any{"inner": "Inner", "list": []any{"a", "b"}},
				"loop":  "$t(loop2)",
				"loop2": "$t(loop, {\"context\": \"x\"})",
			}},
			"de": map[string]any{"translation": map[string]any{"hello": "Hallo {{name}}!"}},
		},
	}
	for k, v := range extra {
		opts[k] = v
	}
	return New(opts)
}

func TestBasics(t *testing.T) {
	i := newTest(t, nil)
	if got := i.T("hello", map[string]any{"name": "Ada"}); got != "Hello Ada!" {
		t.Errorf("T: %v", got)
	}
	if got := i.T("missing.key"); got != "missing.key" {
		t.Errorf("missing key: %v", got)
	}
	if got := i.T("missing", "Default {{x}}", map[string]any{"x": 1}); got != "Default 1" {
		t.Errorf("default value: %v", got)
	}
	if got := i.T([]any{"nope", "hello"}, map[string]any{"name": "Bo"}); got != "Hello Bo!" {
		t.Errorf("key list: %v", got)
	}
	if !i.Exists("deep.inner", nil) || i.Exists("deep.nope", nil) {
		t.Error("Exists")
	}
}

func TestReturnObjectsAndDetails(t *testing.T) {
	i := newTest(t, nil)
	obj, ok := i.T("deep", map[string]any{"returnObjects": true}).(*Object)
	if !ok {
		t.Fatalf("returnObjects: %T", obj)
	}
	b, _ := json.Marshal(obj)
	if string(b) != `{"inner":"Inner","list":["a","b"]}` {
		t.Errorf("returnObjects: %s", b)
	}
	d, ok := i.T("hello", map[string]any{"name": "Ada", "returnDetails": true}).(*Details)
	if !ok || d.Res != "Hello Ada!" || d.UsedLng != "en" || d.UsedNS != "translation" {
		t.Errorf("details: %+v", d)
	}
	b, _ = json.Marshal(d)
	if !strings.Contains(string(b), `"usedParams":{"name":"Ada"}`) {
		t.Errorf("details JSON: %s", b)
	}
}

func TestChangeLanguageAndEvents(t *testing.T) {
	i := newTest(t, nil)
	var changed []any
	i.On("languageChanged", func(args ...any) { changed = append(changed, args[0]) })
	i.ChangeLanguage("de-AT")
	if i.Language != "de-AT" || i.ResolvedLanguage != "de" {
		t.Errorf("language %v, resolved %v", i.Language, i.ResolvedLanguage)
	}
	if got := i.TS("hello", map[string]any{"name": "Jo"}); got != "Hallo Jo!" {
		t.Errorf("after change: %s", got)
	}
	if len(changed) != 1 || changed[0] != "de-AT" {
		t.Errorf("events: %v", changed)
	}
	var once int
	i.Once("added", func(args ...any) { once++ })
	i.AddResource("de", "translation", "bye", "Tschüss")
	i.AddResource("de", "translation", "bye2", "Tschüss")
	if once != 1 || i.TS("bye") != "Tschüss" {
		t.Errorf("once %d, bye %s", once, i.TS("bye"))
	}
}

func TestBundlesAndClone(t *testing.T) {
	i := newTest(t, nil)
	i.AddResourceBundle("en", "common", map[string]any{"ok": "OK", "nested": map[string]any{"a": "A"}}, true, true)
	if got := i.TS("common:nested.a"); got != "A" {
		t.Errorf("namespace: %s", got)
	}
	shared := i.CloneInstance(map[string]any{"lng": "de"})
	i.AddResource("de", "translation", "late", "Spät")
	if shared.TS("late") != "Spät" || shared.Language != "de" || i.Language != "en" {
		t.Errorf("clone shares the store: %s %v %v", shared.TS("late"), shared.Language, i.Language)
	}
	forked := i.CloneInstance(map[string]any{"forkResourceStore": true})
	i.AddResource("en", "translation", "later", "Later")
	if forked.TS("later") != "later" {
		t.Errorf("forked store should not see new keys")
	}
	i.RemoveResourceBundle("en", "common")
	if i.HasResourceBundle("en", "common") {
		t.Error("bundle not removed")
	}
}

func TestLoadDirectory(t *testing.T) {
	i := New(map[string]any{"lng": "ur", "fallbackLng": "en"})
	if err := i.LoadDirectory("examples/shared-locales/locales", ""); err != nil {
		t.Fatal(err)
	}
	if got := i.TS("cart.items", map[string]any{"count": 1}); got != "آپ کی ٹوکری میں 1 چیز ہے" {
		t.Errorf("ur: %s", got)
	}
	if got := i.TS("footer"); got != "Thanks for shopping with Example Store" {
		t.Errorf("fallback: %s", got)
	}
	if i.Dir("") != "rtl" || i.Dir("en") != "ltr" {
		t.Error("Dir")
	}
	if _, err := ReadDirectory("does-not-exist", ""); err == nil {
		t.Error("missing directory should fail")
	}
}

func TestNestingLoopPanics(t *testing.T) {
	i := newTest(t, nil)
	defer func() {
		var ne *NestingError
		r := recover()
		err, _ := r.(error)
		if !errors.As(err, &ne) {
			t.Errorf("want a *NestingError panic, got %v", r)
		}
	}()
	i.T("loop", map[string]any{"context": "x"})
}

func TestGoValuesAreAccepted(t *testing.T) {
	i := New(map[string]any{
		"lng": "en",
		"resources": map[string]map[string]map[string]string{
			"en": {"translation": {"n": "{{count}} of {{total}}", "list": "{{items}}"}},
		},
	})
	if got := i.TS("n", map[string]any{"count": int64(3), "total": uint8(7)}); got != "3 of 7" {
		t.Errorf("ints: %s", got)
	}
	if got := i.TS("list", map[string]any{"items": []string{"a", "b"}}); got != "a,b" {
		t.Errorf("slice: %s", got)
	}
	if got := i.TS("n", map[string]any{"count": 1.5, "total": 2}); got != "1.5 of 2" {
		t.Errorf("float: %s", got)
	}
}

func TestPostProcessorAndHandlers(t *testing.T) {
	var missing []string
	i := newTest(t, map[string]any{
		"saveMissing": true,
		"missingKeyHandler": MissingKeyHandler(func(lngs []any, ns any, key string, fb any, update bool, o *Object) {
			missing = append(missing, key)
		}),
	})
	i.AddPostProcessor("shout", func(v any, keys []string, o *Object, tr *Translator) any {
		return strings.ToUpper(makeString(v)) + "!"
	})
	if got := i.TS("hello", map[string]any{"name": "x", "postProcess": "shout"}); got != "HELLO X!!" {
		t.Errorf("post-processor: %s", got)
	}
	i.T("nope")
	if len(missing) != 1 || missing[0] != "nope" {
		t.Errorf("missing keys: %v", missing)
	}
}
