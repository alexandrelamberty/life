// Command i18n helps translate the apps (decision 0097, docs/translating.md):
//
//	go run ./app/locales/i18n new <code> <name>   start a language from English
//	go run ./app/locales/i18n missing <code>      what is left to translate
//	go run ./app/locales/i18n fmt                 sort and indent the files
//
// It works on app/locales/*.json from the repository root.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const dir = "app/locales"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "new":
		if len(os.Args) != 4 {
			usage()
		}
		err = newLanguage(os.Args[2], os.Args[3])
	case "missing":
		if len(os.Args) != 3 {
			usage()
		}
		err = missing(os.Args[2])
	case "fmt":
		err = format()
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "i18n:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: i18n new <code> <name> | missing <code> | fmt")
	os.Exit(2)
}

var codeRe = regexp.MustCompile(`^[a-z]{2,3}$`)

func read(code string) (map[string]any, error) {
	b, err := os.ReadFile(filepath.Join(dir, code+".json"))
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s.json: %w", code, err)
	}
	return m, nil
}

func write(code string, m map[string]any) error {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, code+".json"), out.Bytes(), 0o644)
}

// newLanguage copies English into <code>.json, named name.
func newLanguage(code, name string) error {
	if !codeRe.MatchString(code) {
		return fmt.Errorf("%q: give an ISO 639 code, such as de or pt", code)
	}
	if _, err := os.Stat(filepath.Join(dir, code+".json")); err == nil {
		return fmt.Errorf("%s.json exists", code)
	}
	en, err := read("en")
	if err != nil {
		return err
	}
	en["language.name"] = name
	if err := write(code, en); err != nil {
		return err
	}
	fmt.Printf("%s/%s.json: %d texts in English to translate; then add the file to src/lib/i18n.svelte.ts\n", dir, code, len(en)-1)
	return nil
}

// missing lists the keys code lacks, then those still as in English.
func missing(code string) error {
	en, err := read("en")
	if err != nil {
		return err
	}
	tr, err := read(code)
	if err != nil {
		return err
	}
	var absent, same []string
	for k, v := range en {
		tv, ok := tr[k]
		switch {
		case !ok:
			absent = append(absent, k)
		case k != "language.name" && fmt.Sprint(tv) == fmt.Sprint(v):
			same = append(same, k)
		}
	}
	slices.Sort(absent)
	slices.Sort(same)
	for _, k := range absent {
		fmt.Printf("missing  %s\n", k)
	}
	for _, k := range same {
		fmt.Printf("english  %s: %v\n", k, en[k])
	}
	fmt.Printf("%d of %d texts missing, %d as in English (some may be right as they are)\n", len(absent), len(en), len(same))
	return nil
}

// format rewrites every file sorted by key, with two-space indents.
func format() error {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return err
	}
	for _, f := range files {
		code := filepath.Base(f[:len(f)-len(".json")])
		m, err := read(code)
		if err != nil {
			return err
		}
		if err := write(code, m); err != nil {
			return err
		}
	}
	return nil
}
