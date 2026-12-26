# go-i18next

A Go port of [i18next](https://www.i18next.com), the JavaScript translation library. It reads the same
JSON translation files your React, Vue or Node app uses and gives the same answers as i18next 27.2.15:
keys and namespaces, fallback languages, CLDR plurals (`_one`, `_few`, `_ordinal_two`, ...), context,
`{{interpolation}}`, `$t()` nesting, formats and post-processors.

Earlier Go ports of i18next cover `{{variables}}`, but not CLDR plural rules, context or nesting. [go-i18n](https://github.com/nicksnyder/go-i18n) is a good library, but it has
its own file format. This package is for teams that already keep their translations in i18next's format
and want the Go side of the app (an API, an email job, a CLI) to read them the same way.

Every behaviour is checked against i18next itself: the tests run hand-written and random scenarios
through i18next in Node and through this package and compare every answer (about 380,000 calls), and
the plural rules are checked against `Intl.PluralRules` for every CLDR locale.

## Install

```sh
go get github.com/Abdulmoueed6Alvi/go-i18next
```

Go 1.21 or newer. No dependencies outside the standard library.

## Quick start

```go
i18n := i18next.New(map[string]any{
	"lng":         "de",
	"fallbackLng": "en",
	"resources": map[string]any{
		"en": map[string]any{"translation": map[string]any{
			"hello":       "Hello {{name}}!",
			"inbox_one":   "You have {{count}} message",
			"inbox_other": "You have {{count}} messages",
			"signup":      "Sign up",
		}},
		"de": map[string]any{"translation": map[string]any{
			"hello":       "Hallo {{name}}!",
			"inbox_one":   "Du hast {{count}} Nachricht",
			"inbox_other": "Du hast {{count}} Nachrichten",
		}},
	},
})

fmt.Println(i18n.TS("hello", map[string]any{"name": "Ada"}))
fmt.Println(i18n.TS("inbox", map[string]any{"count": 1}))
fmt.Println(i18n.TS("inbox", map[string]any{"count": 5}))
fmt.Println(i18n.TS("signup")) // not in German: falls back to English
fmt.Println(i18n.TS("hello", map[string]any{"name": "<b>Ada</b>", "lng": "en"}))
```

```text
Hallo Ada!
Du hast 1 Nachricht
Du hast 5 Nachrichten
Sign up
Hello &lt;b&gt;Ada&lt;/b&gt;!
```

`T` returns `any`, because i18next can return objects and arrays (`returnObjects`) and details
(`returnDetails`). `TS` returns a string. Options are a `map[string]any` (or an `*i18next.Object`), with the
same names as in i18next's documentation. Go numbers of any type work as values and counts.

## Plurals, context and fixed translators

```go
i18n := i18next.New(map[string]any{
	"lng": "ru",
	"resources": map[string]any{
		"ru": map[string]any{"translation": map[string]any{
			"file_one":  "{{count}} файл",
			"file_few":  "{{count}} файла",
			"file_many": "{{count}} файлов",
		}},
		"en": map[string]any{"translation": map[string]any{
			"friend_male":         "A boyfriend",
			"friend_female":       "A girlfriend",
			"place_ordinal_one":   "{{count}}st place",
			"place_ordinal_two":   "{{count}}nd place",
			"place_ordinal_few":   "{{count}}rd place",
			"place_ordinal_other": "{{count}}th place",
		}},
	},
})

for _, n := range []int{1, 3, 5, 21} {
	fmt.Println(i18n.TS("file", map[string]any{"count": n}))
}
en := i18n.GetFixedT("en", nil, nil)
fmt.Println(en.TS("friend", map[string]any{"context": "female"}))
fmt.Println(en.TS("place", map[string]any{"count": 22, "ordinal": true}))
```

```text
1 файл
3 файла
5 файлов
21 файл
A girlfriend
22nd place
```

`GetFixedT(lng, ns, keyPrefix)` binds a language, a namespace and a key prefix, so a request handler can keep
its own language without changing the shared instance.

## Nesting and formats

```go
i18n := i18next.New(map[string]any{
	"lng": "en",
	"resources": map[string]any{
		"en": map[string]any{"translation": map[string]any{
			"brand":   "Example Store",
			"footer":  "Thanks for shopping with $t(brand)",
			"shouted": "{{name, uppercase}}, your order is ready",
		}},
	},
})
// i18next's built-in formats use JavaScript's Intl API: register your own.
i18n.AddFormatter("uppercase", func(value, lng any, options *i18next.Object) any {
	return strings.ToUpper(fmt.Sprint(value))
})

fmt.Println(i18n.TS("footer"))
fmt.Println(i18n.TS("shouted", map[string]any{"name": "Ada"}))
```

```text
Thanks for shopping with Example Store
ADA, your order is ready
```

i18next's built-in formats (`number`, `currency`, `datetime`, `relativetime`, `list`) use JavaScript's
`Intl` API, which Go does not have. Register the formats you use with `AddFormatter`, or with
`AddCachedFormatter` when making the formatter is costly.

## Loading translation files

```go
i18n := i18next.New(map[string]any{"lng": "de", "fallbackLng": "en"})
// examples/shared-locales/locales/<lng>/<ns>.json, the layout of public/locales in a web app
if err := i18n.LoadDirectory("examples/shared-locales/locales", ""); err != nil {
	log.Fatal(err)
}
fmt.Println(i18n.TS("cart.items", map[string]any{"count": 2}))
```

The pattern can also be `"{{lng}}.json"` (one namespace) or `"{{ns}}/{{lng}}.json"`.
`ReadDirectory` returns the resources without making an instance. See
[examples/shared-locales](examples/shared-locales/main.go) for a full program (`go run ./examples/shared-locales`).

## Plural rules on their own

`SelectPlural("ar", 11, "cardinal")` returns `"many"`, `PluralCategories("pl", "cardinal")` returns
`[one few many other]`, and `NewPluralRules` gives a reusable rule set. The rules are CLDR 48, picked the way
Node's `Intl.PluralRules` picks them, including its locale fallbacks. `Canonicalize` is
`Intl.getCanonicalLocales`.

## What is supported

- `T`, `Exists`, `ChangeLanguage`, `GetFixedT`, `Dir`, `CloneInstance` (shared or forked store), events
  (`On`, `Off`, `Once`: `languageChanged`, `added`, `removed`, `missingKey`, `initialized`).
- Resources: `AddResource`, `AddResources`, `AddResourceBundle` (deep merge, overwrite), `RemoveResourceBundle`,
  `GetResource`, `HasResourceBundle`, `GetResourceBundle`, `LoadDirectory`.
- Options: `lng`, `fallbackLng` (string, list, per-language object or `func(code any) any`), `supportedLngs`,
  `nonExplicitSupportedLngs`, `load`, `lowerCaseLng`, `cleanCode`, `ns`, `defaultNS`, `fallbackNS`,
  `keySeparator`, `nsSeparator`, `pluralSeparator`, `contextSeparator`, `returnNull`, `returnEmptyString`,
  `returnObjects`, `returnDetails`, `joinArrays`, `postProcess`, `saveMissing` with `missingKeyHandler`,
  `parseMissingKeyHandler`, `missingInterpolationHandler`, `returnedObjectHandler`,
  `appendNamespaceToMissingKey`, cimode, and the `interpolation` options (`escapeValue`, `escape`, `prefix`,
  `suffix`, `unescapePrefix`, `nestingPrefix`, `nestingSuffix`, `skipOnVariables`, `defaultVariables`,
  `alwaysFormat`, `maxReplaces`).
- Function options take Go functions; the types are `FallbackFunc`, `MissingKeyHandler`,
  `ParseMissingKeyHandler`, `MissingInterpolationHandler`, `ReturnedObjectHandler`, `EscapeFunc`, `FormatFunc`
  and `PostProcessor`.

## Differences from i18next

- There are no backends, language detectors or `i18nFormat` plugins: add translations with the resource
  methods or `LoadDirectory`. Everything is synchronous.
- Selector functions as keys (`t($ => $.a.b)`) are not supported; use string keys.
- `Dir` uses i18next's list of right-to-left languages, not ICU's text direction data.
- `Canonicalize` applies the common language and region aliases; a few dozen rare composite aliases
  (about 1.5% of the tags in the test) are not applied.
- `$t()` nesting deeper than 100 levels panics with a `*NestingError` (i18next runs out of stack).
- An instance is not safe for several goroutines while you change it. `T` keeps small caches, so give each
  goroutine its own instance (`CloneInstance` shares the translations) or guard it with a mutex.

## Tests

```sh
go test ./...
```

The compatibility tests need Node 22 and i18next: `cd testdata/js && npm install`. Without them those tests
are skipped (set `I18NEXT_REQUIRE_JS=1` to make them fail instead). `I18NEXT_SEEDS=1-50` runs more random
scenarios. `node testdata/js/generate_plural_data.mjs` regenerates `data/plurals.json` from CLDR.

## License

MIT. This project is a port of i18next (MIT, Copyright (c) 2011-present i18next) and is not affiliated with
or endorsed by the i18next project. `data/plurals.json` holds CLDR data under the Unicode License v3; see
[NOTICE](NOTICE).
