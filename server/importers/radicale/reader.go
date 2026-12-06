// Package radicale imports a Radicale file-system storage into lifed
// (section 15): one folder per collection with a .Radicale.props JSON file,
// one .ics or .vcf file per object. Objects are stored byte for byte (D2);
// invalid ones are reported and copied to a rejects folder, never dropped.
package radicale

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Radicale's property prefixes (radicale/xmlutils.py NAMESPACES).
var namespaces = map[string]string{
	"C":        "urn:ietf:params:xml:ns:caldav",
	"CR":       "urn:ietf:params:xml:ns:carddav",
	"CS":       "http://calendarserver.org/ns/",
	"D":        "DAV:",
	"ICAL":     "http://apple.com/ns/ical/",
	"ME":       "http://me.com/_namespace/",
	"RADICALE": "http://radicale.org/ns/",
}

// Folder is one collection folder of a Radicale user.
type Folder struct {
	Name  string            // folder name: the slug
	Path  string            // absolute path
	Tag   string            // VCALENDAR, VADDRESSBOOK, or "" (not a collection)
	Props map[string]string // .Radicale.props without "tag"
	Files []string          // object file names, sorted
	// Skipped lists what the importer leaves out, with the reason.
	Skipped []string
}

// propsFile, cacheDir and lock files are Radicale's own.
const propsFile = ".Radicale.props"

// ReadUser reads <collection-root>/<user>: one Folder per sub-folder. Files
// directly in the user folder and nested folders are reported as skipped
// on the returned list.
func ReadUser(dir string) (folders []*Folder, skipped []string, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasPrefix(name, ".Radicale"):
			continue
		case !e.IsDir():
			skipped = append(skipped, fmt.Sprintf("%s: a file outside any collection", name))
			continue
		}
		f, err := readFolder(filepath.Join(dir, name))
		if err != nil {
			return nil, nil, err
		}
		folders = append(folders, f)
	}
	sort.Slice(folders, func(i, j int) bool { return folders[i].Name < folders[j].Name })
	return folders, skipped, nil
}

func readFolder(path string) (*Folder, error) {
	f := &Folder{Name: filepath.Base(path), Path: path, Props: map[string]string{}}
	data, err := os.ReadFile(filepath.Join(path, propsFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Join(path, propsFile), err)
		}
		for k, v := range raw {
			s, ok := v.(string)
			if !ok {
				b, _ := json.Marshal(v)
				s = string(b)
			}
			if k == "tag" {
				f.Tag = s
				continue
			}
			f.Props[k] = s
		}
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case name == propsFile || strings.HasPrefix(name, ".Radicale"):
			// .Radicale.cache, .Radicale.lock, .Radicale.tmp-*: Radicale's own.
		case strings.HasPrefix(name, "."):
			f.Skipped = append(f.Skipped, fmt.Sprintf("%s: hidden file", name))
		case e.IsDir():
			f.Skipped = append(f.Skipped, fmt.Sprintf("%s/: nested collection (not supported)", name))
		default:
			f.Files = append(f.Files, name)
		}
	}
	sort.Strings(f.Files)
	return f, nil
}

// propKey turns a Radicale property key such as "ICAL:calendar-color" into
// the "{namespace}name" form of collections.props. An unknown prefix keeps
// the key as it is.
func propKey(k string) (key string, ok bool) {
	prefix, local, found := strings.Cut(k, ":")
	ns, known := namespaces[prefix]
	if !found || !known || local == "" {
		return k, false
	}
	return "{" + ns + "}" + local, true
}
