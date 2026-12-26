// The same locales/<lng>/translation.json files a React or Vue app loads with
// i18next, read on the Go side (for example in an HTTP handler, an email job
// or a CLI).
//
//	go run ./examples/shared-locales
package main

import (
	"fmt"
	"log"
	"path/filepath"
	"runtime"

	"github.com/Abdulmoueed6Alvi/go-i18next"
)

func main() {
	_, file, _, _ := runtime.Caller(0)
	i18n := i18next.New(map[string]any{"lng": "en", "fallbackLng": "en"})
	if err := i18n.LoadDirectory(filepath.Join(filepath.Dir(file), "locales"), ""); err != nil {
		log.Fatal(err)
	}

	fmt.Println(i18n.TS("welcome", map[string]any{"name": "Ada"}))
	fmt.Println(i18n.TS("cart.items", map[string]any{"count": 0}))
	fmt.Println(i18n.TS("cart.items", map[string]any{"count": 3}))
	fmt.Println(i18n.TS("order.shipped", map[string]any{"id": 1042, "context": "express"}))
	fmt.Println(i18n.TS("footer"))

	// One translator per request keeps the language out of shared state.
	de := i18n.GetFixedT("de", nil, nil)
	fmt.Println(de.TS("welcome", map[string]any{"name": "Jonas"}))
	fmt.Println(de.TS("cart.items", map[string]any{"count": 1}))
	fmt.Println(de.TS("footer")) // falls back to English

	ur := i18n.GetFixedT("ur", nil, nil)
	fmt.Printf("%s (%s)\n", ur.TS("cart.items", map[string]any{"count": 2}), i18n.Dir("ur"))
}
