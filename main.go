package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type config struct {
	PageTransition *transitionConfig `json:"pageTransition,omitempty"`
	Name           string            `json:"name"`
	Title          string            `json:"title"`
	ExcludeRoutes  []string          `json:"excludeRoutes"`
}

type transitionConfig struct {
	Enabled bool   `json:"enabled"`
	Color   string `json:"color,omitempty"`
}

const usage = "reet " + currentVersion + "\nreet init [目录] | build | dev [Wrangler 参数] | deploy [Wrangler 参数] | --version"

var projectName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,56}[a-z0-9])?$`)

func main() {
	checked := make(chan struct{})
	go func() {
		checkUpdate(latestURL, os.Stderr)
		close(checked)
	}()
	err := run(os.Args[1:])
	<-checked
	if err != nil {
		fmt.Fprintln(os.Stderr, "reet:", err)
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(usage)
		return nil
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Println("reet", currentVersion)
		return nil
	case "init":
		if len(args) > 2 {
			return errors.New(usage)
		}
		dir := "."
		if len(args) == 2 {
			dir = args[1]
		}
		return initialize(dir, os.Stdin)
	case "build", "dev", "deploy":
		var initial sourceState
		if args[0] == "dev" {
			var err error
			initial, err = scanSources("src")
			if err != nil {
				return err
			}
		}
		if args[0] == "build" && len(args) > 1 {
			return errors.New(usage)
		}
		if err := build("."); err != nil {
			return err
		}
		if args[0] == "build" {
			return nil
		}
		exe, err := exec.LookPath("wrangler")
		if err != nil {
			return errors.New("找不到 wrangler，请先安装：npm install -g wrangler")
		}
		cmd := exec.Command(exe, append([]string{"pages", args[0], "out"}, args[1:]...)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if args[0] == "dev" {
			return runWatching(cmd, initial)
		}
		return cmd.Run()
	default:
		return errors.New(usage)
	}
}

func initialize(dir string, in io.Reader) error {
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for _, name := range []string{"reet.json", "wrangler.toml", "src/index.html", "src/time.htmlj", "out", "functions"} {
		_, err := os.Lstat(filepath.Join(root, name))
		if err == nil {
			return fmt.Errorf("目标已存在：%s", name)
		}
		if !os.IsNotExist(err) {
			return err
		}
	}
	scanner := bufio.NewScanner(in)
	ask := func(label, def string) (string, error) {
		fmt.Printf("%s [%s]: ", label, def)
		if !scanner.Scan() && scanner.Err() != nil {
			return "", scanner.Err()
		}
		if value := strings.TrimSpace(scanner.Text()); value != "" {
			return value, nil
		}
		return def, nil
	}
	def := strings.ToLower(filepath.Base(root))
	if !projectName.MatchString(def) {
		def = "reet-site"
	}
	name, err := ask("Pages 项目名", def)
	if err != nil {
		return err
	}
	if !projectName.MatchString(name) {
		return errors.New("项目名须为 1–58 个小写字母、数字或连字符，首尾不能是连字符")
	}
	title, err := ask("站点标题", name)
	if err != nil {
		return err
	}
	settings, _ := json.MarshalIndent(config{Name: name, Title: title, ExcludeRoutes: []string{}}, "", "  ")
	for _, sub := range []string{"src/functions", "out"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0755); err != nil {
			return err
		}
	}
	files := map[string]string{
		"reet.json":      string(settings) + "\n",
		"wrangler.toml":  fmt.Sprintf("name = %q\ncompatibility_date = \"2025-06-01\"\npages_build_output_dir = \"./out\"\n", name),
		"src/index.html": "<main><h1>" + html.EscapeString(title) + "</h1><a href=\"#/time\">查看服务器时间</a></main>\n",
		"src/time.htmlj": "<main><h1>服务器时间</h1><time>{new Date().toISOString()}</time><p><a href=\"#/\">首页</a></p></main>\n",
	}
	for path, data := range files {
		f, err := os.OpenFile(filepath.Join(root, path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	fmt.Println("项目已创建：", root)
	return nil
}
