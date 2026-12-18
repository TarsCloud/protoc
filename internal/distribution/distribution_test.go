package distribution

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestConcurrentResolution(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"TARSC_EXECUTABLE", "TARSC_BIN", "TARSC_OFFLINE"} {
		t.Setenv(key, "")
	}
	t.Setenv("TARSC_CACHE_DIR", dir)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	file, err := z.Create(Exe(Host()))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("test compiler")
	if _, err = file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	a := Asset{"tarsc-v1.2.3-" + Host() + ".zip", Sum(b.Bytes()), Sum(data)}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1.2.3/"+a.File {
			t.Errorf("unexpected URL %s", r.URL)
		}
		w.Write(b.Bytes())
	}))
	defer srv.Close()
	t.Setenv("TARSC_MIRROR", srv.URL)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			path, err := resolve("1.2.3", a, "")
			if err != nil || !matches(path, a.BinarySHA) {
				t.Errorf("resolve %q: %v", path, err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("got %d requests", calls.Load())
	}
	t.Setenv("TARSC_OFFLINE", "1")
	if _, err = resolve("1.2.4", a, ""); err == nil || !strings.Contains(err.Error(), "offline:") {
		t.Errorf("offline resolution: %v", err)
	}
}

func TestHistoricalReceipts(t *testing.T) {
	data := []byte("original")
	digest := Sum(data)
	for _, raw := range []string{digest, fmt.Sprintf(`{"sha256":"%s","aliases":["tars2go"]}`, digest)} {
		dir := t.TempDir()
		tool := filepath.Join(dir, Exe(Host()))
		if err := os.WriteFile(tool, data, 0755); err != nil {
			t.Fatal(err)
		}
		if raw != digest {
			if err := os.Link(tool, filepath.Join(dir, "tars2go"+filepath.Ext(tool))); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, ".tarsc-installed"), []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
		if err := uninstall(dir, digest); err != nil {
			t.Fatal(err)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 0 {
			t.Fatalf("unexpected leftovers %v %v", files, err)
		}
	}
}

func TestRejectInvalidPaths(t *testing.T) {
	if _, err := targets(t.TempDir(), []string{"../tars2cpp"}); err == nil {
		t.Fatal("accepted receipt path")
	}
	l := Lock{Version: "1.0.0", Platforms: map[string]Asset{Host(): {File: "../../other.zip", SHA: Sum(nil), BinarySHA: Sum(nil)}}}
	if _, err := l.asset(Host()); err == nil {
		t.Fatal("accepted archive traversal")
	}
}

func TestCNBMaven(t *testing.T) {
	t.Setenv("TARSC_MIRROR", "")
	for name, want := range map[string]string{
		"tarsc.lock":                   "tarsc-1.1.0.lock",
		"tarsc.lock.sig":               "tarsc-1.1.0-signature.sig",
		"tarsc-v1.1.0-linux-armv7.zip": "tarsc-1.1.0-linux-armv7.zip",
	} {
		if got := assetURL("1.1.0", name); got != cnbRoot+"1.1.0/"+want {
			t.Fatal(got)
		}
	}
	metadata := []byte("<metadata><versioning><versions><version>1.10.0</version><version>2.0.0-dev</version><version>1.9.0</version></versions></versioning></metadata>")
	if v, err := latestStable(metadata); err != nil || v != "1.10.0" {
		t.Fatal(v, err)
	}
	if _, err := latestStable([]byte("<metadata/>")); err == nil {
		t.Fatal("accepted empty Maven metadata")
	}
}
