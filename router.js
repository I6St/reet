(() => {
  const pages = JSON.parse(document.getElementById("reet-pages").textContent);
  const siteTitle = document.title;
  let pending;

  function mount(markup) {
    const frame = document.createElement("iframe");
    frame.title = siteTitle || "页面";
    frame.style.cssText = "position:fixed;inset:0;width:100%;height:100%;border:0";
    document.body.replaceChildren(frame);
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
        location.hash = url.hash;
      }
    });
    doc.addEventListener("DOMContentLoaded", () => {
      document.title = doc.title || siteTitle;
      frame.title = document.title || "页面";
    }, {once: true});
    doc.write("<!doctype html>" + markup);
    doc.close();
  }

  async function render() {
    pending?.abort();
    const request = pending = new AbortController();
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
      if (!request.signal.aborted && hash === location.hash.slice(1)) mount(markup);
    } catch (error) {
      if (!request.signal.aborted) {
        document.title = siteTitle;
        document.body.textContent = error.message;
      }
    }
  }
  window.addEventListener("hashchange", render);
  render();
})();
