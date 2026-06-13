import "./styles.css";
import { EditorState } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, highlightActiveLine, Decoration, ViewPlugin, ViewUpdate } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { autocompletion } from "@codemirror/autocomplete";
import { defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { basicSetup } from "codemirror";

type NodeType = "file" | "directory" | "symlink";
interface FileMetadata { name: string; relativePath: string; type: NodeType; size: number; modifiedTime: string; children?: FileMetadata[] }
interface Tree { root: FileMetadata }
interface Tab { path: string; name: string; content: string; version: string; dirty: boolean; language: string; line?: number }
interface CommandContext { file: FileMetadata }
interface Command { id: string; title: string; when?: (context: CommandContext) => boolean; execute(context: CommandContext): Promise<void> | void }
interface FileViewer { id: string; canHandle(file: FileMetadata): boolean; open(file: FileMetadata, container: HTMLElement): Promise<void>; dispose?(): void }

const app = document.querySelector<HTMLDivElement>("#app")!;
app.className = "app";
app.innerHTML = `
  <aside class="sidebar">
    <div class="side-tabs"><button id="filesTab" class="active">Files</button><button id="searchTab">Search</button></div>
    <div id="filesPanel" class="panel"></div>
    <div id="searchPanel" class="panel" hidden></div>
  </aside>
  <main class="main">
    <div id="tabs" class="tabs"></div>
    <div id="content" class="content"><div class="empty">No file open</div></div>
    <div id="status" class="status"></div>
  </main>`;

const filesPanel = document.querySelector<HTMLDivElement>("#filesPanel")!;
const searchPanel = document.querySelector<HTMLDivElement>("#searchPanel")!;
const tabsEl = document.querySelector<HTMLDivElement>("#tabs")!;
const contentEl = document.querySelector<HTMLDivElement>("#content")!;
const statusEl = document.querySelector<HTMLDivElement>("#status")!;
let tree: Tree | null = null;
const expanded = new Set<string>([""]);
const tabs: Tab[] = [];
let activePath = "";
let editor: EditorView | null = null;
let currentViewer: FileViewer | null = null;

function status(text: string) { statusEl.textContent = text; }

async function api<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: { message: res.statusText } }));
    throw new Error(body.error?.message || res.statusText);
  }
  return res.json();
}
const jsonInit = (method: string, body?: unknown): RequestInit => ({ method, headers: { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body) });
const basename = (p: string) => p.split("/").pop() || p || "/";

async function loadTree() {
  tree = await api<Tree>("/api/tree");
  renderTree();
}

function renderTree() {
  filesPanel.innerHTML = "";
  const toolbar = document.createElement("div");
  toolbar.className = "toolbar";
  toolbar.innerHTML = `<button id="refreshBtn">Refresh</button><button id="newFileBtn">File</button><button id="newDirBtn">Dir</button>`;
  filesPanel.append(toolbar);
  toolbar.querySelector("#refreshBtn")!.addEventListener("click", async () => { await api("/api/refresh", jsonInit("POST", {})); await loadTree(); });
  toolbar.querySelector("#newFileBtn")!.addEventListener("click", () => createEntry("file"));
  toolbar.querySelector("#newDirBtn")!.addEventListener("click", () => createEntry("directory"));
  const wrap = document.createElement("div");
  filesPanel.append(wrap);
  if (tree) renderNode(tree.root, 0, wrap);
}

