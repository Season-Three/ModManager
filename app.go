package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
)

type App struct {
	dir    string
	groups []Feature

	mu    sync.Mutex // Serialize scans and changes from concurrent UI requests.
	cache map[string]modFile

	hashFile func(string) (string, error)
	rename   func(string, string) error
}

// Feature describes one toggleable modpack feature group.
type Feature struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Hashes      []string `json:"mods"`
}

// ModStatus describes one mod file inside a feature, for the expanded view.
type ModStatus struct {
	DisplayName string `json:"displayName"`
	FileName    string `json:"fileName"`
	Enabled     bool   `json:"enabled"`
	Found       bool   `json:"found"`
}

// FeatureStatus is what the frontend renders per card.
type FeatureStatus struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Enabled     bool        `json:"enabled"`
	Mods        []ModStatus `json:"mods"`
}

var features = []Feature{
	{
		Name:        "动画拓展",
		Description: "丰富角色动作，让攻击和动作衔接更自然。",
		Hashes: []string{
			"cbf33a7187aaa36f1920bc21c6bcfe65f8e1cbd7338b7357e960d63552804d2b",
			"07ff1b184ad9fcb9c540d3bb8d004d903474f90c195e4e3ce00be56faac243b8",
		},
	},
	{
		Name:        "氛围优化",
		Description: "优化场景渲染，丰富画面细节。",
		Hashes: []string{
			"bf30dcef0104da257fef756463d90820929efcaae6c0f1d34589b383fc420340",
			"14d44503562adc0228b0dcbbe2532b1af6d55afe9930e9565c574b3347bc70b7",
			"60e0f15e1174bd618d1dee2f2ce6bedba0a16f154757dbad145eba965e46e824",
			"b42bd00c7ab6e044d21f845dedc58a4524e45643f3685bf1c2343098e74d662e",
			"6497282f734e876207fc5824421bafe404b32aab1611435fcd046b9ba1d2fdb8",
			"7e9cf735b26d2d5ea8d1cc247dd60351be8bd401b30556b84054df85d334f9c4",
			"33e8acb7f264f691f2e6cf7c0d7b9152b54cf0353f37fc8a00d7312f26b36e3e",
		},
	},
	{
		Name:        "性能优化",
		Description: "提升流畅度和稳定性，建议保持开启。",
		Hashes: []string{
			"c161d70a670dcade5d04a38e33cf0aefb73ce70f74b2576a4d40d480a3389e1e",
			"b3d76f1deb9adc4012721ed56f9869d49da7b0c0e57b42a85029fe291ac200ca",
			"52eb05524215427a8bdf53212b8fc2361b6a365607a36e94773fea55ddaf862a",
			"9b4443f072ff54288d51466b8dc3f327490848ebb5b75ee8755890949aa1f4a7",
			"aea0eefb174d19ad97a812b6de2e304f0d3abc50357b316908cf1035f1514b07",
		},
	},
}

const modsDir = "mods"

func NewApp() *App {
	exe, err := os.Executable()
	if err != nil {
		// Never fall back to an unrelated working directory.
		return newApp("", features)
	}
	return newApp(filepath.Join(filepath.Dir(exe), modsDir), features)
}

func newApp(dir string, groups []Feature) *App {
	return &App{
		dir:      dir,
		groups:   groups,
		cache:    make(map[string]modFile),
		hashFile: sha256File,
		rename:   renameNoReplace,
	}
}

// Prefer the final Chinese label in names such as "sodium-0.6-钠.jar".
func displayName(path string) string {
	name := filepath.Base(path)
	if ext := filepath.Ext(name); strings.EqualFold(ext, ".disabled") {
		name = strings.TrimSuffix(name, ext)
	}
	if isEnabled(name) {
		name = name[:len(name)-len(".jar")]
	}
	if idx := strings.LastIndex(name, "-"); idx != -1 {
		tail := name[idx+1:]
		if strings.ContainsFunc(tail, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			return tail
		}
	}
	return name
}

