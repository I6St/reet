package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

type fragment struct {
	text    string
	dynamic bool
	file    string
}

func compileFragments(parts []fragment) (string, error) {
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
	var branches []bool // true after the branch's else
	for _, part := range parts {
		if !part.dynamic {
			literal.WriteString(part.text)
			continue
		}
		source := part.text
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
			if strings.HasPrefix(source[i:], "{:else}") {
				if len(branches) == 0 || branches[len(branches)-1] {
					return "", fmt.Errorf("%s: 多余的 {:else}", part.file)
				}
				branches[len(branches)-1] = true
				module.WriteString(" } else {\n")
				i += len("{:else}")
				continue
			}
			if strings.HasPrefix(source[i:], "{/if}") {
				if len(branches) == 0 {
					return "", fmt.Errorf("%s: 多余的 {/if}", part.file)
				}
				branches = branches[:len(branches)-1]
				module.WriteString(" }\n")
				i += len("{/if}")
				continue
			}
			conditional := strings.HasPrefix(source[i:], "{#if ")
			elseIf := strings.HasPrefix(source[i:], "{:else if ")
			start := i + 1
			if conditional {
				start = i + len("{#if ")
			} else if elseIf {
				if len(branches) == 0 || branches[len(branches)-1] {
					return "", fmt.Errorf("%s: 第 %d 行的 {:else if} 必须位于 {#if} 之后、{:else} 之前", part.file, 1+strings.Count(source[:i], "\n"))
				}
				start = i + len("{:else if ")
			}
			// Let the JS parser distinguish closing delimiters from braces inside
			// strings, regular expressions, nested objects, and template literals.
			end := start
			for {
				offset := strings.IndexByte(source[end:], '}')
				if offset < 0 {
					return "", fmt.Errorf("%s: 第 %d 行的表达式缺少右括号或语法无效", part.file, 1+strings.Count(source[:i], "\n"))
				}
				end += offset
				expr := source[start:end]
				statement := " html += escapeHTML(await (\n" + expr + "\n));\n"
				parsed := api.Transform("async function render(){\n"+statement+"}", api.TransformOptions{Loader: api.LoaderJS})
				if len(parsed.Errors) == 0 {
					if conditional {
						module.WriteString(" if (await (\n" + expr + "\n)) {\n")
						branches = append(branches, false)
					} else if elseIf {
						module.WriteString(" } else if (await (\n" + expr + "\n)) {\n")
					} else {
						module.WriteString(statement)
					}
					i = end + 1
					break
				}
				end++
			}
		}
	}
	if len(branches) > 0 {
		return "", fmt.Errorf("条件块缺少 {/if}")
	}
	flush()
	module.WriteString(` return new Response(html, {headers: {"Content-Type":"text/html; charset=utf-8","Cache-Control":"no-store"}});
}`)
	return module.String(), nil
}
