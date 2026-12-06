package blobs

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func tempFiles(t *testing.T, s *Store) []string {
	t.Helper()
	es, err := os.ReadDir(filepath.Join(s.Dir(), tmpDir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestPutAndOpen(t *testing.T) {
	s := New(t.TempDir(), 0)
	data := []byte("hello attachment")
	sum, size, err := s.Put(bytes.NewReader(data), "")
	if err != nil {
		t.Fatal(err)
	}
	if sum != Sum(data) || size != int64(len(data)) {
		t.Fatalf("Put = %s, %d; want %s, %d", sum, size, Sum(data), len(data))
	}
	want := filepath.Join(s.Dir(), sum[:2], sum[2:4], sum)
	if s.Path(sum) != want {
		t.Fatalf("Path = %s, want %s", s.Path(sum), want)
	}
	f, err := s.Open(sum)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	f.Close()
	if !bytes.Equal(got, data) {
		t.Fatalf("read %q", got)
	}
	if ok, err := s.Has(sum); !ok || err != nil {
		t.Fatalf("Has = %v, %v", ok, err)
	}
	if err := s.Verify(sum); err != nil {
		t.Fatal(err)
	}
	if n := tempFiles(t, s); len(n) != 0 {
		t.Fatalf("temporary files left: %v", n)
	}
}

func TestPutFailures(t *testing.T) {
	data := []byte("0123456789")
	cases := []struct {
		name  string
		limit int64
		want  string
		check func(error) bool
	}{
		{"over the limit", 9, "", func(err error) bool { return errors.Is(err, ErrTooLarge) }},
		{"wrong digest", 0, Sum([]byte("other")), func(err error) bool {
			var m *MismatchError
			return errors.As(err, &m) && m.Got == Sum(data)
		}},
		{"malformed digest", 0, "ABC", func(err error) bool { return err != nil }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New(t.TempDir(), c.limit)
			_, _, err := s.Put(bytes.NewReader(data), c.want)
			if !c.check(err) {
				t.Fatalf("Put error = %v", err)
			}
			if ok, _ := s.Has(Sum(data)); ok {
				t.Fatal("a failed Put stored the file")
			}
			if n := tempFiles(t, s); len(n) != 0 {
				t.Fatalf("temporary files left: %v", n)
			}
		})
	}
}

func TestPutAtLimit(t *testing.T) {
	s := New(t.TempDir(), 10)
	if _, _, err := s.Put(strings.NewReader("0123456789"), ""); err != nil {
		t.Fatalf("exactly the limit: %v", err)
	}
}

// failingReader breaks off after some bytes, like a dropped upload.
type failingReader struct{ n int }

func (r *failingReader) Read(p []byte) (int, error) {
	if r.n <= 0 {
		return 0, errors.New("connection reset")
	}
	n := min(len(p), r.n)
	for i := range n {
		p[i] = 'x'
	}
	r.n -= n
	return n, nil
}

func TestPutInterruptedLeavesNothing(t *testing.T) {
	s := New(t.TempDir(), 0)
	if _, _, err := s.Put(&failingReader{n: 1000}, ""); err == nil {
		t.Fatal("want an error")
	}
	if n := tempFiles(t, s); len(n) != 0 {
		t.Fatalf("temporary files left: %v", n)
	}
	var count int
	s.Walk(func(Info) error { count++; return nil })
	if count != 0 {
		t.Fatalf("%d files stored", count)
	}
}

func TestConcurrentPutsOfSameBytes(t *testing.T) {
	s := New(t.TempDir(), 0)
	data := bytes.Repeat([]byte("abc"), 100000)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			_, _, err := s.Put(bytes.NewReader(data), Sum(data))
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Verify(Sum(data)); err != nil {
		t.Fatal(err)
	}
}

func TestOpenMissingAndRemove(t *testing.T) {
	s := New(t.TempDir(), 0)
	sum := Sum([]byte("x"))
	if _, err := s.Open(sum); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open = %v, want ErrNotFound", err)
	}
	if err := s.Verify(sum); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Verify = %v, want ErrNotFound", err)
	}
	if err := s.Remove(sum); err != nil {
		t.Fatalf("Remove of a missing file: %v", err)
	}
	s.Put(strings.NewReader("x"), "")
	if err := s.Remove(sum); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Has(sum); ok {
		t.Fatal("still there after Remove")
	}
}

