package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func ruleDir(rule string) string {
	dir := strings.TrimSuffix(strings.TrimSuffix(rule, "*"), "/")
	if dir == "" {
		return "."
	}
	return dir
}

func excluded(rules []string, dir string) bool {
	for _, rule := range rules {
		base := ruleDir(rule)
		if dir == base || strings.HasSuffix(rule, "*") && (base == "." || strings.HasPrefix(dir, base+"/")) {
			return true
		}
	}
	return false
}

func pageFragments(src fs.FS, child fragment) ([]fragment, error) {
	parts := []fragment{child}
	var found string
	for _, name := range []string{"layout.html", "layout.htmlj"} {
		file := path.Join(path.Dir(child.file), name)
		content, err := fs.ReadFile(src, file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if found != "" {
			return nil, fmt.Errorf("布局冲突：%s 和 %s", found, file)
		}
		found = file
		before, after, ok := strings.Cut(string(content), "[[children]]")
		if !ok || strings.Contains(after, "[[children]]") {
			return nil, fmt.Errorf("%s 必须恰好包含一个 [[children]]", file)
		}
		dynamic := name == "layout.htmlj"
		parts = []fragment{{before, dynamic, file}, child, {after, dynamic, file}}
	}
	return parts, nil
}

func writeOutput(dest, content string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	return os.WriteFile(dest, []byte(content), 0644)
}
