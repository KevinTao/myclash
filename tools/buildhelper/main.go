// Command buildhelper 把提权服务二进制编译到按平台划分的资源目录。
//
// 产物路径固定为 resources/<goos>-<goarch>/bin/myclash-helper（Windows 加
// .exe），由 mygo build 一并打包与签名。用法：
//
//	go run ./tools/buildhelper                      # 当前平台
//	go run ./tools/buildhelper -goos linux -goarch amd64
//	go run ./tools/buildhelper -all                 # 三平台全量
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// helperPackage 是提权服务的包路径。
const helperPackage = "./cmd/myclash-helper"

// helperName 是产物文件名（不含 Windows 的扩展名）。
const helperName = "myclash-helper"

// target 是一个编译目标。
type target struct {
	// GOOS 是目标操作系统。
	GOOS string
	// GOARCH 是目标架构。
	GOARCH string
}

// allTargets 是发布用到的三平台组合。
var allTargets = []target{
	{"darwin", "arm64"},
	{"darwin", "amd64"},
	{"windows", "amd64"},
	{"linux", "amd64"},
	{"linux", "arm64"},
}

// main 解析参数并逐个编译目标。
func main() {
	goos := flag.String("goos", runtime.GOOS, "目标操作系统")
	goarch := flag.String("goarch", runtime.GOARCH, "目标架构")
	resources := flag.String("resources", "resources", "资源根目录")
	versionFlag := flag.String("version", "", "注入 helper 的版本；空表示读 mygo.json")
	all := flag.Bool("all", false, "编译全部发布目标")
	flag.Parse()

	// 允许从任意子目录运行：以 go.mod 所在目录为模块根。
	root, err := moduleRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "buildhelper: %v\n", err)
		os.Exit(1)
	}
	if _, err := exec.LookPath("go"); err != nil {
		fmt.Fprintf(os.Stderr, "buildhelper: 未找到 go 命令，请确认 PATH：%v\n", err)
		os.Exit(1)
	}
	version := *versionFlag
	if version == "" {
		version = readVersion(filepath.Join(root, "mygo.json"))
	}
	targets := []target{{*goos, *goarch}}
	if *all {
		targets = allTargets
	}
	for _, t := range targets {
		out, err := build(context.Background(), root, *resources, version, t)
		if err != nil {
			fmt.Fprintf(os.Stderr, "buildhelper: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s (%d bytes)\n", out.path, out.size)
	}
}

// built 是一次编译的结果，供测试与日志使用。
type built struct {
	// path 是产物相对路径。
	path string
	// size 是产物字节数。
	size int64
}

// build 编译一个目标并返回产物路径与大小。
func build(ctx context.Context, root, resources, version string, t target) (built, error) {
	out := outputPath(resolvePath(root, resources), t.GOOS, t.GOARCH)
	//nolint:gosec // 资源目录需可读
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return built{}, fmt.Errorf("创建目录: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	// 参数是包常量与推导出的资源路径，不接受用户输入。
	ldflags := "-X main.version=" + version
	//nolint:gosec // 参数是包常量与推导出的路径
	cmd := exec.CommandContext(ctx, "go", "build",
		"-trimpath", "-buildvcs=false", "-ldflags", ldflags, "-o", out, helperPackage)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+t.GOOS,
		"GOARCH="+t.GOARCH,
	)
	if data, err := cmd.CombinedOutput(); err != nil {
		return built{}, fmt.Errorf("编译 %s/%s 失败: %w\n命令: go %s\n%s%s",
			t.GOOS, t.GOARCH, err, strings.Join(cmd.Args[1:], " "), data,
			buildCacheHint(string(data)))
	}
	info, err := os.Stat(out)
	if err != nil {
		return built{}, fmt.Errorf("读取产物: %w", err)
	}
	return built{path: out, size: info.Size()}, nil
}

// buildCacheHint 在输出显示构建缓存不可写时追加可操作的提示。
func buildCacheHint(output string) string {
	if !strings.Contains(output, "operation not permitted") &&
		!strings.Contains(output, "permission denied") {
		return ""
	}
	if !strings.Contains(output, "go-build") && !strings.Contains(output, "GOCACHE") {
		return ""
	}
	return "\n提示：Go 构建缓存不可写。设置可写目录后重试：\n" +
		"  export GOCACHE=${GOCACHE:-$PWD/.tmp/go-cache}\n" +
		"  # 或使用 mise（本仓库 .mise.toml 已配置 .tmp/ 缓存）\n"
}

// moduleRoot 从当前目录向上找到含 go.mod 的模块根。
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("读取当前目录: %w", err)
	}
	return moduleRootFrom(dir)
}

// moduleRootFrom 从 start 向上找到含 go.mod 的模块根。
func moduleRootFrom(start string) (string, error) {
	dir := start
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("在 %s 及其上级找不到 go.mod", dir)
		}
		dir = parent
	}
}

// resolvePath 把相对路径按模块根解析；绝对路径原样返回。
func resolvePath(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}

// readVersion 从 mygo.json 读取版本号；读取失败时返回 dev。
func readVersion(path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // 固定读项目清单
	if err != nil {
		return "dev"
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Version == "" {
		return "dev"
	}
	return manifest.Version
}

// outputPath 返回产物路径：resources/<goos>-<goarch>/bin/<name><ext>。
func outputPath(resources, goos, goarch string) string {
	name := helperName
	if goos == "windows" {
		name += ".exe"
	}
	return filepath.Join(resources, goos+"-"+goarch, "bin", name)
}
