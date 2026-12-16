package distribution

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSignedUpdateAndRollback(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(key, home)
	}
	t.Setenv("TARSC_CACHE_DIR", "")
	t.Setenv("TARSC_OFFLINE", "1")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(manage("install", nil, "2.9.0"))
	root := filepath.Join(home, ".tars")
	initial, err := active(root)
	check(err)
	if initial.Current.Version != "2.9.0" {
		t.Fatal(initial)
	}
	data := []byte("signed compiler")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create(Exe(Host()))
	check(err)
	_, err = w.Write(data)
	check(err)
	check(z.Close())
	a := Asset{"tarsc-v2.10.0-" + Host() + ".zip", Sum(buf.Bytes()), Sum(data)}
	raw, err := json.Marshal(Lock{Version: "2.10.0", Platforms: map[string]Asset{Host(): a}})
	check(err)
	pub, priv, err := ed25519.GenerateKey(nil)
	check(err)
	t.Setenv("TARSC_PUBLIC_KEY", hex.EncodeToString(pub))
	sig := ed25519.Sign(priv, raw)
	server := func(signature, archive []byte) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/latest/tarsc.lock", "/v2.10.0/tarsc.lock":
				w.Write(raw)
			case "/latest/tarsc.lock.sig", "/v2.10.0/tarsc.lock.sig":
				w.Write(signature)
			case "/v2.10.0/" + a.File:
				w.Write(archive)
			default:
				t.Errorf("unexpected path %s", r.URL.Path)
				http.NotFound(w, r)
			}
		}))
	}
	if err := manage("upgrade", nil, "2.9.0"); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Fatal(err)
	}
	t.Setenv("TARSC_OFFLINE", "0")
	for _, bad := range []*httptest.Server{server(nil, buf.Bytes()), server(sig, []byte("bad"))} {
		t.Setenv("TARSC_MIRROR", bad.URL)
		if manage("upgrade", nil, "2.9.0") == nil {
			t.Fatal("accepted invalid update")
		}
		bad.Close()
		state, err := active(root)
		check(err)
		if state != initial {
			t.Fatal("failed update changed active version")
		}
	}
	srv := server(sig, buf.Bytes())
	defer srv.Close()
	t.Setenv("TARSC_MIRROR", srv.URL)
	check(manage("check-update", nil, "2.9.0"))
	check(manage("upgrade", nil, "2.9.0"))
	if !matches(filepath.Join(root, "bin", Exe(Host())), a.BinarySHA) {
		t.Fatal("upgrade failed")
	}
	lock := filepath.Join(home, "project.lock")
	check(manage("update-lock", []string{"--lock", lock}, "2.9.0"))
	got, err := os.ReadFile(lock)
	check(err)
	if !bytes.Equal(got, raw) {
		t.Fatal("lock mismatch")
	}
	check(manage("install", []string{"--version", "2.10.0"}, "2.9.0"))
	t.Setenv("TARSC_OFFLINE", "1")
	check(manage("rollback", nil, "2.9.0"))
	state, err := active(root)
	check(err)
	if state.Current != initial.Current {
		t.Fatal(state)
	}
	check(manage("use", []string{"2.10.0"}, "2.9.0"))
	check(manage("uninstall", nil, "2.9.0"))
	if _, err := os.Lstat(filepath.Join(root, "bin")); !os.IsNotExist(err) {
		t.Fatal("uninstall failed")
	}
}

func TestReleasePlatforms(t *testing.T) {
	for _, host := range []string{"windows-arm64", "windows-amd64", "linux-armv7", "linux-arm64", "linux-amd64", "darwin-arm64", "darwin-amd64"} {
		a := Asset{"tarsc-v1.0.0-" + host + ".zip", Sum(nil), Sum(nil)}
		if _, err := (Lock{Version: "1.0.0", Platforms: map[string]Asset{host: a}}).asset(host); err != nil {
			t.Error(err)
		}
	}
}
