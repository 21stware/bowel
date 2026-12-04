// Draws the skin gallery from /skins/index.json (internal/skingallery's
// Index, published by .github/workflows/pages.yml). The page's own words
// are in index.html; the few this script writes are below, per language.
(function () {
  "use strict";
  var LANG = { "zh-CN": "zh", "zh-TW": "zh-Hant", en: "en", ja: "ja" }[document.documentElement.lang] || "en";
  var WORDS = {
    zh: { fail: "读不到皮肤库，稍后再试。", empty: "皮肤库里还没有皮肤。", all: "全部", zip: "下载 zip", source: "skin.json", needs: "需要 Bowel {v} 或更新", by: "作者 {a}", dark: "只有深色", light: "只有浅色", noPreview: "还没有预览", views: { app: "应用", "app-map": "应用 · 地图", window: "窗口纹理", map: "地图纹理", card: "卡片纹理" } },
    "zh-Hant": { fail: "讀不到主題庫，請稍後再試。", empty: "主題庫裡還沒有主題。", all: "全部", zip: "下載 zip", source: "skin.json", needs: "需要 Bowel {v} 或更新", by: "作者 {a}", dark: "只有深色", light: "只有淺色", noPreview: "還沒有預覽", views: { app: "App", "app-map": "App · 地圖", window: "視窗紋理", map: "地圖紋理", card: "卡片紋理" } },
    en: { fail: "Couldn't read the gallery. Try again later.", empty: "The gallery has no skins yet.", all: "All", zip: "Download zip", source: "skin.json", needs: "Needs Bowel {v} or later", by: "By {a}", dark: "Dark only", light: "Light only", noPreview: "No preview yet", views: { app: "App", "app-map": "App · map", window: "Window texture", map: "Map texture", card: "Card texture" } },
    ja: { fail: "ギャラリーを読み込めません。しばらくしてからもう一度お試しください。", empty: "ギャラリーにはまだスキンがありません。", all: "すべて", zip: "zip をダウンロード", source: "skin.json", needs: "Bowel {v} 以降が必要", by: "作者 {a}", dark: "ダークのみ", light: "ライトのみ", noPreview: "プレビューはまだありません", views: { app: "アプリ", "app-map": "アプリ · 地図", window: "ウィンドウの質感", map: "地図の質感", card: "カードの質感" } }
  }[LANG];
  var BASE = "/skins/";
  var SOURCE = "https://github.com/21stware/bowel/blob/main/skins/";

  var status = document.querySelector(".gallery-status");
  var grid = document.querySelector(".gallery-grid");
  var tagsBox = document.querySelector(".gallery-tags");
  var look = matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  var tag = "";
  var packs = [];

  function text(m) {
    if (!m) return "";
    return m[LANG] || m.en || m.zh || "";
  }
  function el(name, cls, txt) {
    var e = document.createElement(name);
    if (cls) e.className = cls;
    if (txt != null) e.textContent = txt;
    return e;
  }
  function say(s) {
    status.textContent = s;
    status.hidden = false;
    grid.hidden = true;
  }

  // The surfaces CI renders (internal/skingallery.PreviewNames): the app
  // wearing the pack is the cover; the rest are a closer look.
  var SURFACES = ["app", "app-map", "window", "map", "card"];

  function ref(p, surface) {
    var other = look === "dark" ? "light" : "dark";
    var r = p.previews && (p.previews[surface + "-" + look] || p.previews[surface + "-" + other]);
    return r ? new URL(r, location.origin + BASE).href : "";
  }

  // The cover, as Entry.Cover picks it: the app, else an older index's window.
  function preview(p) {
    return ref(p, "app") || ref(p, "window");
  }

  function card(p) {
    var c = el("article", "gallery-card");
    c.id = p.id;
    c.style.setProperty("--a", p.accent || "var(--accent)");
    var shot = el("div", "gallery-shot");
    var src = preview(p);
    if (src) {
      var img = el("img");
      img.src = src;
      img.alt = "";
      img.loading = "lazy";
      img.decoding = "async";
      shot.appendChild(img);
    } else {
      shot.appendChild(el("span", "gallery-noshot", WORDS.noPreview));
    }
    c.appendChild(shot);
    var views = SURFACES.filter(function (s) { return ref(p, s); });
    if (src && views.length > 1) {
      var strip = el("div", "gallery-views");
      views.forEach(function (s) {
        var b = el("button");
        b.type = "button";
        b.title = WORDS.views[s];
        b.setAttribute("aria-label", WORDS.views[s]);
        b.setAttribute("aria-pressed", String(ref(p, s) === src));
        var t = el("img");
        t.src = ref(p, s);
        t.alt = "";
        t.loading = "lazy";
        t.decoding = "async";
        b.appendChild(t);
        b.addEventListener("click", function () {
          shot.querySelector("img").src = ref(p, s);
          strip.querySelectorAll("button").forEach(function (x) { x.setAttribute("aria-pressed", String(x === b)); });
        });
        strip.appendChild(b);
      });
      c.appendChild(strip);
    }
    var head = el("div", "gallery-name");
    head.appendChild(el("i"));
    head.appendChild(el("h3", "", text(p.names)));
    head.appendChild(el("span", "gallery-ver", "v" + p.version));
    c.appendChild(head);
    var note = text(p.notes);
    if (note) c.appendChild(el("p", "gallery-note", note));
    var meta = el("p", "gallery-meta");
    var bits = [];
    if (p.author) bits.push(WORDS.by.replace("{a}", p.author));
    if (p.dark && !p.light) bits.push(WORDS.dark);
    if (p.light && !p.dark) bits.push(WORDS.light);
    if (p.minApp) bits.push(WORDS.needs.replace("{v}", p.minApp));
    meta.textContent = bits.join(" · ");
    c.appendChild(meta);
    if (p.tags && p.tags.length) {
      var t = el("p", "gallery-cardtags");
      p.tags.forEach(function (x) { t.appendChild(el("span", "", x)); });
      c.appendChild(t);
    }
    var links = el("p", "gallery-actions");
    var zip = el("a", "btn ghost", WORDS.zip);
    zip.href = new URL(p.zip, location.origin + BASE).href;
    zip.setAttribute("download", "");
    links.appendChild(zip);
    var srcLink = el("a", "gallery-src", WORDS.source);
    srcLink.href = SOURCE + encodeURIComponent(p.id) + "/skin.json";
    links.appendChild(srcLink);
    c.appendChild(links);
    return c;
  }

  function draw() {
    grid.textContent = "";
    var shown = packs.filter(function (p) { return !tag || (p.tags || []).indexOf(tag) >= 0; });
    shown.forEach(function (p) { grid.appendChild(card(p)); });
    status.hidden = true;
    grid.hidden = false;
  }

  function drawTags() {
    var all = {};
    packs.forEach(function (p) { (p.tags || []).forEach(function (t) { all[t] = (all[t] || 0) + 1; }); });
    var names = Object.keys(all).sort(function (a, b) { return all[b] - all[a] || (a < b ? -1 : 1); });
    tagsBox.textContent = "";
    [""].concat(names).forEach(function (t) {
      var b = el("button", "", t || WORDS.all);
      b.type = "button";
      b.setAttribute("aria-pressed", String(t === tag));
      b.addEventListener("click", function () {
        tag = t;
        tagsBox.querySelectorAll("button").forEach(function (x) { x.setAttribute("aria-pressed", String(x === b)); });
        draw();
      });
      tagsBox.appendChild(b);
    });
  }

  document.querySelectorAll(".gallery-look button").forEach(function (b) {
    b.setAttribute("aria-pressed", String(b.dataset.look === look));
    b.addEventListener("click", function () {
      look = b.dataset.look;
      document.querySelectorAll(".gallery-look button").forEach(function (x) { x.setAttribute("aria-pressed", String(x === b)); });
      if (packs.length) draw();
    });
  });

  fetch(BASE + "index.json", { cache: "no-cache" })
    .then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
    .then(function (idx) {
      packs = (idx.packs || []).filter(function (p) { return /^[a-z0-9][a-z0-9-]{0,30}[a-z0-9]$/.test(p.id); });
      if (!packs.length) return say(WORDS.empty);
      drawTags();
      draw();
      if (location.hash) {
        var t = document.getElementById(location.hash.slice(1));
        if (t) t.scrollIntoView();
      }
    })
    .catch(function () { say(WORDS.fail); });
})();
