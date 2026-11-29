# reet

[文档](https://reet-docs.pages.dev)

用 Go 构建 Cloudflare Pages 站点。静态页面共用一个 HTML 入口，动态页面在 Pages Functions 中按请求渲染。

## 开始使用

在本仓库运行 `go install .`（Go 1.23 或更高版本），并把 Go 的安装目录加入 PATH。开发和发布命令需要 PATH 中有 Wrangler，可用 `npm install -g wrangler` 安装。

```sh
reet init my-site
cd my-site
reet dev
```

向导会询问 Pages 项目名和站点标题，回车使用默认值。`reet init` 也可在当前目录初始化。首页链接到 `#/time`，可直接检查服务器时间。

| 命令 | 用途 |
| --- | --- |
| `reet build` | 在本地构建静态入口、资源和函数 |
| `reet dev --port 8788` | 启动 Wrangler 并递归监听 src/，文件新增、修改、重命名或删除后自动重新构建 |
| `reet deploy` | 构建后调用 Wrangler 发布，首次使用先配置 Cloudflare 凭据 |

```text
reet.json             项目名和站点标题
wrangler.toml         Pages 项目配置，可添加绑定
src/index.html        #/
src/time.htmlj        #/time
src/functions/        手写 Pages Functions
out/                  构建生成的 index.html 和静态资源
functions/            构建生成的手写函数副本和 SSR 模块
```

构建会整体替换 `out/` 和根目录的 `functions/`。请把源文件放在 `src/` 中。子目录按路径生成路由，例如 `src/docs/index.html` 对应 `#/docs`，`src/docs/help.html` 对应 `#/docs/help`。页面间使用 hash 链接，图片、样式表等使用站点根路径，例如 `/assets/site.css`。在 `src/functions/` 中保留 `reet-ssr/` 给生成器使用。

## 自定义 404 页面

在 `src/404.html` 和 `src/404.htmlj` 中任选一种创建。访问不存在的 hash 路由时，前者直接显示静态内容，后者通过 Pages Function 渲染。地址栏保留原始路由，可在错误页中用 `<a href="#/">返回首页</a>` 提供导航。没有自定义页面时显示默认 404 提示。

## 页面切换进度条

在 `reet.json` 中添加 `"pageTransition": {"enabled": true, "color": "#2563eb"}`，再重新构建。进度条默认关闭，启用时默认蓝色。首次访问时在空白页显示进度条；后续导航时保持当前页可见。目标 iframe 触发 `load` 时立即显示并移除进度条。旧配置的 `delayMs` 会被忽略。

SPA 入口通过 ES 模块加载 `out/_reet/router.js`。每个 SPA 页面在同一目录中单独生成一个随机命名的 JS 模块，按路由加载。HTMLJ 页面模块引用服务端渲染地址。部署时需一起发布整个 `out/` 目录。

## HTMLJ

### 目录、布局与条件

在 `reet.json` 中添加 `"excludeRoutes": ["docs", "standalone/*"]`。`docs` 只排除直属页面，`standalone/*` 包含该目录及所有子目录。路径以 `src/` 为起点。排除目录的静态页面生成到 `out/` 的对应位置；例如 `src/standalone/time.htmlj` 生成 `functions/standalone/time.js`，通过 `/standalone/time` 直接访问。使用 `.` 表示根目录，`*` 表示全部目录。如果根首页独立发布，其他 SPA 页面从 `/reet-spa.html#/` 进入。

同一目录可放一个 `layout.html` 或 `layout.htmlj`，其中写一个 `[[children]]`。同级页面的内容将插入该位置，子目录可使用自己的布局。页面和布局中只要有一个是 HTMLJ，就在服务端渲染；普通 HTML 中的大括号保持原样。

HTMLJ 的条件块支持嵌套。可在 `{#if 条件}` 后连续使用多个 `{:else if 条件}`，只渲染首个命中的分支。最后的 `{:else}` 可省略。

```html
<main>
  {#if url.searchParams.has("preview")}
    [[children]]
  {:else if url.searchParams.has("draft")}
    <p>草稿待确认。</p>
  {:else}
    <p>预览尚未开启。</p>
  {/if}
</main>
```

例如在 `src/hello.htmlj` 中写入以下内容，访问 `#/hello?name=小明`。

```html
<h1>你好，{url.searchParams.get("name") ?? "访客"}</h1>
<time datetime="{new Date().toISOString()}">{new Date().toUTCString()}</time>
```

表达式可访问 `context`、`request`、`env`、`params`、`data` 和 `url`，支持 `await`。结果经过 HTML 转义，适合正文和带引号的 HTML 属性。请为脚本、CSS 或 URL 等上下文自行选择合适的编码。

模板正文中，`{{` 输出 `{`，`}}` 输出 `}`。例如 `{{name}}` 显示字面文本 `{name}`，而 `{name}` 会求值。原有的 `\{` 和 `\}` 仍然可用。普通 `.html` 无需转义大括号。
