(() => {
  const pages = JSON.parse(document.getElementById("reet-pages").textContent);
  const siteTitle = document.title;
  const options = JSON.parse(document.getElementById("reet-transition").textContent);
  let visible;
  let pending;
  let renderedURL;

  function showProgress() {
    const bar = document.createElement("div");
    bar.setAttribute("role", "progressbar");
    bar.setAttribute("aria-label", "正在加载页面");
    bar.style.cssText = "position:fixed;inset:0 0 auto;height:3px;z-index:2147483647;pointer-events:none;transform-origin:left;background-color:#2563eb";
    if (options.color) bar.style.backgroundColor = options.color;
    document.body.append(bar);
    bar.animate([{transform:"scaleX(.05)"}, {transform:"scaleX(.92)"}],
      {duration:Math.max(options.delayMs ?? 300, 500), easing:"ease-out", fill:"forwards"});
    return bar;
  }

  function mount(markup, transition, signal) {
    const frame = document.createElement("iframe");
    frame.title = siteTitle || "页面";
    frame.style.cssText = "position:fixed;inset:0;width:100%;height:100%;border:0";
    if (transition) frame.style.visibility = "hidden";
    document.body.append(frame);
    const discard = () => frame.remove();
    signal.addEventListener("abort", discard, {once:true});
    const doc = frame.contentDocument;
    doc.open();
    doc.addEventListener("click", event => {
      const link = event.target.closest?.("a[href]");
      if (!link || event.defaultPrevented || event.button !== 0 || event.ctrlKey ||
          event.metaKey || event.shiftKey || event.altKey || link.hasAttribute("download") ||
          (link.target && link.target !== "_self")) return;
      const url = new URL(link.href, location.href);
      if (url.origin === location.origin && url.pathname === location.pathname &&
          url.search === location.search && url.hash.startsWith("#/")) {
        event.preventDefault();
        if (url.hash !== location.hash) {
          history.pushState(null, "", url.hash);
          render();
        }
      }
    });
    const reveal = () => {
      if (signal.aborted) return;
      signal.removeEventListener("abort", discard);
      visible?.remove();
      visible = frame;
      frame.style.visibility = "";
      document.title = doc.title || siteTitle;
      frame.title = document.title || "页面";
      transition?.remove();
    };
    if (transition) {
      frame.contentWindow.addEventListener("load", () => {
        const timer = setTimeout(reveal, options.delayMs ?? 300);
        signal.addEventListener("abort", () => clearTimeout(timer), {once:true});
      }, {once:true});
    } else {
      reveal();
      doc.addEventListener("DOMContentLoaded", () => {
        if (visible === frame) document.title = frame.title = doc.title || siteTitle;
      }, {once:true});
    }
    doc.write("<!doctype html>" + markup);
    doc.close();
  }

  async function render() {
    // A history traversal may fire both popstate and hashchange.
    if (renderedURL === location.href) return;
    renderedURL = location.href;
    pending?.abort();
    const request = pending = new AbortController();
    if (!visible) document.body.replaceChildren();
    const transition = options?.enabled ? showProgress() : null;
    if (transition) request.signal.addEventListener("abort", () => transition.remove(), {once:true});
    try {
      const hash = location.hash.slice(1);
      const split = hash.indexOf("?");
      const pathname = split < 0 ? hash : hash.slice(0, split);
      const route = "/" + decodeURIComponent(pathname).replace(/^\/+|\/+$/g, "");
      const page = pages[route] ?? pages["/404"];
      if (!page) throw new Error("404 · 页面不存在");
      let markup = page.html || "";
      if (page.endpoint) {
        const response = await fetch(page.endpoint + (split < 0 ? location.search : hash.slice(split)), {signal: request.signal});
        if (!response.ok) throw new Error("页面加载失败（HTTP " + response.status + "）");
        markup = await response.text();
      }
      if (!request.signal.aborted && hash === location.hash.slice(1)) mount(markup, transition, request.signal);
    } catch (error) {
      if (!request.signal.aborted) {
        request.abort();
        visible = null;
        document.title = siteTitle;
        document.body.textContent = error.message;
      }
    }
  }
  window.addEventListener("popstate", render);
  window.addEventListener("hashchange", render);
  render();
})();
