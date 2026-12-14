package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func tempMods(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	// Windows can briefly report a nonempty directory after deleting renamed
	// files. Allow pending deletions to finish before TempDir's final cleanup.
	t.Cleanup(func() {
		if errors.Is(os.RemoveAll(dir), os.ErrExist) {
			time.Sleep(25 * time.Millisecond)
		}
	})
	return dir
}

func writeMod(t testing.TB, dir, name, content string) string {
	t.Helper()
	data := []byte(content)
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func readFeature(t testing.TB, app *App) FeatureStatus {
	t.Helper()
	status, err := app.GetFeatureStatuses()
	if err != nil || len(status) != 1 {
		t.Fatalf("expected one feature, got %v, %v", status, err)
	}
	return status[0]
}

func TestToggleMixedFeature(t *testing.T) {
	dir := tempMods(t)
	hash := writeMod(t, dir, "a-动画.jar", "mod")
	writeMod(t, dir, "b.JAR.DISABLED", "mod")
	missing := writeMod(t, dir, "readme.txt", "unrelated")
	app := newApp(dir, []Feature{{Hashes: []string{hash, missing}}})

	status := readFeature(t, app)
	mods := status.Mods
	if !status.Enabled || len(mods) != 3 || !mods[0].Enabled || mods[0].DisplayName != "动画" ||
		!mods[1].Found || mods[1].Enabled || mods[1].FileName != "b.JAR.DISABLED" ||
		mods[2].Found || !strings.Contains(mods[2].DisplayName, missing[:8]) {
		t.Fatalf("unexpected initial status %+v", status)
	}

	for _, on := range []bool{true, true, false} {
		result, err := app.ToggleFeature(0, on)
		if err != nil || len(result) != 1 || result[0].Enabled != on || len(result[0].Mods) != 3 {
			t.Fatalf("toggle %t returned %v, %v", on, result, err)
		}
		for _, mod := range result[0].Mods[:2] {
			if !mod.Found || mod.Enabled != on || strings.HasSuffix(strings.ToLower(mod.FileName), ".disabled") == on {
				t.Errorf("toggle %t returned %+v", on, mod)
			}
			if _, err := os.Stat(filepath.Join(dir, mod.FileName)); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestScanCache(t *testing.T) {
	dir := tempMods(t)
	hash := writeMod(t, dir, "a.jar", "old")
	writeMod(t, dir, "other.jar", "other")
	app := newApp(dir, []Feature{{Hashes: []string{hash}}})
	var reads atomic.Int32
	app.hashFile = func(path string) (string, error) {
		reads.Add(1)
		return sha256File(path)
	}

	readFeature(t, app)
	if _, err := app.ToggleFeature(0, false); err != nil {
		t.Fatal(err)
	}
	if readFeature(t, app).Enabled || reads.Load() != 2 {
		t.Fatalf("expected one hash per file across scan, rename and refresh, got %d", reads.Load())
	}

	// Same length, different content. Set an explicit timestamp for coarse filesystems.
	path := filepath.Join(dir, "a.jar.disabled")
	writeMod(t, dir, "a.jar.disabled", "new")
	changed := time.Unix(1700000000, 0)
	if err := os.Chtimes(path, changed, changed); err != nil {
		t.Fatal(err)
	}
	if readFeature(t, app).Mods[0].Found || reads.Load() != 3 {
		t.Fatalf("expected only the edited mod to be rehashed, got %d total reads", reads.Load())
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	writeMod(t, dir, "renamed.jar", "old")
	if mod := readFeature(t, app).Mods[0]; !mod.Enabled || mod.FileName != "renamed.jar" {
		t.Fatalf("external replacement missed %+v", mod)
	}
}

func TestInvalidRequests(t *testing.T) {
	dir := tempMods(t)
	app := newApp(filepath.Join(dir, "missing"), nil)
	if _, err := app.GetFeatureStatuses(); err == nil {
		t.Error("missing mods directory reported as a successful scan")
	}
	app = newApp(dir, []Feature{{Hashes: []string{strings.Repeat("a", 64)}}})
	for _, index := range []int{-1, 0, 1} {
		if _, err := app.ToggleFeature(index, true); err == nil {
			t.Errorf("expected error for absent group or files at index %d", index)
		}
	}
	writeMod(t, dir, "locked.jar", "mod")
	app.hashFile = func(string) (string, error) { return "", os.ErrPermission }
	if _, err := app.GetFeatureStatuses(); !errors.Is(err, os.ErrPermission) {
		t.Errorf("expected a read error, got %v", err)
	}
	app.hashFile = sha256File
	readFeature(t, app)
}

func TestToggleFailurePreservesFiles(t *testing.T) {
	for _, failure := range []string{"conflict", "late conflict", "second rename"} {
		t.Run(failure, func(t *testing.T) {
			dir := tempMods(t)
			a := writeMod(t, dir, "a.jar", "first")
			b := writeMod(t, dir, "b.jar", "second")
			app := newApp(dir, []Feature{{Hashes: []string{a, b}}})
			rename := app.rename
			want := map[string]string{"a.jar": "first", "b.jar": "second"}
			switch failure {
			case "conflict":
				writeMod(t, dir, "b.jar.disabled", "keep")
				want["b.jar.disabled"] = "keep"
			case "late conflict":
				app.rename = func(from, to string) error {
					writeMod(t, dir, filepath.Base(to), "keep")
					want[filepath.Base(to)] = "keep"
					return rename(from, to)
				}
			case "second rename":
				calls := 0
				app.rename = func(from, to string) error {
					calls++
					if calls == 2 {
						return os.ErrPermission
					}
					return rename(from, to)
				}
			}
			if _, err := app.ToggleFeature(0, false); err == nil {
				t.Fatal("expected toggle to fail")
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != len(want) {
				t.Fatalf("unexpected files %v, %v", entries, err)
			}
			for name, content := range want {
				if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != content {
					t.Errorf("%s changed after failed toggle, got %q, %v", name, data, err)
				}
			}
		})
	}
}

func TestConcurrentToggles(t *testing.T) {
	dir := tempMods(t)
	hash := writeMod(t, dir, "a.jar", "mod")
	app := newApp(dir, []Feature{{Hashes: []string{hash}}})
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			on := i%2 == 0
			result, err := app.ToggleFeature(0, on)
			if err != nil || len(result) != 1 || result[0].Enabled != on {
				t.Errorf("toggle %t returned %v, %v", on, result, err)
			}
		}()
	}
	wg.Wait()
	if !readFeature(t, app).Mods[0].Found {
		t.Error("mod missing after concurrent toggles")
	}
}

// Each scan visits 64 files of 512 KiB. The toggle switches five of them.
// Cold starts with an empty application cache, leaving the OS cache intact.
func BenchmarkMods(b *testing.B) {
	dir := tempMods(b)
	group := Feature{}
	for i := range 64 {
		hash := writeMod(b, dir, fmt.Sprintf("%02d.jar", i), strings.Repeat(string(rune('0'+i)), 512<<10))
		if i < 5 {
			group.Hashes = append(group.Hashes, hash)
		}
	}
	groups := []Feature{group}
	b.Run("ColdScan", func(b *testing.B) {
		for range b.N {
			readFeature(b, newApp(dir, groups))
		}
	})
	app := newApp(dir, groups)
	readFeature(b, app)
	b.Run("WarmScan", func(b *testing.B) {
		for range b.N {
			readFeature(b, app)
		}
	})
	b.Run("Toggle", func(b *testing.B) {
		on := readFeature(b, app).Enabled
		b.ResetTimer()
		for range b.N {
			on = !on
			if _, err := app.ToggleFeature(0, on); err != nil {
				b.Fatal(err)
			}
		}
	})
}