func TestVerifyDetectsChangedBytes(t *testing.T) {
	s := New(t.TempDir(), 0)
	sum, _, _ := s.Put(strings.NewReader("original"), "")
	if err := os.WriteFile(s.Path(sum), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	var m *MismatchError
	if err := s.Verify(sum); !errors.As(err, &m) {
		t.Fatalf("Verify = %v, want a mismatch", err)
	}
}

func TestWalk(t *testing.T) {
	s := New(t.TempDir(), 0)
	var want []string
	for _, b := range []string{"a", "b", "c"} {
		sum, _, err := s.Put(strings.NewReader(b), "")
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, sum)
	}
	// Strays the walk must skip: a temporary file, a misplaced digest, junk.
	os.MkdirAll(filepath.Join(s.Dir(), tmpDir), 0o700)
	os.WriteFile(filepath.Join(s.Dir(), tmpDir, Sum([]byte("t"))), nil, 0o600)
	os.WriteFile(filepath.Join(s.Dir(), Sum([]byte("m"))), nil, 0o600)
	os.WriteFile(filepath.Join(s.Dir(), "notes.txt"), nil, 0o600)
	var got []string
	if err := s.Walk(func(i Info) error { got = append(got, i.SHA256); return nil }); err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Walk = %v, want %v", got, want)
	}
	if err := New(filepath.Join(t.TempDir(), "none"), 0).Walk(func(Info) error { return nil }); err != nil {
		t.Fatalf("Walk of a missing folder: %v", err)
	}
}

func TestCleanTemp(t *testing.T) {
	s := New(t.TempDir(), 0)
	dir := filepath.Join(s.Dir(), tmpDir)
	os.MkdirAll(dir, 0o700)
	old, fresh := filepath.Join(dir, "put-old"), filepath.Join(dir, "put-new")
	os.WriteFile(old, nil, 0o600)
	os.WriteFile(fresh, nil, 0o600)
	now := time.Now()
	os.Chtimes(old, now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	if err := s.CleanTemp(time.Hour, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old temporary file kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("fresh temporary file removed")
	}
}

func TestRemoveUnused(t *testing.T) {
	s := New(t.TempDir(), 0)
	now := time.Now()
	put := func(b string, age time.Duration) string {
		sum, _, err := s.Put(strings.NewReader(b), "")
		if err != nil {
			t.Fatal(err)
		}
		os.Chtimes(s.Path(sum), now.Add(-age), now.Add(-age))
		return sum
	}
	used := put("used", 48*time.Hour)
	oldUnused := put("old", 48*time.Hour)
	newUnused := put("new", time.Hour)
	touched := put("touched", 48*time.Hour)
	if err := s.Touch(touched, now); err != nil {
		t.Fatal(err)
	}
	n, err := s.RemoveUnused(map[string]bool{used: true}, 24*time.Hour, now)
	if err != nil || n != 1 {
		t.Fatalf("RemoveUnused = %d, %v; want 1", n, err)
	}
	for sum, want := range map[string]bool{used: true, oldUnused: false, newUnused: true, touched: true} {
		if ok, _ := s.Has(sum); ok != want {
			t.Errorf("%s kept = %v, want %v", sum[:8], ok, want)
		}
	}
	if err := s.Touch(Sum([]byte("none")), now); !errors.Is(err, ErrNotFound) {
		t.Errorf("Touch of a missing file = %v", err)
	}
}
