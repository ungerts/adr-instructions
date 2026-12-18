package cli

// Golden tests against testdata/corpus: small, self-written ADR collections
// that reproduce the structure of real repositories (MADR 2.x and 4.x mixed,
// site-generator frontmatter, index and template files). They guard the
// robustness fixes derived from running the tool on such repositories.
// Regenerate the expected files with: go test ./internal/cli -run Corpus -update

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "update golden files")

// corpusVariants are the configurations every corpus is checked with.
var corpusVariants = []struct {
	name, config string
	args         []string
}{
	{name: "default"},
	{name: "include-subsections", config: "sections:\n  decisionOutcomeSubsections: include\n"},
	{name: "planning-view", config: "views:\n  planning:\n    includeSections: [context, consideredOptions, prosAndCons]\n", args: []string{"--view", "planning"}},
}

func TestCorpus(t *testing.T) {
	corpora, err := filepath.Glob(filepath.Join("..", "..", "testdata", "corpus", "*"))
	if err != nil || len(corpora) == 0 {
		t.Fatalf("no corpora: %v", err)
	}
	for _, corpus := range corpora {
		for _, v := range corpusVariants {
			t.Run(filepath.Base(corpus)+"/"+v.name, func(t *testing.T) {
				root := copyCorpus(t, corpus)
				if v.config != "" {
					writeFile(t, filepath.Join(root, ".adr-instructions.yaml"), v.config)
				}
				validate := run(t, nil, append([]string{"validate", "--root", root}, v.args...)...)
				assertCode(t, validate, 0)
				md := run(t, nil, append([]string{"generate", "--root", root, "--output", "-"}, v.args...)...)
				assertCode(t, md, 0)
				js := run(t, nil, append([]string{"generate", "--root", root, "--output", "-", "--format", "json"}, v.args...)...)
				assertCode(t, js, 0)

				expected := filepath.Join(corpus, "expected", v.name)
				golden(t, filepath.Join(expected, "validate.txt"), validate.stderr)
				golden(t, filepath.Join(expected, "generate.md"), md.stdout)
				golden(t, filepath.Join(expected, "generate.json"), js.stdout)
			})
		}
	}
}

// copyCorpus copies the docs directory of a corpus into a temporary root.
func copyCorpus(t *testing.T, corpus string) string {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(corpus, "docs")
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(corpus, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		writeFile(t, filepath.Join(root, rel), strings.ReplaceAll(string(data), "\r\n", "\n"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func golden(t *testing.T, path, got string) {
	t.Helper()
	got = strings.ReplaceAll(got, "\r\n", "\n")
	if *update {
		writeFile(t, path, got)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs:\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}
