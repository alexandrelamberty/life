package services

import (
	"errors"
	"testing"

	lsync "life/core/sync"
)

func TestParseZone(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Europe/Brussels\n", "Europe/Brussels"},
		{"  Asia/Tokyo  ", "Asia/Tokyo"},
		{"UTC", "UTC"},
		{"", ""},
		{"\n", ""},
		{"Local", ""},
		{"Mars/Olympus", ""},
		{"Europe/Brussels extra", ""},
		{"../../etc/passwd", ""},
	}
	for _, c := range cases {
		if got := ParseZone(c.in); got != c.want {
			t.Errorf("ParseZone(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// memStore is a SecureStore in memory.
type memStore struct {
	m   map[string]string
	err error
}

func (s *memStore) SecureGet(k string) (string, bool, error) {
	v, ok := s.m[k]
	return v, ok, s.err
}
func (s *memStore) SecureSet(k, v string) error {
	if s.err == nil {
		s.m[k] = v
	}
	return s.err
}
func (s *memStore) SecureDelete(k string) error {
	if s.err == nil {
		delete(s.m, k)
	}
	return s.err
}

func TestSecureTokens(t *testing.T) {
	st := &memStore{m: map[string]string{}}
	tok := SecureTokens{Store: st}
	const url = "https://lifed.example"
	if _, err := tok.Get(url); !errors.Is(err, lsync.ErrNoToken) {
		t.Fatalf("missing token: %v, want ErrNoToken", err)
	}
	if err := tok.Set(url, "secret"); err != nil {
		t.Fatal(err)
	}
	if st.m[TokenKeyPrefix+url] != "secret" {
		t.Fatalf("stored under %v; the background job reads %q+URL", st.m, TokenKeyPrefix)
	}
	if v, err := tok.Get(url); v != "secret" || err != nil {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if _, err := tok.Get("https://other.example"); !errors.Is(err, lsync.ErrNoToken) {
		t.Fatalf("other server: %v", err)
	}
	if err := tok.Delete(url); err != nil {
		t.Fatal(err)
	}
	if err := tok.Delete(url); err != nil {
		t.Fatalf("deleting a missing token: %v", err)
	}
	if _, err := tok.Get(url); !errors.Is(err, lsync.ErrNoToken) {
		t.Fatalf("after delete: %v", err)
	}
	st.err = errors.New("bridge call failed")
	if _, err := tok.Get(url); err == nil || errors.Is(err, lsync.ErrNoToken) {
		t.Fatalf("store error must show, not look like a missing token: %v", err)
	}
}

func TestPlatform(t *testing.T) {
	desk, _ := newApp(t, newEnv(t), nil)
	if p := must[*Settings](t)(desk.Settings.Get()).Platform; p != DesktopPlatform {
		t.Fatalf("default platform %+v", p)
	}
	phone, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	if p := must[*Settings](t)(phone.Settings.Get()).Platform; !p.Mobile || p.ExternalEditor || p.OpenFiles {
		t.Fatalf("android platform %+v", p)
	}
	it := must[*Item](t)(phone.Items.Create(NewItem{Type: "memo", Title: "x"}))
	if _, err := phone.Items.OpenExternal(it.ID); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("OpenExternal on android: %v", err)
	}
	if err := phone.Items.OpenAttachment("01ANY"); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("OpenAttachment on android: %v", err)
	}
}
