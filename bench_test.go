package i18next

import "testing"

func BenchmarkT(b *testing.B) {
	i := New(map[string]any{"lng": "de", "fallbackLng": "en", "resources": map[string]any{
		"de": map[string]any{"translation": map[string]any{"hello": "Hallo {{name}}!", "n_one": "{{count}} Datei", "n_other": "{{count}} Dateien"}},
	}})
	opts := map[string]any{"name": "Ada"}
	b.Run("interpolation", func(b *testing.B) {
		for n := 0; n < b.N; n++ {
			i.T("hello", opts)
		}
	})
	plural := map[string]any{"count": 5}
	b.Run("plural", func(b *testing.B) {
		for n := 0; n < b.N; n++ {
			i.T("n", plural)
		}
	})
}
