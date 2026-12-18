package distribution

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Set at release time. Private keys are never needed by clients.
var ReleaseKey string

func signedLock(version string) (Lock, []byte, error) {
	var l Lock
	if os.Getenv("TARSC_OFFLINE") == "1" {
		return l, nil, errors.New("offline: updates disabled")
	}
	if version != "" && !versionPattern.MatchString(version) {
		return l, nil, errors.New("invalid version")
	}
	key := os.Getenv("TARSC_PUBLIC_KEY")
	if key == "" {
		key = ReleaseKey
	}
	pub, err := hex.DecodeString(key)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return l, nil, errors.New("configure a trusted Ed25519 TARSC_PUBLIC_KEY before updating")
	}
	if version == "" && os.Getenv("TARSC_MIRROR") == "" {
		data, err := fetch(cnbRoot + "maven-metadata.xml")
		if err != nil {
			return l, nil, err
		}
		version, err = latestStable(data)
		if err != nil {
			return l, nil, err
		}
	}
	raw, err := download(version, "tarsc.lock")
	if err != nil {
		return l, nil, err
	}
	sig, err := download(version, "tarsc.lock.sig")
	if err != nil {
		return l, nil, err
	}
	if !ed25519.Verify(pub, raw, sig) {
		return l, nil, errors.New("invalid tarsc.lock signature")
	}
	if err = json.Unmarshal(raw, &l); err != nil {
		return l, nil, err
	}
	if version != "" && version != l.Version || version == "" && strings.Contains(l.Version, "-") {
		return l, nil, errors.New("unexpected release version")
	}
	_, err = l.asset(Host())
	return l, raw, err
}

// Compare dotted release components numerically without integer overflow.
func newer(candidate, current string) bool {
	if !versionPattern.MatchString(current) {
		return true
	}
	base, _, pre := strings.Cut(current, "-")
	parts := strings.Split(base, ".")
	for i, v := range strings.Split(candidate, ".") {
		x, y := strings.TrimLeft(v, "0"), strings.TrimLeft(parts[i], "0")
		if x != y {
			return len(x) > len(y) || len(x) == len(y) && x > y
		}
	}
	return pre
}

func update(action, requested, lock string, current selection, version string) (selection, error) {
	var next selection
	l, raw, err := signedLock(requested)
	if err != nil {
		return next, err
	}
	a := l.Platforms[Host()]
	if current.Version != "" {
		version = current.Version
	}
	if action == "check-update" {
		fmt.Printf("current=%s latest=%s update=%t\n", version, l.Version, newer(l.Version, version))
		return next, nil
	}
	if action == "upgrade" && !newer(l.Version, version) {
		if current.Version == l.Version && current.Digest == a.BinarySHA {
			return current, nil
		}
		return next, errors.New("no newer stable release")
	}
	if action == "update-lock" {
		var old Lock
		data, err := os.ReadFile(lock)
		if err == nil {
			if !regular(lock) || json.Unmarshal(data, &old) != nil || !versionPattern.MatchString(old.Version) {
				return next, errors.New("invalid existing lock")
			}
			if old.Version != l.Version && !newer(l.Version, old.Version) {
				return next, errors.New("refusing lock downgrade")
			}
		} else if !os.IsNotExist(err) {
			return next, err
		}
	}
	if _, err = cache(l.Version, a, "", ""); err != nil {
		return next, err
	}
	if action == "update-lock" {
		dir, err := os.MkdirTemp(filepath.Dir(lock), ".update-")
		if err != nil {
			return next, err
		}
		defer os.RemoveAll(dir)
		tmp := filepath.Join(dir, "tarsc.lock")
		if err = os.WriteFile(tmp, raw, 0644); err != nil {
			return next, err
		}
		return next, os.Rename(tmp, lock)
	}
	return selection{l.Version, a.BinarySHA}, nil
}
