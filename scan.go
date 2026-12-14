package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type modFile struct {
	name     string
	hash     string
	size     int64
	modified time.Time
}

func (file modFile) matches(info os.FileInfo) bool {
	return info.Mode().IsRegular() && file.size == info.Size() && file.modified.Equal(info.ModTime())
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func isEnabled(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".jar")
}

func isModFile(name string) bool {
	const suffix = ".jar.disabled"
	return isEnabled(name) || len(name) >= len(suffix) && strings.EqualFold(name[len(name)-len(suffix):], suffix)
}

func (a *App) scan() ([]modFile, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.scanLocked()
}

// ReadDir returns filenames in deterministic order. Cache only successfully
// scanned files, and keep previous snapshots independent of later mutations.
func (a *App) scanLocked() ([]modFile, error) {
	if a.dir == "" {
		return nil, errors.New("无法定位程序所在的文件夹")
	}
	entries, err := os.ReadDir(a.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("未找到 mods 文件夹，请将程序放在整合包根目录。\n查找位置：%s", a.dir)
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取 mods 文件夹：%w", err)
	}

	files := make([]modFile, 0, len(entries))
	jobs := make(chan int, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !isModFile(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("无法读取模组信息：%w", err)
		}
		file, ok := a.cache[entry.Name()]
		if !ok || !file.matches(info) {
			file = modFile{name: entry.Name(), size: info.Size(), modified: info.ModTime()}
			jobs <- len(files)
		}
		files = append(files, file)
	}
	close(jobs)
	if len(jobs) > 0 {
		if err := a.hashPending(files, jobs); err != nil {
			return nil, err
		}
	}
	clear(a.cache)
	for _, file := range files {
		a.cache[file.name] = file
	}
	return files, nil
}

// Each worker owns its current index. Bound simultaneous disk reads even on
// machines with many logical CPUs.
func (a *App) hashPending(files []modFile, jobs <-chan int) error {
	workers := min(4, runtime.GOMAXPROCS(0), len(jobs))
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for i := range jobs {
				file := &files[i]
				hash, err := a.hashFile(filepath.Join(a.dir, file.name))
				if err != nil {
					errs <- fmt.Errorf("无法读取模组 %s：%w", file.name, err)
					return
				}
				file.hash = hash
			}
		}()
	}
	wg.Wait()
	close(errs)
	return <-errs
}
