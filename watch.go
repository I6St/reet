package main

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type sourceStamp struct {
	size     int64
	modified time.Time
	mode     fs.FileMode
}

type sourceState map[string]sourceStamp

func scanSources(src string) (sourceState, error) {
	files := sourceState{}
	err := filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files[path] = sourceStamp{info.Size(), info.ModTime(), info.Mode()}
		return nil
	})
	return files, err
}

func runWatching(cmd *exec.Cmd, initial sourceState) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	fmt.Fprintln(os.Stderr, "reet dev: 正在监听 src/ …")
	go func() {
		defer close(done)
		watchSources(ctx, "src", initial, 250*time.Millisecond, func() error { return buildWithPublisher(".", publishLive) })
	}()
	err := cmd.Wait()
	cancel()
	<-done
	return err
}

func watchSources(ctx context.Context, src string, previous sourceState, interval time.Duration, rebuild func() error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	dirty := false
	lastError := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		current, err := scanSources(src)
		if err != nil {
			if msg := err.Error(); msg != lastError {
				fmt.Fprintln(os.Stderr, "reet dev:", err)
				lastError = msg
			}
			continue
		}
		lastError = ""
		if !maps.Equal(previous, current) {
			previous = current
			dirty = true
			continue
		}
		// Wait for one unchanged scan to coalesce editor saves and renames.
		if dirty {
			dirty = false
			if err := rebuild(); err != nil {
				fmt.Fprintln(os.Stderr, "reet dev: 构建失败，继续监听：", err)
			}
		}
	}
}
