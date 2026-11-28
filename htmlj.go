package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

func compileTemplate(source string) (string, error) {
	var module, literal strings.Builder
	module.WriteString(`const entities = {"&":"&amp;", "<":"&lt;", ">":"&gt;", '"':"&quot;", "'":"&#39;"};
const escapeHTML = value => String(value ?? "").replace(/[&<>"']/g, c => entities[c]);
export async function onRequest(context) {
 const {request, env, params, data} = context;
 const url = new URL(request.url);
 let html = "";
`)
	flush := func() {
		if literal.Len() > 0 {
			quoted, _ := json.Marshal(literal.String())
			fmt.Fprintf(&module, " html += %s;\n", quoted)
			literal.Reset()
		}
	}
	for i := 0; i < len(source); {
		if strings.HasPrefix(source[i:], "{{") || strings.HasPrefix(source[i:], "}}") {
			literal.WriteByte(source[i])
			i += 2
			continue
		}
		if source[i] == '\\' && i+1 < len(source) && (source[i+1] == '{' || source[i+1] == '}') {
			literal.WriteByte(source[i+1])
			i += 2
			continue
		}
		if source[i] != '{' {
			literal.WriteByte(source[i])
			i++
			continue
		}
		flush()
		// Let the JS parser distinguish closing delimiters from braces inside
		// strings, regular expressions, nested objects, and template literals.
		end := i + 1
		for {
			offset := strings.IndexByte(source[end:], '}')
			if offset < 0 {
				return "", fmt.Errorf("第 %d 行的表达式缺少右括号或语法无效", 1+strings.Count(source[:i], "\n"))
			}
			end += offset
			expr := source[i+1 : end]
			statement := " html += escapeHTML(await (\n" + expr + "\n));\n"
			parsed := api.Transform("async function render(){\n"+statement+"}", api.TransformOptions{Loader: api.LoaderJS})
			if len(parsed.Errors) == 0 {
				module.WriteString(statement)
				i = end + 1
				break
			}
			end++
		}
	}
	flush()
	module.WriteString(` return new Response(html, {headers: {"Content-Type":"text/html; charset=utf-8","Cache-Control":"no-store"}});
}`)
	return module.String(), nil
}