func (a *App) statuses(files []modFile) []FeatureStatus {
	// Keep all copies of configured mods without allocating a list for every
	// unrelated file in a large modpack.
	byHash := make(map[string][]string)
	for _, group := range a.groups {
		for _, hash := range group.Hashes {
			byHash[hash] = nil
		}
	}
	for _, file := range files {
		if names, managed := byHash[file.hash]; managed {
			byHash[file.hash] = append(names, file.name)
		}
	}

	result := make([]FeatureStatus, 0, len(a.groups))
	for _, group := range a.groups {
		status := FeatureStatus{
			Name:        group.Name,
			Description: group.Description,
			Mods:        make([]ModStatus, 0, len(group.Hashes)),
		}
		for _, hash := range group.Hashes {
			names := byHash[hash]
			if len(names) == 0 {
				status.Mods = append(status.Mods, ModStatus{
					DisplayName: fmt.Sprintf("未找到模组 · %.8s", hash),
				})
			}
			for _, name := range names {
				enabled := isEnabled(name)
				status.Enabled = status.Enabled || enabled
				status.Mods = append(status.Mods, ModStatus{
					DisplayName: displayName(name),
					FileName:    name,
					Enabled:     enabled,
					Found:       true,
				})
			}
		}
		result = append(result, status)
	}
	return result
}

func (a *App) GetFeatureStatuses() ([]FeatureStatus, error) {
	files, err := a.scan()
	if err != nil {
		return nil, err
	}
	return a.statuses(files), nil
}

type modChange struct {
	file *modFile
	from string
	to   string
}

// ToggleFeature checks all destinations before the first change, then updates
// the snapshot in memory so the UI does not need to request a second scan.
func (a *App) ToggleFeature(featureIndex int, enabled bool) ([]FeatureStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if featureIndex < 0 || featureIndex >= len(a.groups) {
		return nil, errors.New("功能分组不存在，请刷新后重试")
	}
	files, err := a.scanLocked()
	if err != nil {
		return nil, err
	}

	group := a.groups[featureIndex]
	var changes []modChange
	found := false
	for i, file := range files {
		if !slices.Contains(group.Hashes, file.hash) {
			continue
		}
		found = true
		if isEnabled(file.name) == enabled {
			continue
		}
		name := file.name + ".disabled"
		if enabled {
			name = file.name[:len(file.name)-len(".disabled")]
		}
		target := filepath.Join(a.dir, name)
		if _, err := os.Lstat(target); err == nil {
			return nil, fmt.Errorf("已存在同名文件 %s，请先处理冲突", name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("无法检查目标文件 %s：%w", name, err)
		}
		source := filepath.Join(a.dir, file.name)
		// Another program may have replaced the file during the initial scan.
		if info, err := os.Lstat(source); err != nil {
			return nil, fmt.Errorf("无法检查模组 %s：%w", file.name, err)
		} else if !file.matches(info) {
			return nil, fmt.Errorf("模组 %s 已变更，请刷新后重试", file.name)
		}
		changes = append(changes, modChange{file: &files[i], from: source, to: target})
	}
	if !found {
		return nil, fmt.Errorf("未找到「%s」对应的模组，请检查 mods 文件夹", group.Name)
	}

	for i, change := range changes {
		if err := a.rename(change.from, change.to); err != nil {
			cause := fmt.Errorf("无法重命名 %s，请关闭游戏后重试：%w", change.file.name, err)
			return nil, errors.Join(cause, a.rollback(changes[:i]))
		}
	}
	for _, change := range changes {
		delete(a.cache, change.file.name)
		change.file.name = filepath.Base(change.to)
		a.cache[change.file.name] = *change.file
	}
	return a.statuses(files), nil
}

func (a *App) rollback(changes []modChange) error {
	var result error
	for i := len(changes) - 1; i >= 0; i-- {
		change := changes[i]
		if err := a.rename(change.to, change.from); err != nil {
			result = errors.Join(result, fmt.Errorf("还原 %s 失败，请检查 mods 文件夹：%w", change.file.name, err))
		}
	}
	if result != nil {
		clear(a.cache)
	}
	return result
}
