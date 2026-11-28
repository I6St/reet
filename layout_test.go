package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayoutAndDirectPages(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"reet.json":               `{"name":"test","excludeRoutes":["docs","raw/*"]}`,
		"src/docs/layout.htmlj":   `{#if url.searchParams.has("show")}<main>[[children]]</main>{:else}hidden{/if}`,
		"src/docs/view.html":      `{literal}`,
		"src/docs/sub/index.html": "NestedSPA",
		"src/raw/sub/index.html":  "Standalone",
		"src/raw/sub/layout.html": "<article>[[children]]</article>",
		"src/raw/sub/time.htmlj":  `{#if true}{#if false}{missing.value}{:else if url.searchParams.has("first")}first{:else if await Promise.resolve(url.searchParams.has("second"))}second{:else}{2+2}{/if}{/if}`,
	}
	for file, data := range files {
		dest := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := build(root); err != nil {
		t.Fatal(err)
	}
	read := func(file string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	shell := read("out/index.html")
	if !strings.Contains(shell, "NestedSPA") || strings.Contains(shell, "/docs/view") || strings.Contains(shell, "Standalone") || strings.Contains(shell, "/layout") {
		t.Fatal("incorrect SPA routes")
	}
	if got := read("out/raw/sub/index.html"); got != "<article>Standalone</article>" {
		t.Fatal(got)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required for function runtime test")
	}
	for _, tc := range []struct{ file, query, want string }{
		{"functions/docs/view.js", "", "hidden"}, {"functions/docs/view.js", "?show", "<main>{literal}</main>"},
		{"functions/raw/sub/time.js", "", "<article>4</article>"},
		{"functions/raw/sub/time.js", "?first&second", "<article>first</article>"},
		{"functions/raw/sub/time.js", "?second", "<article>second</article>"},
	} {
		cmd := exec.Command(node, "--input-type=module", "-", tc.query, tc.want)
		cmd.Stdin = strings.NewReader(read(tc.file) + `
const r=await onRequest({request:new Request("https://example.test/"+process.argv[2])});
const text=await r.text();if(text!==process.argv[3])throw Error(text);`)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s: %v %s", tc.file, e, out)
		}
	}
}

func TestMisplacedElseIf(t *testing.T) {
	for _, source := range []string{"{:else if true}x{/if}", "{#if true}x{:else}y{:else if true}z{/if}"} {
		if _, err := compileFragments([]fragment{{source, true, "example.htmlj"}}); err == nil {
			t.Errorf("accepted misplaced branch in %q", source)
		}
	}
}
