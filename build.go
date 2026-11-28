package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed router.js
var router string

type page struct {
	HTML     string `json:"html,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
}

func build(root string) error {
	data, err := os.ReadFile(filepath.Join(root, "reet.json"))
	if err != nil {
		return err
	}
	var cfg config
	if err = json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if !projectName.MatchString(cfg.Name) {
		return fmt.Errorf("reet.json 中的项目名无效")
	}
	stage, err := os.MkdirTemp(root, ".reet-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, dir := range []string{"out", "functions"} {
		if err = os.Mkdir(filepath.Join(stage, dir), 0755); err != nil {
			return err
		}
	}
	pages := map[string]page{}
	src := os.DirFS(filepath.Join(root, "src"))
	err = fs.WalkDir(src, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("不支持的文件类型：src/%s", rel)
		}
		dest := filepath.Join(stage, "out", filepath.FromSlash(rel))
		ext := strings.ToLower(path.Ext(rel))
		switch {
		case strings.HasPrefix(rel, "functions/"):
			if strings.EqualFold(strings.Split(rel, "/")[1], "reet-ssr") {
				return fmt.Errorf("src/functions/reet-ssr 为生成函数保留")
			}
			dest = filepath.Join(stage, filepath.FromSlash(rel))
		case ext == ".html" || ext == ".htmlj":
			route := "/" + strings.TrimSuffix(rel, path.Ext(rel))
			if path.Base(route) == "index" {
				route = path.Dir(route)
			}
			if _, exists := pages[route]; exists {
				return fmt.Errorf("路由重复：%s（src/%s）", route, rel)
			}
			content, err := fs.ReadFile(src, rel)
			if err != nil {
				return err
			}
			if ext == ".html" {
				pages[route] = page{HTML: string(content)}
				return nil
			}
			module, err := compileTemplate(string(content))
			if err != nil {
				return fmt.Errorf("src/%s: %w", rel, err)
			}
			endpoint := fmt.Sprintf("/reet-ssr/%x", sha256.Sum256([]byte(route)))
			pages[route] = page{Endpoint: endpoint}
			dest = filepath.Join(stage, "functions", filepath.FromSlash(endpoint[1:])+".js")
			if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return err
			}
			return os.WriteFile(dest, []byte(module), 0644)
		}
		if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		input, err := src.Open(rel)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.Create(dest)
		if err != nil {
			return err
		}
		_, err = io.Copy(output, input)
		closeErr := output.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
	if err != nil {
		return err
	}
	routes, _ := json.Marshal(pages)
	shell := `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>` + html.EscapeString(cfg.Title) + `</title></head><body><script type="application/json" id="reet-pages">` + string(routes) + `</script><script>` + router + `</script></body></html>`
	if err = os.WriteFile(filepath.Join(stage, "out", "index.html"), []byte(shell), 0644); err != nil {
		return err
	}
	if err = writePageRoutes(stage); err != nil {
		return err
	}
	if err = publish(root, stage); err != nil {
		return err
	}
	fmt.Printf("已构建 %d 条路由 → out/\n", len(pages))
	return nil
}

func writePageRoutes(stage string) error {
	manifest := filepath.Join(stage, "out", "_routes.json")
	// The asset copy step already installed any user-supplied src/_routes.json.
	if _, err := os.Stat(manifest); !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(manifest, []byte(`{
  "version": 1,
  "include": ["/*"],
  "exclude": ["/", "/index.html"]
}
`), 0644)
}

// Keep old outputs until both replacements have been installed.
func publish(root, stage string) error {
	var undo []func() error
	rollback := func(cause error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			if err := undo[i](); err != nil {
				return fmt.Errorf("%v；恢复输出时出错：%w", cause, err)
			}
		}
		return cause
	}
	for _, name := range []string{"out", "functions"} {
		target := filepath.Join(root, name)
		backup := filepath.Join(stage, "old-"+name)
		if info, err := os.Lstat(target); err == nil {
			if !info.IsDir() {
				return rollback(fmt.Errorf("%s 不是目录", target))
			}
			if err = os.Rename(target, backup); err != nil {
				return rollback(err)
			}
			undo = append(undo, func() error { return os.Rename(backup, target) })
		} else if !os.IsNotExist(err) {
			return rollback(err)
		}
		fresh := filepath.Join(stage, name)
		if err := os.Rename(fresh, target); err != nil {
			return rollback(err)
		}
		undo = append(undo, func() error { return os.Rename(target, fresh) })
	}
	return nil
}
