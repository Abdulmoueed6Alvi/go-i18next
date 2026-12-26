package i18next_test

import (
	"fmt"
	"log"
	"strings"

	"github.com/Abdulmoueed6Alvi/go-i18next"
)

func Example() {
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
	// Output:
	// Hallo Ada!
	// Du hast 1 Nachricht
	// Du hast 5 Nachrichten
	// Sign up
	// Hello &lt;b&gt;Ada&lt;/b&gt;!
}

func Example_pluralsAndContext() {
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
	// Output:
	// 1 файл
	// 3 файла
	// 5 файлов
	// 21 файл
	// A girlfriend
	// 22nd place
}

func Example_nestingAndFormats() {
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
	// Output:
	// Thanks for shopping with Example Store
	// ADA, your order is ready
}

func ExampleSelectPlural() {
	cat, _ := i18next.SelectPlural("ar", 11, "cardinal")
	fmt.Println(cat)
	cats, _ := i18next.PluralCategories("pl", "cardinal")
	fmt.Println(cats)
	// Output:
	// many
	// [one few many other]
}

func ExampleI18next_LoadDirectory() {
	i18n := i18next.New(map[string]any{"lng": "de", "fallbackLng": "en"})
	// examples/shared-locales/locales/<lng>/<ns>.json, the layout of public/locales in a web app
	if err := i18n.LoadDirectory("examples/shared-locales/locales", ""); err != nil {
		log.Fatal(err)
	}
	fmt.Println(i18n.TS("cart.items", map[string]any{"count": 2}))
	// Output:
	// 2 Artikel im Warenkorb
}
