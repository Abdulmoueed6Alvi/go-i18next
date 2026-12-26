# Changelog

All notable changes to this project are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/).

## [0.1.0] - not released yet

First release, following i18next 27.2.15.

### Added

- `New` with `T` / `TS`, `Exists`, `ChangeLanguage`, `GetFixedT` (language, namespace, key prefix), `Dir`,
  `CloneInstance`, resource methods and events (`On`, `Off`, `Once`).
- Keys, nested objects, flat keys, namespaces (`ns:key`, `ns`, `fallbackNS`), natural-language keys, custom key
  and namespace separators.
- Plurals with the CLDR 48 rules that Node's `Intl.PluralRules` uses (cardinal and ordinal, `_zero` for 0),
  context, plural context, default values per plural form. `SelectPlural`, `PluralCategories`, `NewPluralRules`
  and `Canonicalize` can be used on their own.
- Interpolation (`{{var}}`, `{{- unescaped}}`, nested data, default variables, custom prefix and suffix,
  `skipOnVariables`), formats with your own formatters, `$t()` nesting with options and formats, post-processors.
- Fallback languages (string, list, per-language object, function), `load`, `supportedLngs`, `lowerCaseLng`,
  cimode, `returnObjects`, `joinArrays`, `returnDetails`, missing-key handlers and `saveMissing`.
- `LoadDirectory` / `ReadDirectory` for `locales/<lng>/<ns>.json`, and `ParseJSON`, which keeps key order.
- Tests that run hand-written and random scenarios through i18next in Node and through this package and compare
  every answer, and that check the plural rules against `Intl.PluralRules` for every CLDR locale.