function renderNode(node: FileMetadata, level: number, parent: HTMLElement) {
  const row = document.createElement("div");
  row.className = "tree-row" + (node.relativePath === activePath ? " active" : "");
  row.draggable = node.relativePath !== "";
  row.dataset.path = node.relativePath;
  row.style.setProperty("--level", String(level));
  row.innerHTML = `<span class="indent"></span><span>${node.type === "directory" ? (expanded.has(node.relativePath) ? "▾" : "▸") : node.type === "symlink" ? "↗" : "·"}</span><span class="name">${node.name}</span>`;
  row.addEventListener("click", () => node.type === "directory" ? toggle(node.relativePath) : openPath(node.relativePath));
  row.addEventListener("contextmenu", (ev) => showMenu(ev, node));
  row.addEventListener("dragstart", (ev) => ev.dataTransfer?.setData("text/plain", node.relativePath));
  row.addEventListener("dragover", (ev) => { if (node.type === "directory") { ev.preventDefault(); row.classList.add("drop"); } });
  row.addEventListener("dragleave", () => row.classList.remove("drop"));
  row.addEventListener("drop", async (ev) => {
    ev.preventDefault(); row.classList.remove("drop");
    const source = ev.dataTransfer?.getData("text/plain"); if (!source || node.type !== "directory") return;
    try { await api("/api/move", jsonInit("POST", { source, destination: [node.relativePath, basename(source)].filter(Boolean).join("/") })); await loadTree(); }
    catch (e) { alert((e as Error).message); }
  });
  parent.append(row);
  if (node.type === "directory" && expanded.has(node.relativePath)) {
    for (const child of node.children || []) renderNode(child, level + 1, parent);
  }
}

function toggle(path: string) { expanded.has(path) ? expanded.delete(path) : expanded.add(path); renderTree(); }

async function createEntry(type: "file" | "directory") {
  const parent = activePath && findNode(activePath)?.type === "directory" ? activePath : "";
  const name = prompt(type === "file" ? "New file name" : "New directory name");
  if (!name) return;
  try { const r = await api<{path:string}>("/api/entries", jsonInit("POST", { parent, name, type })); await loadTree(); if (type === "file") await openPath(r.path); }
  catch (e) { alert((e as Error).message); }
}

function findNode(path: string, node = tree?.root): FileMetadata | null {
  if (!node) return null;
  if (node.relativePath === path) return node;
  for (const c of node.children || []) { const n = findNode(path, c); if (n) return n; }
  return null;
}

async function openPath(path: string, line?: number) {
  const meta = findNode(path) || { name: basename(path), relativePath: path, type: "file", size: 0, modifiedTime: "" };
  activePath = path;
  renderTree();
  const existing = tabs.find(t => t.path === path);
  if (existing) { existing.line = line; renderTabs(); openActive(); return; }
  if (isImage(path)) {
    tabs.push({ path, name: basename(path), content: "", version: "", dirty: false, language: "image", line });
    renderTabs(); openActive(); return;
  }
  try {
    const data = await api<Tab>(`/api/file?path=${encodeURIComponent(path)}`);
    tabs.push({ path: data.path, name: basename(data.path), content: data.content, version: data.version, dirty: false, language: data.language, line });
    renderTabs(); openActive();
  } catch (e) {
    tabs.push({ path, name: meta.name, content: "", version: "", dirty: false, language: "unsupported" });
    renderTabs(); openActive(); alert((e as Error).message);
  }
}

function renderTabs() {
  tabsEl.innerHTML = "";
  for (const tab of tabs) {
    const el = document.createElement("div");
    el.className = "tab" + (tab.path === activePath ? " active" : "");
    el.innerHTML = `<span>${tab.name}</span>${tab.dirty ? `<b class="dirty">●</b>` : ""}<button title="Close">×</button>`;
    el.addEventListener("click", () => { activePath = tab.path; renderTabs(); openActive(); });
    el.querySelector("button")!.addEventListener("click", (ev) => { ev.stopPropagation(); closeTab(tab.path); });
    tabsEl.append(el);
  }
}

function closeTab(path: string) {
  const i = tabs.findIndex(t => t.path === path);
  if (i < 0) return;
  if (tabs[i].dirty && !confirm("Close unsaved file?")) return;
  tabs.splice(i, 1);
  activePath = tabs[Math.max(0, i - 1)]?.path || tabs[0]?.path || "";
  renderTabs(); openActive();
}

