package main

import (
	"crypto/rand"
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
	return buildWithPublisher(root, publish)
}

func buildWithPublisher(root string, publish func(string, string) error) error {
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
	directPages := map[string]string{}
	for _, rule := range cfg.ExcludeRoutes {
		dir := ruleDir(rule)
		if rule == "" || !fs.ValidPath(dir) || strings.ContainsAny(dir, "*\\:") || strings.HasPrefix(rule, "/") {
			return fmt.Errorf("无效的 excludeRoutes 目录：%q", rule)
		}
	}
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
			if path.Base(rel) == "layout.html" || path.Base(rel) == "layout.htmlj" {
				return nil
			}
			route := "/" + strings.TrimSuffix(rel, path.Ext(rel))
			if path.Base(route) == "index" {
				route = path.Dir(route)
			}
			direct := excluded(cfg.ExcludeRoutes, path.Dir(rel))
			if direct && (route == "/reet-ssr" || strings.HasPrefix(route, "/reet-ssr/")) {
				return fmt.Errorf("直接路由 %s 与 SSR 保留路径冲突", route)
			}
			if _, exists := pages[route]; exists && !direct {
				return fmt.Errorf("路由重复：%s（src/%s）", route, rel)
			}
			if direct {
				if prev, ok := directPages[route]; ok {
					return fmt.Errorf("直接路由重复：%s 和 %s", prev, rel)
				}
				directPages[route] = rel
			}
			content, err := fs.ReadFile(src, rel)
			if err != nil {
				return err
			}
			parts, err := pageFragments(src, fragment{string(content), ext == ".htmlj", rel})
			if err != nil {
				return err
			}
			var markup strings.Builder
			dynamic := false
			for _, p := range parts {
				dynamic = dynamic || p.dynamic
				markup.WriteString(p.text)
			}
			if !dynamic {
				if direct {
					return writeOutput(dest, markup.String())
				}
				pages[route] = page{HTML: markup.String()}
				return nil
			}
			module, err := compileFragments(parts)
			if err != nil {
				return fmt.Errorf("src/%s: %w", rel, err)
			}
			endpoint := fmt.Sprintf("/reet-ssr/%x", sha256.Sum256([]byte(route)))
			if direct {
				base := strings.TrimSuffix(rel, path.Ext(rel))
				for _, suffix := range []string{".js", ".ts"} {
					if _, e := fs.Stat(src, "functions/"+base+suffix); e == nil {
						return fmt.Errorf("src/%s 与手写函数 functions/%s%s 冲突", rel, base, suffix)
					}
				}
				dest = filepath.Join(stage, "functions", filepath.FromSlash(base)+".js")
			} else {
				pages[route] = page{Endpoint: endpoint}
				dest = filepath.Join(stage, "functions", filepath.FromSlash(endpoint[1:])+".js")
			}
			return writeOutput(dest, module)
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
	moduleDir := filepath.Join(stage, "out", "_reet")
	if err := os.Mkdir(moduleDir, 0755); err != nil {
		return fmt.Errorf("生成页面模块目录 _reet: %w", err)
	}
	index := make(map[string]string, len(pages))
	for route, p := range pages {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		name := fmt.Sprintf("%x.js", id)
		payload, _ := json.Marshal(p)
		if err := os.WriteFile(filepath.Join(moduleDir, name), []byte("export default "+string(payload)+";\n"), 0644); err != nil {
			return err
		}
		index[route] = "./" + name
	}
	routes, _ := json.Marshal(index)
	options, _ := json.Marshal(cfg.PageTransition)
	boot := "const pages = " + string(routes) + ";\nconst options = " + string(options) + ";\n" + router
	if err := os.WriteFile(filepath.Join(moduleDir, "router.js"), []byte(boot), 0644); err != nil {
		return err
	}
	shell := `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>` + html.EscapeString(cfg.Title) + `</title></head><body><script type="module" src="/_reet/router.js"></script></body></html>`
	entry := "index.html"
	if _, ok := directPages["/"]; ok {
		entry = "reet-spa.html"
	}
	if entry == "reet-spa.html" && directPages["/reet-spa"] != "" {
		return fmt.Errorf("reet-spa.html 与独立页面冲突")
	}
	if err = os.WriteFile(filepath.Join(stage, "out", entry), []byte(shell), 0644); err != nil {
		return err
	}
	if err = writePageRoutes(stage, entry); err != nil {
		return err
	}
	if err = publish(root, stage); err != nil {
		return err
	}
	fmt.Printf("已构建 %d 条路由 → out/\n", len(pages))
	return nil
}

func writePageRoutes(stage, entry string) error {
	manifest := filepath.Join(stage, "out", "_routes.json")
	// The asset copy step already installed any user-supplied src/_routes.json.
	if _, err := os.Stat(manifest); !os.IsNotExist(err) {
		return err
	}
	exclude := `["/", "/index.html"]`
	if entry != "index.html" {
		exclude = `["/reet-spa", "/reet-spa.html"]`
	}
	return os.WriteFile(manifest, []byte(`{
  "version": 1,
  "include": ["/*"],
  "exclude": `+exclude+`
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
