package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Live builds preserve directory handles held by Wrangler. Install new modules
// before the router that references them, then retire obsolete files.
func publishLive(root, stage string) (err error) {
	var undo []func() error
	defer func() {
		if err != nil {
			for i := len(undo) - 1; i >= 0; i-- {
				err = errors.Join(err, undo[i]())
			}
		}
	}()
	var late, stale []string
	backup := func(rel string) error {
		dest := filepath.Join(root, rel)
		saved := filepath.Join(stage, "previous", rel)
		if err := os.MkdirAll(filepath.Dir(saved), 0755); err != nil {
			return err
		}
		if err := os.Rename(dest, saved); err != nil {
			return err
		}
		undo = append(undo, func() error { return os.Rename(saved, dest) })
		return nil
	}
	install := func(rel string) error {
		fresh, dest := filepath.Join(stage, rel), filepath.Join(root, rel)
		info, err := os.Lstat(dest)
		if err == nil {
			if info.Mode().IsRegular() {
				prev, err := os.ReadFile(dest)
				if err != nil {
					return err
				}
				next, err := os.ReadFile(fresh)
				if err != nil {
					return err
				}
				if bytes.Equal(prev, next) {
					return nil
				}
			}
			if err := backup(rel); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.Rename(fresh, dest); err != nil {
			return err
		}
		undo = append(undo, func() error { return os.Remove(dest) })
		return nil
	}
	for _, name := range []string{"functions", "out"} {
		expected := map[string]bool{}
		err := fs.WalkDir(os.DirFS(filepath.Join(stage, name)), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel := filepath.Join(name, filepath.FromSlash(path))
			expected[rel] = true
			if d.IsDir() {
				dest := filepath.Join(root, rel)
				info, err := os.Lstat(dest)
				if err == nil {
					if info.IsDir() {
						return nil
					}
					if rel == name {
						return fmt.Errorf("%s 不是输出目录", dest)
					}
					if err := backup(rel); err != nil {
						return err
					}
				} else if !errors.Is(err, fs.ErrNotExist) {
					return err
				}
				if err := os.Mkdir(dest, 0755); err != nil {
					return err
				}
				undo = append(undo, func() error { return os.Remove(dest) })
				return nil
			}
			if name == "out" && (path == "_reet/router.js" || path == "index.html" || path == "reet-spa.html") {
				late = append(late, rel)
				return nil
			}
			return install(rel)
		})
		if err != nil {
			return err
		}
		err = fs.WalkDir(os.DirFS(filepath.Join(root, name)), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel := filepath.Join(name, filepath.FromSlash(path))
			if !expected[rel] && !d.IsDir() {
				stale = append(stale, rel)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, rel := range late {
		if err := install(rel); err != nil {
			return err
		}
	}
	for _, rel := range stale {
		if err := backup(rel); err != nil {
			return err
		}
	}
	return nil
}