async function openActive() {
  currentViewer?.dispose?.(); currentViewer = null; editor?.destroy(); editor = null;
  contentEl.innerHTML = "";
  const tab = tabs.find(t => t.path === activePath);
  if (!tab) { contentEl.innerHTML = `<div class="empty">No file open</div>`; return; }
  const meta = findNode(tab.path) || { name: tab.name, relativePath: tab.path, type: "file", size: 0, modifiedTime: "" };
  const viewer = viewers.find(v => v.canHandle(meta)) || unsupportedViewer;
  currentViewer = viewer;
  await viewer.open(meta, contentEl);
}

async function saveActive() {
  const tab = tabs.find(t => t.path === activePath);
  if (!tab || tab.language === "image" || !tab.dirty) return;
  try {
    const data = await api<Tab>("/api/file", jsonInit("PUT", { path: tab.path, content: tab.content, version: tab.version }));
    tab.version = data.version; tab.content = data.content; tab.dirty = false; renderTabs(); status(`Saved ${tab.path}`);
  } catch (e) { alert((e as Error).message); }
}
window.addEventListener("keydown", (ev) => { if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "s") { ev.preventDefault(); saveActive(); } });
window.addEventListener("beforeunload", (ev) => { if (tabs.some(t => t.dirty)) ev.preventDefault(); });

async function languageExt(lang: string) {
  switch (lang) {
    case "go": return [(await import("@codemirror/lang-go")).go()];
    case "javascript": case "typescript": return [(await import("@codemirror/lang-javascript")).javascript({ typescript: lang === "typescript" })];
    case "json": return [(await import("@codemirror/lang-json")).json()];
    case "html": return [(await import("@codemirror/lang-html")).html()];
    case "css": return [(await import("@codemirror/lang-css")).css()];
    case "markdown": return [(await import("@codemirror/lang-markdown")).markdown()];
    case "python": return [(await import("@codemirror/lang-python")).python()];
    case "yaml": return [(await import("@codemirror/lang-yaml")).yaml()];
    case "cpp": return [(await import("@codemirror/lang-cpp")).cpp()];
    default: return [];
  }
}

const textViewer: FileViewer = {
  id: "text",
  canHandle: file => !isImage(file.relativePath) && file.type === "file",
  async open(file, container) {
    const tab = tabs.find(t => t.path === file.relativePath)!;
    const host = document.createElement("div"); host.className = "editor-host"; container.append(host);
    editor = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: tab.content,
        extensions: [
          basicSetup, lineNumbers(), history(), highlightActiveLine(), autocompletion(), syntaxHighlighting(defaultHighlightStyle),
          keymap.of([...defaultKeymap, ...historyKeymap]),
          EditorView.updateListener.of((u: ViewUpdate) => {
            if (u.docChanged) { tab.content = u.state.doc.toString(); tab.dirty = true; renderTabs(); }
          }),
          ...(await languageExt(tab.language))
        ]
      })
    });
    if (tab.line) {
      const line = editor.state.doc.line(Math.min(tab.line, editor.state.doc.lines));
      editor.dispatch({ selection: { anchor: line.from }, effects: EditorView.scrollIntoView(line.from, { y: "center" }) });
    }
    status(file.relativePath);
  },
  dispose() { editor?.destroy(); }
};

const imageViewer: FileViewer = {
  id: "image",
  canHandle: file => isImage(file.relativePath),
  async open(file, container) {
    let zoom = 1;
    container.innerHTML = `<div class="image-view"><div class="image-tools"><button id="minus">-</button><button id="actual">100%</button><button id="plus">+</button></div><div class="image-canvas"><img alt=""></div></div>`;
    const img = container.querySelector("img")!;
    img.src = `/api/preview?path=${encodeURIComponent(file.relativePath)}`;
    const apply = () => { img.style.width = `${zoom * 100}%`; };
    container.querySelector("#minus")!.addEventListener("click", () => { zoom = Math.max(.1, zoom - .1); apply(); });
    container.querySelector("#plus")!.addEventListener("click", () => { zoom = Math.min(4, zoom + .1); apply(); });
    container.querySelector("#actual")!.addEventListener("click", () => { zoom = 1; img.style.width = "auto"; });
    status(file.relativePath);
  }
};
const unsupportedViewer: FileViewer = { id: "unsupported", canHandle: () => true, async open(file, container) { container.innerHTML = `<div class="notice">Unsupported file type: ${file.relativePath}</div>`; } };
const viewers = [imageViewer, textViewer, unsupportedViewer];
const isImage = (path: string) => /\.(png|jpe?g|gif|webp|bmp)$/i.test(path);

