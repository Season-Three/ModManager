# TownStory 整合包模组管理

按 SHA-256 识别 `mods/` 中的模组，分组管理动画拓展、氛围优化和性能优化。\
程序通过在 `.jar` 和 `.jar.disabled` 之间改名来切换状态，保留文件内容和加载器配置。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/preview-dark.png">
  <img src="docs/preview.png" width="704" alt="TownStory 模组管理主界面">
</picture>

界面跟随系统切换浅色和深色主题。[Lucide](https://lucide.dev/) 图标随程序打包，支持离线使用。

## 使用方法

将 `modmanager.exe` 放在整合包根目录，与 `mods` 文件夹同级。请先退出游戏，调整后重新启动 Minecraft。

- 单击分组标题可查看模组状态，鼠标停留在模组名称上可查看文件名。切换开关或刷新时，展开的详情会保留。
- 开关只控制已匹配的文件，包括内容相同的多个副本。橙色开关表示部分启用，单击会启用本组所有已找到的模组。
- “缺少”表示没有匹配预设哈希的文件，也可能是模组版本不同。整个分组都缺失时，开关不可用。
- 在外部修改文件后，按 `F5` 或 `Ctrl+R` 刷新。若替换文件后名称、大小和修改时间都没变，请重启管理器以重新计算哈希。
- 遇到同名目标文件时，程序会停止切换。可用“打开目录”检查冲突，处理后刷新重试。若改名途中出错，程序会尝试还原已改名的文件，并报告还原失败的项目。

### 扫描模组哈希

新增功能或更新模组版本时，可在程序所在目录运行以下命令。

```powershell
.\modmanager.exe --scan
```

会列出 `mods/` 目录下所有 `.jar` / `.jar.disabled` 文件的文件名与哈希，复制哈希
填入 `app.go` 的 `features` 配置即可。

## 修改功能分组

功能分组定义在 [`app.go`](app.go) 的 `features` 变量里，每组包含名称、描述和该
功能对应的模组哈希列表。修改后需重新构建程序。

```go
var features = []Feature{
    {
        Name:        "动画拓展",
        Description: "...",
        Hashes:      []string{"<sha256>", "..."},
    },
    ...
}
```

程序只扫描 `mods` 目录的第一层。只要模组文件内容不变，修改文件名不会影响识别。

## 开发

开发环境需要以下工具。

- [Go](https://go.dev/dl/)
- [Node.js](https://nodejs.org/)
- [Wails CLI](https://wails.io/docs/gettingstarted/installation)

```bash
wails dev      # 开发模式，前端热重载
wails build    # 构建生产版单文件 exe，输出到 build/bin/
```

开发版也读取可执行文件同级的 `mods`，默认使用 `build/bin/mods`，建议使用测试副本。\
首次克隆后先运行 `wails build` 生成前端资源，再执行测试。单元测试和基准测试都使用独立的临时目录。

```bash
go test ./...
go vet ./...
go test -run '^$' -bench BenchmarkMods -benchmem .
```
