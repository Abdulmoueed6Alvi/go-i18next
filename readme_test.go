package i18next

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The Go code in README.md is the body of the examples in example_test.go,
// which go test runs and checks; this keeps the two the same.
func TestReadmeCodeIsTested(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	examples, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(string(readme), -1)
	if len(blocks) < 4 {
		t.Fatalf("found %d Go blocks", len(blocks))
	}
	for _, b := range blocks {
		lines := strings.Split(strings.TrimRight(b[1], "\n"), "\n")
		for i, l := range lines {
			if l != "" {
				lines[i] = "\t" + l
			}
		}
		if !strings.Contains(string(examples), strings.Join(lines, "\n")) {
			t.Errorf("this README block is not in example_test.go:\n%s", b[1])
		}
	}
}