const commands: Command[] = [
  { id: "delete", title: "Delete", when: c => c.file.relativePath !== "", async execute(c) {
    if (!confirm(`Delete ${c.file.relativePath}?`)) return;
    await api("/api/entry", jsonInit("DELETE", { path: c.file.relativePath, recursive: c.file.type === "directory" }));
    await loadTree();
  }},
  { id: "copy-path", title: "Copy relative path", execute: c => navigator.clipboard.writeText(c.file.relativePath) }
];

function showMenu(ev: MouseEvent, file: FileMetadata) {
  ev.preventDefault(); document.querySelector(".context-menu")?.remove();
  const menu = document.createElement("div"); menu.className = "context-menu"; menu.style.left = `${ev.clientX}px`; menu.style.top = `${ev.clientY}px`;
  for (const cmd of commands.filter(c => !c.when || c.when({ file }))) {
    const b = document.createElement("button"); b.textContent = cmd.title; b.addEventListener("click", async () => { menu.remove(); try { await cmd.execute({ file }); } catch (e) { alert((e as Error).message); } });
    menu.append(b);
  }
  document.body.append(menu);
  setTimeout(() => window.addEventListener("click", () => menu.remove(), { once: true }));
}

function renderSearch() {
  searchPanel.innerHTML = `<div class="search-box"><input id="q" placeholder="Search workspace"><button id="go">Search</button></div><div id="results"></div>`;
  let timer = 0;
  const input = searchPanel.querySelector<HTMLInputElement>("#q")!;
  const run = async () => {
    const q = input.value.trim();
    if (!q) { searchPanel.querySelector("#results")!.innerHTML = ""; return; }
    const resp = await api<{results:{path:string;line:number;column:number;preview:string}[];truncated:boolean}>("/api/search", jsonInit("POST", { query: q }));
    const results = searchPanel.querySelector("#results")!;
    results.innerHTML = resp.results.map(r => `<div class="result" data-path="${r.path}" data-line="${r.line}"><div class="path">${r.path}:${r.line}:${r.column}</div><div class="preview">${escapeHtml(r.preview)}</div></div>`).join("") + (resp.truncated ? `<div class="notice">Results truncated</div>` : "");
    results.querySelectorAll<HTMLElement>(".result").forEach(el => el.addEventListener("click", () => openPath(el.dataset.path!, Number(el.dataset.line))));
  };
  input.addEventListener("input", () => { clearTimeout(timer); timer = window.setTimeout(run, 250); });
  searchPanel.querySelector("#go")!.addEventListener("click", run);
}
function escapeHtml(s: string) { return s.replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;", "'": "&#39;" }[c]!)); }

document.querySelector("#filesTab")!.addEventListener("click", () => { filesPanel.hidden = false; searchPanel.hidden = true; document.querySelector("#filesTab")!.classList.add("active"); document.querySelector("#searchTab")!.classList.remove("active"); });
document.querySelector("#searchTab")!.addEventListener("click", () => { filesPanel.hidden = true; searchPanel.hidden = false; document.querySelector("#searchTab")!.classList.add("active"); document.querySelector("#filesTab")!.classList.remove("active"); renderSearch(); });

const events = new EventSource("/api/events");
events.addEventListener("tree.refreshed", () => loadTree());
events.addEventListener("file.modified", (ev) => {
  const data = JSON.parse((ev as MessageEvent).data);
  if (tabs.some(t => t.path === data.path && !t.dirty)) status(`External change: ${data.path}`);
});

loadTree().catch(e => status((e as Error).message));
