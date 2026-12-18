// Draws the service packs from /packs/index.json (internal/pack's Index) and
// /packs/contents.json (internal/pack/cmd/packindex), both published by
// .github/workflows/pages.yml. The page's own words are in index.html; the few
// this script writes are below, per language.
//
// Packs are contributed: everything read from one goes in as text, and only
// its https addresses become links.
(function () {
  "use strict";
  var LANG = { "zh-TW": "zh-Hant", ja: "ja", ko: "ko" }[document.documentElement.lang] || "en";
  var WORDS = {
    en: { fail: "Couldn't load the packs. Try again later.", empty: "There are no packs yet.", none: "No pack matches.", all: "All", open: "Open in Bowel", copy: "Copy link", copied: "Copied", noCopy: "Couldn't copy", file: "View file", home: "Website", group: "Route group", needs: "Needs Bowel {v} or later", by: "By {a}", sites: "Sites", apps: "Apps", sets: "Rule sets", more: "Show all {n}", less: "Show fewer", noList: "Couldn't load what this pack contains. View its file instead.",
      nSites: ["{n} site", "{n} sites"], nApps: ["{n} app", "{n} apps"], nSets: ["{n} rule set", "{n} rule sets"], nServices: ["{n} service", "{n} services"] },
    "zh-Hant": { fail: "讀不到服務包，請稍後再試。", empty: "還沒有服務包。", none: "沒有符合的服務包。", all: "全部", open: "在 Bowel 中開啟", copy: "複製連結", copied: "已複製", noCopy: "無法複製", file: "查看檔案", home: "網站", group: "路由組", needs: "需要 Bowel {v} 或更新", by: "作者 {a}", sites: "網站", apps: "App", sets: "規則集", more: "顯示全部 {n} 個", less: "收合", noList: "讀不到這個服務包的內容，請直接查看檔案。",
      nSites: ["{n} 個網站"], nApps: ["{n} 個 App"], nSets: ["{n} 個規則集"], nServices: ["{n} 個服務"] },
    ja: { fail: "パックを読み込めません。しばらくしてからもう一度お試しください。", empty: "パックはまだありません。", none: "一致するパックはありません。", all: "すべて", open: "Bowel で開く", copy: "リンクをコピー", copied: "コピーしました", noCopy: "コピーできません", file: "ファイルを見る", home: "Web サイト", group: "ルートグループ", needs: "Bowel {v} 以降が必要", by: "作者 {a}", sites: "サイト", apps: "アプリ", sets: "ルールセット", more: "{n} 件すべて表示", less: "折りたたむ", noList: "このパックの内容を読み込めません。ファイルをご覧ください。",
      nSites: ["サイト {n}"], nApps: ["アプリ {n}"], nSets: ["ルールセット {n}"], nServices: ["サービス {n}"] },
    ko: { fail: "팩을 불러오지 못했습니다. 잠시 후 다시 시도하세요.", empty: "아직 팩이 없습니다.", none: "일치하는 팩이 없습니다.", all: "전체", open: "Bowel에서 열기", copy: "링크 복사", copied: "복사됨", noCopy: "복사하지 못함", file: "파일 보기", home: "웹사이트", group: "라우트 그룹", needs: "Bowel {v} 이상 필요", by: "만든 사람 {a}", sites: "사이트", apps: "앱", sets: "규칙 세트", more: "{n}개 모두 보기", less: "접기", noList: "이 팩의 내용을 불러오지 못했습니다. 파일을 확인하세요.",
      nSites: ["사이트 {n}개"], nApps: ["앱 {n}개"], nSets: ["규칙 세트 {n}개"], nServices: ["서비스 {n}개"] }
  }[LANG];
  // Tag words as the page's language says them; others show as written.
  var TAGS = {
    en: { ai: "AI", work: "Work", docs: "Docs", design: "Design", chat: "Chat", dev: "Development", games: "Games", social: "Social", media: "Media", video: "Video", music: "Music", news: "News", shopping: "Shopping", finance: "Finance", education: "Education" },
    "zh-Hant": { ai: "AI", work: "工作", docs: "文件", design: "設計", chat: "聊天", dev: "開發", games: "遊戲", social: "社群", media: "影音", video: "影片", music: "音樂", news: "新聞", shopping: "購物", finance: "財經", education: "教育" },
    ja: { ai: "AI", work: "仕事", docs: "ドキュメント", design: "デザイン", chat: "チャット", dev: "開発", games: "ゲーム", social: "SNS", media: "メディア", video: "動画", music: "音楽", news: "ニュース", shopping: "買い物", finance: "金融", education: "教育" },
    ko: { ai: "AI", work: "업무", docs: "문서", design: "디자인", chat: "채팅", dev: "개발", games: "게임", social: "소셜", media: "미디어", video: "동영상", music: "음악", news: "뉴스", shopping: "쇼핑", finance: "금융", education: "교육" }
  }[LANG];
  var PLATFORMS = [["macos", "macOS"], ["windows", "Windows"], ["linux", "Linux"], ["android", "Android"]];
  var BASE = location.origin + "/packs/";
  var ID = /^[a-z0-9][a-z0-9-]{0,30}[a-z0-9]$/;
  // A pack may list 500 sites: a card shows the first few until asked.
  var FEW = 12;
  // With fewer packs than this, all are in sight and a search has no use.
  var SEARCH_FROM = 9;

  var status = document.querySelector(".gallery-status");
  var grid = document.querySelector(".pack-grid");
  var tools = document.querySelector(".gallery-tools");
  var tagsBox = document.querySelector(".gallery-tags");
  var search = document.querySelector(".pack-search");
  var tag = "";
  var packs = [];
  var contents = {};

  function own(o, k) { return Object.prototype.hasOwnProperty.call(o, k) ? o[k] : undefined; }
  // As internal/pack's Text.In falls back: the language, English, Chinese.
  function text(m) { return (m && (m[LANG] || m.en || m.zh)) || ""; }
  function tagName(t) { return own(TAGS, t) || t; }
  function count(forms, n) { return (n === 1 ? forms[0] : forms[forms.length - 1]).replace("{n}", n); }
  function el(name, cls, txt) {
    var e = document.createElement(name);
    if (cls) e.className = cls;
    if (txt != null) e.textContent = txt;
    return e;
  }
  function button(cls, txt, click) {
    var b = el("button", cls, txt);
    b.type = "button";
    b.addEventListener("click", click);
    return b;
  }
  // ref is an address as a URL when it is an https one, else null.
  function https(ref) {
    try {
      var u = new URL(ref);
      return u.protocol === "https:" && !u.username && !u.password ? u : null;
    } catch (e) { return null; }
  }
  function link(cls, txt, href) {
    var a = el("a", cls, txt);
    a.href = href;
    a.rel = "nofollow noopener";
    return a;
  }
  function say(s) {
    status.textContent = s;
    status.hidden = false;
    grid.hidden = true;
  }
  // The address of a pack's published file. On any other host than this site
  // the index would be wrong: such a pack isn't listed.
  function fileOf(p) {
    try {
      var u = new URL(p.file, BASE);
      return u.href.indexOf(BASE + "files/") === 0 ? u.href : "";
    } catch (e) { return ""; }
  }

  // row is a line of what a pack takes: what they are, and each one. Apps
  // have a line for each platform, under one heading.
  function row(dl, name, platform, items) {
    if (name) dl.appendChild(el("dt", "", name));
    var dd = el("dd");
    if (platform) dd.appendChild(el("span", "pack-os", platform));
    items.forEach(function (it, i) {
      it.hidden = items.length > FEW + 3 && i >= FEW;
      dd.appendChild(it);
    });
    if (items.length > FEW + 3) {
      var open = false;
      var more = button("pack-more", WORDS.more.replace("{n}", items.length), function () {
        open = !open;
        items.forEach(function (it, i) { it.hidden = !open && i >= FEW; });
        more.textContent = open ? WORDS.less : WORDS.more.replace("{n}", items.length);
        more.setAttribute("aria-expanded", String(open));
      });
      more.setAttribute("aria-expanded", "false");
      dd.appendChild(more);
    }
    dl.appendChild(dd);
  }
  function word(s) { return el("code", "", s); }

  // takes is everything one service takes.
  function takes(sv) {
    var dl = el("dl", "pack-takes");
    if ((sv.sites || []).length) row(dl, WORDS.sites, "", sv.sites.map(word));
    var heading = WORDS.apps;
    PLATFORMS.forEach(function (pl) {
      var apps = (sv.apps || {})[pl[0]] || [];
      if (!apps.length) return;
      row(dl, heading, pl[1], apps.map(word));
      heading = "";
    });
    // The host is what says whose rules these are: it comes first, in ink.
    var sets = (sv.rulesets || []).map(https).filter(Boolean);
    if (sets.length) {
      row(dl, WORDS.sets, "", sets.map(function (u) {
        var a = link("pack-set", null, u.href);
        a.appendChild(el("b", "", u.host));
        a.appendChild(document.createTextNode(u.pathname + u.search));
        return a;
      }));
    }
    return dl;
  }

  function card(p) {
    var c = el("article", "pack-card");
    c.id = p.id;
    var services = own(contents, p.file);

    var head = el("div", "gallery-name");
    head.appendChild(el("h2", "", text(p.names) || p.id));
    if (p.kind === "group") head.appendChild(el("span", "gallery-kind", WORDS.group));
    head.appendChild(el("span", "gallery-ver", "v" + p.version));
    c.appendChild(head);
    if (text(p.notes)) c.appendChild(el("p", "gallery-note", text(p.notes)));

    var meta = el("p", "gallery-meta");
    var bits = [];
    if (p.kind === "group") bits.push(count(WORDS.nServices, p.services || 0));
    bits.push(count(WORDS.nSites, p.sites || 0), count(WORDS.nApps, p.apps || 0));
    var sets = 0;
    (services || []).forEach(function (s) { sets += (s.rulesets || []).length; });
    if (sets) bits.push(count(WORDS.nSets, sets));
    if (p.author) bits.push(WORDS.by.replace("{a}", function () { return p.author; }));
    if (p.minApp) bits.push(WORDS.needs.replace("{v}", function () { return p.minApp; }));
    meta.textContent = bits.join(" · ");
    c.appendChild(meta);

    var box = el("div", "pack-list");
    if (services) {
      services.forEach(function (sv) {
        if (p.kind === "group") box.appendChild(el("h3", "", text(sv.names)));
        box.appendChild(takes(sv));
      });
    } else {
      box.appendChild(el("p", "pack-nolist", WORDS.noList));
      if ((p.hosts || []).length) {
        var dl = el("dl", "pack-takes");
        row(dl, WORDS.sets, "", p.hosts.map(word));
        box.appendChild(dl);
      }
    }
    c.appendChild(box);

    if ((p.tags || []).length) {
      var t = el("p", "gallery-cardtags");
      p.tags.forEach(function (x) {
        var b = button("", tagName(x), function () { pick(x === tag ? "" : x, true); });
        b.setAttribute("aria-pressed", String(x === tag));
        t.appendChild(b);
      });
      c.appendChild(t);
    }

    // bowel://add-pack brings up Bowel's import panel, which asks before
    // anything is added (internal/provider/addlink.go).
    var file = fileOf(p);
    var links = el("div", "pack-actions");
    links.appendChild(link("btn dark sm", WORDS.open, "bowel://add-pack?url=" + encodeURIComponent(file)));
    var timer;
    var copy = button("btn line sm", WORDS.copy, function () {
      var done = function (s) {
        copy.textContent = s;
        clearTimeout(timer);
        timer = setTimeout(function () { copy.textContent = WORDS.copy; }, 1600);
      };
      if (!navigator.clipboard) return done(WORDS.noCopy);
      navigator.clipboard.writeText(file).then(function () { done(WORDS.copied); }, function () { done(WORDS.noCopy); });
    });
    copy.setAttribute("aria-live", "polite");
    links.appendChild(copy);
    links.appendChild(link("pack-link", WORDS.file, file));
    var home = p.homepage && https(p.homepage);
    if (home) links.appendChild(link("pack-link", WORDS.home, home.href));
    c.appendChild(links);
    return c;
  }

  // What a search looks in: names in every language, the note as shown, tags, sites and apps.
  function hay(p) {
    var out = [p.id, text(p.notes), p.author || ""];
    function names(m) { Object.keys(m || {}).forEach(function (l) { out.push(m[l]); }); }
    names(p.names);
    (p.tags || []).forEach(function (t) { out.push(t, tagName(t)); });
    (own(contents, p.file) || []).forEach(function (sv) {
      names(sv.names);
      out = out.concat(sv.sites || []);
      Object.keys(sv.apps || {}).forEach(function (pl) { out = out.concat(sv.apps[pl]); });
    });
    return out.join("\n").toLowerCase();
  }

  function draw() {
    var words = search.value.toLowerCase().split(/\s+/).filter(Boolean);
    var shown = packs.filter(function (p) {
      return (!tag || (p.tags || []).indexOf(tag) >= 0) && words.every(function (w) { return p.hay.indexOf(w) >= 0; });
    });
    grid.textContent = "";
    shown.forEach(function (p) { grid.appendChild(card(p)); });
    if (!shown.length) return say(WORDS.none);
    status.hidden = true;
    grid.hidden = false;
  }

  // pick filters by t ("" for all); from a card, it brings the grid's top into view.
  function pick(t, scroll) {
    tag = t;
    drawTags();
    draw();
    if (scroll) document.getElementById("gallery").scrollIntoView({ block: "start" });
  }

  // The chips are the tags some packs share and others lack, most used first:
  // the rest would filter nothing, or down to one pack. The one picked from a
  // card shows as a chip while it is picked.
  function drawTags() {
    var all = {};
    packs.forEach(function (p) { (p.tags || []).forEach(function (t) { all[t] = (own(all, t) || 0) + 1; }); });
    var names = Object.keys(all).filter(function (t) { return t === tag || (all[t] >= 2 && all[t] < packs.length); });
    names.sort(function (a, b) { return all[b] - all[a] || (a < b ? -1 : 1); });
    tagsBox.textContent = "";
    [""].concat(names).forEach(function (t) {
      var b = button("", t ? tagName(t) : WORDS.all, function () { pick(t, false); });
      b.appendChild(el("span", "n", String(t ? all[t] : packs.length)));
      b.setAttribute("aria-pressed", String(t === tag));
      tagsBox.appendChild(b);
    });
    tagsBox.hidden = names.length === 0;
    tools.hidden = tagsBox.hidden && search.hidden;
  }

  function get(name) {
    return fetch(BASE + name, { cache: "no-cache" }).then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.json();
    });
  }
  // Without the contents the packs still show, with the index's counts.
  Promise.all([get("index.json"), get("contents.json").catch(function () { return {}; })])
    .then(function (got) {
      contents = got[1] || {};
      packs = (got[0].packs || []).filter(function (p) { return ID.test(p.id) && fileOf(p); });
      if (!packs.length) return say(WORDS.empty);
      packs.forEach(function (p) { p.hay = hay(p); });
      search.hidden = packs.length < SEARCH_FROM;
      search.addEventListener("input", draw);
      drawTags();
      draw();
      var at = location.hash && packs.some(function (p) { return p.id === location.hash.slice(1); });
      if (at) location.replace(location.hash); // again, now that the card is there: scrolls to it and marks it
    })
    .catch(function () { say(WORDS.fail); });
})();
