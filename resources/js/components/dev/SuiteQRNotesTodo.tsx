import { useCallback, useEffect, useMemo, useState } from "react";

import { request } from "../../lib/conversions";
import { WIFI_QR_PASSWORD_KEY } from "../../lib/dev/wifiQr";
import { printMedia } from "../../lib/print";
import Icon from "../Icon";
import { Button, Notice, Stack, msg } from "./ui";

const fieldCls =
  "w-full rounded-field border border-edge bg-raised px-3 py-2 text-sm text-ink " +
  "placeholder:text-ink-faint focus:border-signal focus:outline-none";

const cardCls = "rounded-lg border border-edge bg-surface p-4";

// ---------------------------------------------------------------------------
// 1. QR Code Generator
// ---------------------------------------------------------------------------

type QrPreset = "text" | "wifi" | "email" | "phone" | "vcard";

interface QrResponse {
  version: number;
  modules: number;
  level: string;
  payload: string;
  svg: string;
  png_base64: string;
  embed_html?: string;
  share_link?: string;
  export_base64?: string;
  export_mime?: string;
  export_ext?: string;
}

export function QrCodeTool(): React.ReactElement {
  const params = useMemo(() => new URLSearchParams(typeof window !== "undefined" ? window.location.search : ""), []);
  const [preset, setPreset] = useState<QrPreset>(() => (params.get("wifi_ssid") ? "wifi" : "text"));
  const [payload, setPayload] = useState(() => params.get("payload") || "https://alexgalhardo.github.io/toolsusy/");
  const [ssid, setSsid] = useState(() => params.get("wifi_ssid") ?? "");
  const [wifiPass, setWifiPass] = useState(() =>
    typeof window !== "undefined" && params.get("wifi_ssid")
      ? (window.sessionStorage.getItem(WIFI_QR_PASSWORD_KEY) ?? "")
      : "",
  );
  useEffect(() => window.sessionStorage.removeItem(WIFI_QR_PASSWORD_KEY), []);
  const [wifiSec, setWifiSec] = useState(() => params.get("wifi_sec") ?? "WPA");
  const [wifiHidden, setWifiHidden] = useState(false);
  const [email, setEmail] = useState("");
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [phone, setPhone] = useState("");
  const [smsBody, setSmsBody] = useState("");
  const [vcardName, setVcardName] = useState("");
  const [vcardOrg, setVcardOrg] = useState("");
  const [vcardUrl, setVcardUrl] = useState("");

  const [level, setLevel] = useState<"L" | "M" | "Q" | "H">(() => {
    const q = (params.get("level") ?? "").toUpperCase();
    return q === "L" || q === "M" || q === "Q" || q === "H" ? q : "M";
  });
  const [size, setSize] = useState(512);
  const [margin, setMargin] = useState(4);
  const [fg, setFg] = useState("#111215");
  const [bg, setBg] = useState("#FFFFFF");

  const [result, setResult] = useState<QrResponse | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState("");

  const generate = useCallback(async () => {
    setBusy(true);
    setError("");
    try {
      const data = await request<QrResponse>("/api/v1/suite/qr", {
        method: "POST",
        body: JSON.stringify({
          type: preset,
          payload,
          ssid,
          password: wifiPass,
          security: wifiSec,
          hidden: wifiHidden,
          email,
          subject,
          body,
          phone,
          sms_body: smsBody,
          vcard_name: vcardName,
          vcard_org: vcardOrg,
          vcard_url: vcardUrl,
          level,
          size,
          margin,
          foreground: fg,
          background: bg,
        }),
      });
      setResult(data);
    } catch (e) {
      setError(msg(e));
    } finally {
      setBusy(false);
    }
  }, [preset, payload, ssid, wifiPass, wifiSec, wifiHidden, email, subject, body, phone, smsBody, vcardName, vcardOrg, vcardUrl, level, size, margin, fg, bg]);

  useEffect(() => {
    const t = window.setTimeout(() => {
      void generate();
    }, 180);
    return () => window.clearTimeout(t);
  }, [generate]);

  const pngDataUrl = result ? `data:image/png;base64,${result.png_base64}` : "";

  function flashCopy(label: string) {
    setCopied(label);
    window.setTimeout(() => setCopied(""), 2200);
  }

  function downloadFile(href: string, filename: string) {
    const a = document.createElement("a");
    a.href = href;
    a.download = filename;
    a.click();
  }

  async function downloadFormat(fmt: "jpeg" | "jpg" | "webp" | "gif" | "bmp" | "tiff" | "pdf") {
    try {
      const data = await request<QrResponse>("/api/v1/suite/qr", {
        method: "POST",
        body: JSON.stringify({
          type: preset,
          payload,
          ssid,
          password: wifiPass,
          security: wifiSec,
          hidden: wifiHidden,
          email,
          subject,
          body,
          phone,
          sms_body: smsBody,
          vcard_name: vcardName,
          vcard_org: vcardOrg,
          vcard_url: vcardUrl,
          level,
          size,
          margin,
          foreground: fg,
          background: bg,
          format: fmt,
        }),
      });
      if (data.export_base64 && data.export_mime) {
        downloadFile(`data:${data.export_mime};base64,${data.export_base64}`, `qrcode.${fmt}`);
      }
    } catch (e) {
      setError(msg(e));
    }
  }

  async function shareQrLink() {
    if (!result?.share_link) return;
    if (typeof navigator !== "undefined" && typeof navigator.share === "function") {
      try {
        await navigator.share({ title: "Toolsusy QR Code", url: result.share_link });
        return;
      } catch {
        // User cancelled or share unsupported; fall back to clipboard copy.
      }
    }
    void navigator.clipboard.writeText(result.share_link);
    flashCopy("Share link copied!");
  }

  return (
    <div className="grid gap-6 lg:grid-cols-[1.2fr_0.8fr]">
      <div className={`${cardCls} space-y-4`}>
        <div className="flex flex-wrap gap-2">
          {(["text", "wifi", "email", "phone", "vcard"] as QrPreset[]).map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => setPreset(p)}
              className={`rounded-field border px-3 py-1.5 text-xs font-medium capitalize ${
                preset === p ? "border-signal bg-signal/15 text-ink" : "border-edge bg-raised text-ink-soft"
              }`}
            >
              {p === "text" ? "Text / URL" : p === "wifi" ? "Wi-Fi" : p === "vcard" ? "vCard" : p}
            </button>
          ))}
        </div>

        {preset === "text" && (
          <div>
            <label className="label block">Content or URL</label>
            <textarea
              rows={3}
              value={payload}
              onChange={(e) => setPayload(e.target.value)}
              className={`${fieldCls} mt-1.5 font-mono`}
            />
          </div>
        )}

        {preset === "wifi" && (
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="sm:col-span-2">
              <label className="label block">Network SSID</label>
              <input value={ssid} onChange={(e) => setSsid(e.target.value)} className={`${fieldCls} mt-1`} placeholder="Studio-5G" />
            </div>
            <div>
              <label className="label block">Security</label>
              <select value={wifiSec} onChange={(e) => setWifiSec(e.target.value)} className={`${fieldCls} mt-1`}>
                <option value="WPA">WPA / WPA2 / WPA3</option>
                <option value="WEP">WEP</option>
                <option value="nopass">Open (No password)</option>
              </select>
            </div>
            <div>
              <label className="label block">Passphrase</label>
              <input type="password" value={wifiPass} onChange={(e) => setWifiPass(e.target.value)} className={`${fieldCls} mt-1`} />
            </div>
            <label className="flex items-center gap-2 text-sm text-ink-soft sm:col-span-2">
              <input type="checkbox" checked={wifiHidden} onChange={(e) => setWifiHidden(e.target.checked)} />
              Hidden network
            </label>
          </div>
        )}

        {preset === "email" && (
          <div className="space-y-3">
            <input value={email} onChange={(e) => setEmail(e.target.value)} placeholder="recipient@example.com" className={fieldCls} />
            <input value={subject} onChange={(e) => setSubject(e.target.value)} placeholder="Subject" className={fieldCls} />
            <textarea rows={2} value={body} onChange={(e) => setBody(e.target.value)} placeholder="Message body" className={fieldCls} />
          </div>
        )}

        {preset === "phone" && (
          <div className="space-y-3">
            <input value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+55 11 99999-0000" className={fieldCls} />
            <input value={smsBody} onChange={(e) => setSmsBody(e.target.value)} placeholder="Optional SMS text (leave blank for voice call)" className={fieldCls} />
          </div>
        )}

        {preset === "vcard" && (
          <div className="grid gap-3 sm:grid-cols-2">
            <input value={vcardName} onChange={(e) => setVcardName(e.target.value)} placeholder="Full name" className={fieldCls} />
            <input value={vcardOrg} onChange={(e) => setVcardOrg(e.target.value)} placeholder="Organization" className={fieldCls} />
            <input value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="Phone" className={fieldCls} />
            <input value={email} onChange={(e) => setEmail(e.target.value)} placeholder="Email" className={fieldCls} />
            <input value={vcardUrl} onChange={(e) => setVcardUrl(e.target.value)} placeholder="Website URL" className={`${fieldCls} sm:col-span-2`} />
          </div>
        )}

        <div className="grid gap-3 border-t border-edge pt-4 sm:grid-cols-4">
          <div>
            <label className="label block">ECC Level</label>
            <select value={level} onChange={(e) => setLevel(e.target.value as "L" | "M" | "Q" | "H")} className={`${fieldCls} mt-1`}>
              <option value="L">L (7%)</option>
              <option value="M">M (15%)</option>
              <option value="Q">Q (25%)</option>
              <option value="H">H (30%)</option>
            </select>
          </div>
          <div>
            <label className="label block">Size (px)</label>
            <input type="number" min={128} max={2048} step={64} value={size} onChange={(e) => setSize(Number(e.target.value))} className={`${fieldCls} mt-1 font-mono`} />
          </div>
          <div>
            <label className="label block">Foreground</label>
            <input type="color" value={fg} onChange={(e) => setFg(e.target.value)} className="mt-1 h-9 w-full rounded-field border border-edge bg-raised p-1" />
          </div>
          <div>
            <label className="label block">Background</label>
            <input type="color" value={bg} onChange={(e) => setBg(e.target.value)} className="mt-1 h-9 w-full rounded-field border border-edge bg-raised p-1" />
          </div>
        </div>
        <div className="flex items-center gap-3">
          <label className="label">Quiet zone: {margin}</label>
          <input type="range" min={1} max={12} value={margin} onChange={(e) => setMargin(Number(e.target.value))} className="flex-1" />
        </div>
        {error ? <Notice kind="error">{error}</Notice> : null}
      </div>

      <div className={`${cardCls} flex flex-col items-center justify-between gap-4`}>
        <div className="w-full text-center">
          <div className="mx-auto flex size-64 items-center justify-center rounded-lg border border-edge bg-white p-3">
            {pngDataUrl ? (
              <img src={pngDataUrl} alt="Generated QR code" className="max-h-full max-w-full object-contain" />
            ) : (
              <span className="text-xs text-neutral-500">{busy ? "Generating…" : "Enter a payload"}</span>
            )}
          </div>
          {result && (
            <p className="mt-2 font-mono text-xs text-ink-soft">
              Version {result.version} · {result.modules}×{result.modules} · ECC {result.level} · {size}px
            </p>
          )}
        </div>

        <div className="w-full space-y-3">
          <div>
            <p className="label mb-1.5 text-center">Download image &amp; PDF</p>
            <div className="flex flex-wrap justify-center gap-1.5">
              <Button onClick={() => pngDataUrl && downloadFile(pngDataUrl, "qrcode.png")}>PNG</Button>
              <Button onClick={() => void downloadFormat("jpeg")}>JPEG</Button>
              <Button onClick={() => void downloadFormat("jpg")}>JPG</Button>
              <Button onClick={() => void downloadFormat("webp")}>WebP</Button>
              <Button
                onClick={() => {
                  if (!result) return;
                  const blob = new Blob([result.svg], { type: "image/svg+xml" });
                  downloadFile(URL.createObjectURL(blob), "qrcode.svg");
                }}
              >
                SVG
              </Button>
              <Button onClick={() => void downloadFormat("gif")}>GIF</Button>
              <Button onClick={() => void downloadFormat("bmp")}>BMP</Button>
              <Button onClick={() => void downloadFormat("tiff")}>TIFF</Button>
              <Button onClick={() => void downloadFormat("pdf")}>PDF</Button>
              <Button onClick={() => pngDataUrl && printMedia(pngDataUrl, "image", "QR Code")}>Print</Button>
            </div>
          </div>

          <div className="border-t border-edge pt-3">
            <p className="label mb-1.5 text-center">Embed &amp; Share</p>
            <div className="flex flex-wrap justify-center gap-1.5">
              <Button
                onClick={() => {
                  if (!result?.embed_html) return;
                  void navigator.clipboard.writeText(result.embed_html);
                  flashCopy("Embed HTML copied!");
                }}
              >
                Copy Embed HTML
              </Button>
              <Button
                onClick={() => {
                  if (!result?.embed_html) return;
                  const html = `<!doctype html><html><head><meta charset="utf-8"><title>QR Code</title></head><body style="display:grid;place-items:center;min-height:100vh;margin:0;">${result.embed_html}</body></html>`;
                  downloadFile(URL.createObjectURL(new Blob([html], { type: "text/html" })), "qrcode-embed.html");
                }}
              >
                Download HTML
              </Button>
              <Button
                onClick={() => {
                  if (!pngDataUrl) return;
                  void navigator.clipboard.writeText(pngDataUrl);
                  flashCopy("Data URL copied!");
                }}
              >
                Copy Data URL
              </Button>
              <Button
                onClick={() => {
                  if (!result) return;
                  void navigator.clipboard.writeText(result.svg);
                  flashCopy("SVG copied!");
                }}
              >
                Copy SVG
              </Button>
              <Button onClick={() => void shareQrLink()}>Share Link</Button>
            </div>
          </div>

          {result?.share_link && (
            <div className="rounded-field border border-edge bg-raised p-2 text-left">
              <div className="label mb-1">Share link</div>
              <input
                readOnly
                value={result.share_link}
                onFocus={(e) => e.currentTarget.select()}
                className="w-full bg-transparent font-mono text-xs text-ink-soft focus:outline-none"
              />
            </div>
          )}
        </div>
        {copied ? <Notice kind="ok">{copied}</Notice> : null}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// 2. Obsidian-style Markdown Notes Vault
// ---------------------------------------------------------------------------

interface NoteFolder {
  id: string;
  name: string;
  color: string;
}

interface NoteItem {
  id: string;
  folder_id: string;
  title: string;
  content: string;
  tags: string[];
  wikilinks: string[];
  words: number;
  chars: number;
  pinned: boolean;
  updated_at: string;
}

export function MarkdownNotesTool(): React.ReactElement {
  const [folders, setFolders] = useState<NoteFolder[]>([]);
  const [notes, setNotes] = useState<NoteItem[]>([]);
  const [activeFolder, setActiveFolder] = useState<string>("all");
  const [activeTag, setActiveTag] = useState<string>("");
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string>("");
  const [title, setTitle] = useState("");
  const [content, setContent] = useState("");
  const [folderId, setFolderId] = useState("");
  const [newFolderName, setNewFolderName] = useState("");
  const [mode, setMode] = useState<"split" | "editor" | "preview">("split");
  const [renderedHtml, setRenderedHtml] = useState("");
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");

  const loadVault = useCallback(async () => {
    try {
      const data = await request<{ folders: NoteFolder[]; notes: NoteItem[] }>("/api/v1/suite/notes");
      setFolders(data.folders ?? []);
      const list = data.notes ?? [];
      setNotes(list);
      if (!selectedId && list.length > 0) {
        const first = list[0];
        setSelectedId(first.id);
        setTitle(first.title);
        setContent(first.content);
        setFolderId(first.folder_id);
      }
    } catch (e) {
      setError(msg(e));
    }
  }, [selectedId]);

  useEffect(() => {
    void loadVault();
  }, [loadVault]);

  useEffect(() => {
    const t = window.setTimeout(async () => {
      try {
        const res = await request<{ html: string }>("/api/v1/suite/notes/render", {
          method: "POST",
          body: JSON.stringify({ content }),
        });
        setRenderedHtml(res.html);
      } catch {
        // Ignore transient render errors.
      }
    }, 150);
    return () => window.clearTimeout(t);
  }, [content]);

  const allTags = useMemo(() => {
    const set = new Set<string>();
    for (const n of notes) for (const t of n.tags ?? []) set.add(t);
    return Array.from(set).sort();
  }, [notes]);

  const filteredNotes = useMemo(() => {
    const q = search.trim().toLowerCase();
    return notes.filter((n) => {
      if (activeFolder !== "all" && n.folder_id !== activeFolder) return false;
      if (activeTag && !(n.tags ?? []).includes(activeTag)) return false;
      if (q && !n.title.toLowerCase().includes(q) && !n.content.toLowerCase().includes(q)) return false;
      return true;
    });
  }, [notes, activeFolder, activeTag, search]);

  const backlinks = useMemo(() => {
    const target = title.trim().toLowerCase();
    if (!target) return [];
    return notes.filter(
      (n) => n.id !== selectedId && (n.wikilinks ?? []).some((w) => w.toLowerCase() === target),
    );
  }, [notes, selectedId, title]);

  async function handleSave() {
    setError("");
    const t = title.trim() || "Untitled note";
    try {
      const saved = await request<NoteItem>("/api/v1/suite/notes", {
        method: "POST",
        body: JSON.stringify({ id: selectedId, folder_id: folderId, title: t, content, pinned: false }),
      });
      setSelectedId(saved.id);
      setTitle(saved.title);
      setStatus("Saved locally.");
      window.setTimeout(() => setStatus(""), 2000);
      await loadVault();
    } catch (e) {
      setError(msg(e));
    }
  }

  function handleNewNote() {
    setSelectedId("");
    setTitle("New note");
    setContent("# New note\n\nWrite with **Markdown**, `#tags`, and `[[wikilinks]]`.\n");
    setFolderId(activeFolder === "all" ? "" : activeFolder);
  }

  async function handleDeleteNote(id: string) {
    try {
      await request(`/api/v1/suite/notes/${encodeURIComponent(id)}`, { method: "DELETE" });
      setSelectedId("");
      setTitle("");
      setContent("");
      await loadVault();
    } catch (e) {
      setError(msg(e));
    }
  }

  async function handleCreateFolder() {
    if (!newFolderName.trim()) return;
    try {
      await request("/api/v1/suite/notes/folders", {
        method: "POST",
        body: JSON.stringify({ name: newFolderName.trim() }),
      });
      setNewFolderName("");
      await loadVault();
    } catch (e) {
      setError(msg(e));
    }
  }

  function exportFile(text: string, mime: string, name: string) {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([text], { type: mime }));
    a.download = name;
    a.click();
  }

  const words = content.trim() ? content.trim().split(/\s+/).length : 0;

  return (
    <div className="grid gap-4 lg:grid-cols-[260px_1fr]">
      <div className={`${cardCls} space-y-3`}>
        <div className="flex gap-2">
          <Button onClick={handleNewNote}>New note</Button>
        </div>
        <input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Search notes..."
          className={fieldCls}
        />
        <div className="flex gap-1.5">
          <input
            value={newFolderName}
            onChange={(e) => setNewFolderName(e.target.value)}
            placeholder="New folder..."
            className={`${fieldCls} text-xs`}
          />
          <Button onClick={() => void handleCreateFolder()}>+</Button>
        </div>

        <div className="space-y-1 border-t border-edge pt-2 text-xs">
          <button
            type="button"
            onClick={() => setActiveFolder("all")}
            className={`block w-full rounded px-2 py-1 text-left ${activeFolder === "all" ? "bg-signal/15 font-semibold text-ink" : "text-ink-soft"}`}
          >
            All notes ({notes.length})
          </button>
          {folders.map((f) => (
            <button
              key={f.id}
              type="button"
              onClick={() => setActiveFolder(f.id)}
              className={`block w-full rounded px-2 py-1 text-left ${activeFolder === f.id ? "bg-signal/15 font-semibold text-ink" : "text-ink-soft"}`}
            >
              {f.name}
            </button>
          ))}
        </div>

        {allTags.length > 0 && (
          <div className="flex flex-wrap gap-1 border-t border-edge pt-2">
            {allTags.map((tag) => (
              <button
                key={tag}
                type="button"
                onClick={() => setActiveTag(activeTag === tag ? "" : tag)}
                className={`rounded-full border px-2 py-0.5 text-xs ${
                  activeTag === tag ? "border-signal bg-signal/20 text-ink" : "border-edge text-ink-soft"
                }`}
              >
                #{tag}
              </button>
            ))}
          </div>
        )}

        <div className="max-h-80 space-y-1 overflow-y-auto border-t border-edge pt-2">
          {filteredNotes.map((n) => (
            <button
              key={n.id}
              type="button"
              onClick={() => {
                setSelectedId(n.id);
                setTitle(n.title);
                setContent(n.content);
                setFolderId(n.folder_id);
              }}
              className={`block w-full rounded-field px-2.5 py-2 text-left text-sm ${
                selectedId === n.id ? "bg-signal/15 font-semibold text-ink" : "text-ink-soft hover:bg-raised"
              }`}
            >
              <div className="truncate">{n.title}</div>
              <div className="text-xs text-ink-faint">{n.words} words</div>
            </button>
          ))}
        </div>
      </div>

      <div className={`${cardCls} flex flex-col gap-3`}>
        <div className="flex flex-wrap items-center gap-2">
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="Note title..."
            className={`${fieldCls} flex-1 font-semibold`}
          />
          <select value={folderId} onChange={(e) => setFolderId(e.target.value)} className={`${fieldCls} w-40`}>
            <option value="">No folder</option>
            {folders.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name}
              </option>
            ))}
          </select>
          <div className="flex rounded-field border border-edge bg-raised p-0.5 text-xs">
            {(["split", "editor", "preview"] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMode(m)}
                className={`rounded px-2.5 py-1 capitalize ${mode === m ? "bg-surface font-semibold text-ink" : "text-ink-soft"}`}
              >
                {m}
              </button>
            ))}
          </div>
          <Button onClick={() => void handleSave()}>Save</Button>
          {selectedId && <Button onClick={() => void handleDeleteNote(selectedId)}>Delete</Button>}
        </div>

        <div className={`grid gap-3 ${mode === "split" ? "md:grid-cols-2" : "grid-cols-1"}`}>
          {mode !== "preview" && (
            <textarea
              rows={16}
              value={content}
              onChange={(e) => setContent(e.target.value)}
              onKeyDown={(e) => {
                if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
                  e.preventDefault();
                  void handleSave();
                }
              }}
              spellCheck={false}
              className={`${fieldCls} min-h-[340px] font-mono`}
            />
          )}
          {mode !== "editor" && (
            <div
              className="markdown-preview min-h-[340px] max-w-none overflow-y-auto rounded-field border border-edge bg-raised p-4 text-sm text-ink"
              onClick={(e) => {
                const target = (e.target as HTMLElement).closest("[data-wikilink]") as HTMLElement | null;
                if (!target) return;
                e.preventDefault();
                const linkTitle = target.dataset.wikilink?.toLowerCase();
                const found = notes.find((n) => n.title.toLowerCase() === linkTitle);
                if (found) {
                  setSelectedId(found.id);
                  setTitle(found.title);
                  setContent(found.content);
                  setFolderId(found.folder_id);
                }
              }}
              dangerouslySetInnerHTML={{ __html: renderedHtml }}
            />
          )}
        </div>

        {backlinks.length > 0 && (
          <div className="border-t border-edge pt-2 text-xs text-ink-soft">
            <strong>Backlinks ({backlinks.length}):</strong>{" "}
            {backlinks.map((b) => (
              <button
                key={b.id}
                type="button"
                onClick={() => {
                  setSelectedId(b.id);
                  setTitle(b.title);
                  setContent(b.content);
                  setFolderId(b.folder_id);
                }}
                className="mr-2 underline"
              >
                {b.title}
              </button>
            ))}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-edge pt-2 text-xs text-ink-soft">
          <span>
            {words} words · {content.length} chars {status ? `· ${status}` : ""}
          </span>
          <div className="flex gap-2">
            <Button onClick={() => exportFile(content, "text/markdown", `${title || "note"}.md`)}>Export .md</Button>
            <Button onClick={() => exportFile(`<!doctype html><html><body>${renderedHtml}</body></html>`, "text/html", `${title || "note"}.html`)}>
              Export HTML
            </Button>
            <Button onClick={() => window.print()}>Print</Button>
          </div>
        </div>
        {error ? <Notice kind="error">{error}</Notice> : null}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// 3. Categorized TodoList (Google Tasks-style)
// ---------------------------------------------------------------------------

interface TodoCategory {
  id: string;
  name: string;
  color: string;
}

interface TodoItem {
  id: string;
  category_id: string;
  title: string;
  notes: string;
  priority: "low" | "medium" | "high";
  due_date: string;
  completed: boolean;
}

const COLORS = ["#86abff", "#58d391", "#e8b552", "#ff8f86", "#de9bd6", "#4fc9cf"];

function isoOffsetDate(days: number): string {
  const d = new Date();
  d.setDate(d.getDate() + days);
  return d.toISOString().slice(0, 10);
}

export function TodoListTool(): React.ReactElement {
  const [categories, setCategories] = useState<TodoCategory[]>([]);
  const [items, setItems] = useState<TodoItem[]>([]);
  const [markdown, setMarkdown] = useState("");
  const [selectedView, setSelectedView] = useState<string>("all"); // "all" | "starred" | categoryId
  const [sortBy, setSortBy] = useState<"order" | "date">("order");
  const [showCompleted, setShowCompleted] = useState(true);
  const [showNewList, setShowNewList] = useState(false);

  const [newCatName, setNewCatName] = useState("");
  const [newCatColor, setNewCatColor] = useState(COLORS[0]);
  const [newTaskTitle, setNewTaskTitle] = useState("");
  const [newTaskNotes, setNewTaskNotes] = useState("");
  const [newTaskStarred, setNewTaskStarred] = useState(false);
  const [newTaskDue, setNewTaskDue] = useState("");
  const [error, setError] = useState("");

  const loadTodos = useCallback(async () => {
    try {
      const data = await request<{ categories: TodoCategory[]; items: TodoItem[]; markdown: string }>("/api/v1/suite/todos");
      setCategories(data.categories ?? []);
      setItems(data.items ?? []);
      setMarkdown(data.markdown ?? "");
    } catch (e) {
      setError(msg(e));
    }
  }, []);

  useEffect(() => {
    void loadTodos();
  }, [loadTodos]);

  async function addCategory() {
    if (!newCatName.trim()) return;
    setError("");
    try {
      const created = await request<TodoCategory>("/api/v1/suite/todos/categories", {
        method: "POST",
        body: JSON.stringify({ name: newCatName.trim(), color: newCatColor }),
      });
      setNewCatName("");
      setShowNewList(false);
      if (created?.id) setSelectedView(created.id);
      await loadTodos();
    } catch (e) {
      setError(msg(e));
    }
  }

  async function deleteCategory(id: string) {
    try {
      await request(`/api/v1/suite/todos/categories/${encodeURIComponent(id)}`, { method: "DELETE" });
      if (selectedView === id) setSelectedView("all");
      await loadTodos();
    } catch (e) {
      setError(msg(e));
    }
  }

  async function addTask() {
    if (!newTaskTitle.trim()) return;
    setError("");
    try {
      const targetCat =
        selectedView !== "all" && selectedView !== "starred" ? selectedView : (categories[0]?.id ?? "");
      await request("/api/v1/suite/todos/items", {
        method: "POST",
        body: JSON.stringify({
          category_id: targetCat,
          title: newTaskTitle.trim(),
          notes: newTaskNotes.trim(),
          priority: newTaskStarred || selectedView === "starred" ? "high" : "medium",
          due_date: newTaskDue,
          completed: false,
        }),
      });
      setNewTaskTitle("");
      setNewTaskNotes("");
      setNewTaskDue("");
      setNewTaskStarred(false);
      await loadTodos();
    } catch (e) {
      setError(msg(e));
    }
  }

  async function toggleTask(it: TodoItem) {
    try {
      await request("/api/v1/suite/todos/items", {
        method: "POST",
        body: JSON.stringify({ ...it, completed: !it.completed }),
      });
      await loadTodos();
    } catch (e) {
      setError(msg(e));
    }
  }

  async function toggleStar(it: TodoItem) {
    try {
      await request("/api/v1/suite/todos/items", {
        method: "POST",
        body: JSON.stringify({ ...it, priority: it.priority === "high" ? "medium" : "high" }),
      });
      await loadTodos();
    } catch (e) {
      setError(msg(e));
    }
  }

  async function deleteTask(id: string) {
    try {
      await request(`/api/v1/suite/todos/items/${encodeURIComponent(id)}`, { method: "DELETE" });
      await loadTodos();
    } catch (e) {
      setError(msg(e));
    }
  }

  async function clearCompletedInView(completedList: TodoItem[]) {
    try {
      await Promise.all(
        completedList.map((it) =>
          request(`/api/v1/suite/todos/items/${encodeURIComponent(it.id)}`, { method: "DELETE" }),
        ),
      );
      await loadTodos();
    } catch (e) {
      setError(msg(e));
    }
  }

  const categoryById = useMemo(() => {
    const m = new Map<string, TodoCategory>();
    for (const c of categories) m.set(c.id, c);
    return m;
  }, [categories]);

  const counts = useMemo(() => {
    let allOpen = 0;
    let starredOpen = 0;
    const byCat = new Map<string, number>();
    for (const it of items) {
      if (it.completed) continue;
      allOpen++;
      if (it.priority === "high") starredOpen++;
      byCat.set(it.category_id, (byCat.get(it.category_id) ?? 0) + 1);
    }
    return { allOpen, starredOpen, byCat };
  }, [items]);

  const { activeTasks, completedTasks } = useMemo(() => {
    const inView = items.filter((it) => {
      if (selectedView === "starred") return it.priority === "high";
      if (selectedView !== "all" && it.category_id !== selectedView) return false;
      return true;
    });
    const sorted = [...inView].sort((a, b) => {
      if (sortBy === "date") {
        if (a.due_date && b.due_date) return a.due_date.localeCompare(b.due_date);
        if (a.due_date) return -1;
        if (b.due_date) return 1;
      }
      return 0;
    });
    return {
      activeTasks: sorted.filter((it) => !it.completed),
      completedTasks: sorted.filter((it) => it.completed),
    };
  }, [items, selectedView, sortBy]);

  const activeHeading =
    selectedView === "all"
      ? "All tasks"
      : selectedView === "starred"
        ? "Starred"
        : (categoryById.get(selectedView)?.name ?? "All tasks");

  function downloadBlob(text: string, mime: string, name: string) {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([text], { type: mime }));
    a.download = name;
    a.click();
  }

  return (
    <div className="grid gap-4 lg:grid-cols-[260px_1fr]">
      {/* Google Tasks-style left Lists rail */}
      <aside className={`${cardCls} space-y-3`}>
        <button
          type="button"
          onClick={() => setShowNewList((v) => !v)}
          className="flex w-full items-center justify-center gap-2 rounded-full border border-edge bg-raised px-4 py-2 text-sm font-medium text-ink shadow-xs transition hover:border-signal/60"
        >
          <Icon name="plus" className="size-4 text-signal" />
          <span>Create new list</span>
        </button>

        {showNewList && (
          <div className="space-y-2 rounded-xl border border-edge bg-raised p-2.5">
            <input
              value={newCatName}
              onChange={(e) => setNewCatName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") void addCategory();
              }}
              placeholder="List name (e.g. Filmes 2027)..."
              className={fieldCls}
            />
            <div className="flex items-center justify-between gap-2">
              <div className="flex gap-1.5">
                {COLORS.map((c) => (
                  <button
                    key={c}
                    type="button"
                    aria-label={`Color ${c}`}
                    onClick={() => setNewCatColor(c)}
                    style={{ backgroundColor: c }}
                    className={`size-4 rounded-full ${newCatColor === c ? "ring-2 ring-ink ring-offset-1" : ""}`}
                  />
                ))}
              </div>
              <Button onClick={() => void addCategory()}>Save</Button>
            </div>
          </div>
        )}

        <nav className="space-y-1 text-sm" aria-label="Task lists">
          <button
            type="button"
            onClick={() => setSelectedView("all")}
            className={`flex w-full items-center justify-between rounded-full px-3 py-2 transition ${
              selectedView === "all"
                ? "bg-signal/15 font-semibold text-ink"
                : "text-ink-soft hover:bg-raised hover:text-ink"
            }`}
          >
            <span className="flex items-center gap-2.5">
              <Icon name="check" className="size-4 text-signal" />
              <span>All tasks</span>
            </span>
            <span className="font-mono text-xs text-ink-faint">{counts.allOpen}</span>
          </button>

          <button
            type="button"
            onClick={() => setSelectedView("starred")}
            className={`flex w-full items-center justify-between rounded-full px-3 py-2 transition ${
              selectedView === "starred"
                ? "bg-signal/15 font-semibold text-ink"
                : "text-ink-soft hover:bg-raised hover:text-ink"
            }`}
          >
            <span className="flex items-center gap-2.5">
              <span className="text-sm text-signal" aria-hidden="true">★</span>
              <span>Starred</span>
            </span>
            <span className="font-mono text-xs text-ink-faint">{counts.starredOpen}</span>
          </button>

          <div className="pt-2">
            <p className="px-3 pb-1 text-[11px] font-semibold uppercase tracking-wider text-ink-faint">Lists</p>
            {categories.map((cat) => (
              <div
                key={cat.id}
                className={`group flex items-center justify-between rounded-full px-3 py-1.5 transition ${
                  selectedView === cat.id
                    ? "bg-signal/15 font-semibold text-ink"
                    : "text-ink-soft hover:bg-raised hover:text-ink"
                }`}
              >
                <button
                  type="button"
                  onClick={() => setSelectedView(cat.id)}
                  className="flex flex-1 items-center gap-2.5 text-left"
                >
                  <span className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: cat.color }} />
                  <span className="truncate">{cat.name}</span>
                </button>
                <span className="font-mono text-xs text-ink-faint">{counts.byCat.get(cat.id) ?? 0}</span>
                <button
                  type="button"
                  onClick={() => void deleteCategory(cat.id)}
                  className="ml-1.5 text-xs text-ink-faint opacity-0 transition hover:text-ink group-hover:opacity-100"
                  aria-label={`Delete ${cat.name}`}
                >
                  ×
                </button>
              </div>
            ))}
          </div>
        </nav>
      </aside>

      {/* Main Google Tasks card */}
      <section className="space-y-4 rounded-2xl border border-edge bg-surface p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-lg font-semibold text-ink">{activeHeading}</h2>
            <p className="text-xs text-ink-soft">
              {activeTasks.length} active · {completedTasks.length} completed
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              onClick={() => setSortBy((s) => (s === "order" ? "date" : "order"))}
              className="rounded-full border border-edge px-3 py-1 text-xs text-ink-soft hover:text-ink"
            >
              Sort: {sortBy === "order" ? "My order" : "Due date"}
            </button>
            <Button onClick={() => downloadBlob(markdown, "text/markdown", "todolist.md")}>Export MD</Button>
            <Button onClick={() => downloadBlob(JSON.stringify({ categories, items }, null, 2), "application/json", "todolist.json")}>
              Export JSON
            </Button>
            <Button onClick={() => window.print()}>Print</Button>
          </div>
        </div>

        {/* Inline "+ Add a task" Google Tasks composer */}
        <div className="space-y-2 rounded-xl border border-edge bg-raised p-3">
          <div className="flex items-center gap-2">
            <Icon name="plus" className="size-4 shrink-0 text-signal" />
            <input
              value={newTaskTitle}
              onChange={(e) => setNewTaskTitle(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") void addTask();
              }}
              placeholder="Add a task..."
              className="w-full bg-transparent text-sm text-ink placeholder:text-ink-faint focus:outline-none"
            />
            <button
              type="button"
              onClick={() => setNewTaskStarred((s) => !s)}
              aria-label="Star new task"
              className={`rounded-full px-2 py-1 text-sm transition ${
                newTaskStarred ? "text-signal" : "text-ink-faint hover:text-ink"
              }`}
            >
              {newTaskStarred ? "★" : "☆"}
            </button>
            <Button onClick={() => void addTask()}>Add task</Button>
          </div>

          <div className="flex flex-wrap items-center gap-2 border-t border-edge/60 pt-2">
            <input
              value={newTaskNotes}
              onChange={(e) => setNewTaskNotes(e.target.value)}
              placeholder="Add details..."
              className="min-w-[160px] flex-1 bg-transparent text-xs text-ink-soft placeholder:text-ink-faint focus:outline-none"
            />
            <button
              type="button"
              onClick={() => setNewTaskDue(isoOffsetDate(0))}
              className="rounded-full border border-edge px-2.5 py-0.5 text-xs text-ink-soft hover:border-signal/60 hover:text-ink"
            >
              Today
            </button>
            <button
              type="button"
              onClick={() => setNewTaskDue(isoOffsetDate(1))}
              className="rounded-full border border-edge px-2.5 py-0.5 text-xs text-ink-soft hover:border-signal/60 hover:text-ink"
            >
              Tomorrow
            </button>
            <input
              type="date"
              value={newTaskDue}
              onChange={(e) => setNewTaskDue(e.target.value)}
              className="rounded-full border border-edge bg-surface px-2.5 py-0.5 font-mono text-xs text-ink-soft focus:border-signal focus:outline-none"
            />
          </div>
        </div>

        {error ? <Notice kind="error">{error}</Notice> : null}

        {/* Active tasks */}
        <Stack>
          {activeTasks.length === 0 && completedTasks.length === 0 ? (
            <p className="py-6 text-center text-sm text-ink-soft">No tasks yet. Add your first task above.</p>
          ) : (
            activeTasks.map((it) => {
              const cat = categoryById.get(it.category_id);
              const starred = it.priority === "high";
              return (
                <div
                  key={it.id}
                  className="group flex items-start justify-between gap-3 rounded-xl border border-edge bg-raised/70 px-3 py-2.5 transition hover:border-signal/40"
                >
                  <button
                    type="button"
                    onClick={() => void toggleTask(it)}
                    aria-label={`Complete ${it.title}`}
                    className="mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full border-2 border-ink-faint text-transparent transition hover:border-signal hover:text-signal"
                  >
                    <Icon name="check" className="size-3" />
                  </button>
                  <div className="min-w-0 flex-1 space-y-1">
                    <p className="text-sm font-medium text-ink">{it.title}</p>
                    {it.notes && <p className="text-xs text-ink-soft">{it.notes}</p>}
                    <div className="flex flex-wrap items-center gap-1.5">
                      {it.due_date && (
                        <span className="rounded-full border border-signal/30 bg-signal/10 px-2 py-0.5 font-mono text-[11px] text-signal">
                          {it.due_date}
                        </span>
                      )}
                      {(selectedView === "all" || selectedView === "starred") && cat && (
                        <span className="inline-flex items-center gap-1 rounded-full border border-edge px-2 py-0.5 text-[11px] text-ink-soft">
                          <span className="size-2 rounded-full" style={{ backgroundColor: cat.color }} />
                          {cat.name}
                        </span>
                      )}
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      onClick={() => void toggleStar(it)}
                      aria-label={starred ? `Unstar ${it.title}` : `Star ${it.title}`}
                      className={`rounded-full p-1 text-base leading-none transition ${
                        starred ? "text-signal" : "text-ink-faint opacity-60 hover:text-ink hover:opacity-100"
                      }`}
                    >
                      {starred ? "★" : "☆"}
                    </button>
                    <button
                      type="button"
                      onClick={() => void deleteTask(it.id)}
                      className="rounded-full p-1 text-ink-faint opacity-60 hover:text-ink hover:opacity-100"
                      aria-label="Delete task"
                    >
                      <Icon name="trash" className="size-4" />
                    </button>
                  </div>
                </div>
              );
            })
          )}
        </Stack>

        {/* Collapsible Google Tasks "Completed (N)" drawer */}
        {completedTasks.length > 0 && (
          <div className="border-t border-edge pt-3">
            <div className="flex items-center justify-between gap-2">
              <button
                type="button"
                onClick={() => setShowCompleted((v) => !v)}
                className="flex items-center gap-1.5 text-xs font-semibold text-ink-soft hover:text-ink"
              >
                <Icon
                  name="chevron"
                  className={`size-3.5 transition-transform ${showCompleted ? "rotate-0" : "-rotate-90"}`}
                />
                <span>Completed ({completedTasks.length})</span>
              </button>
              <button
                type="button"
                onClick={() => void clearCompletedInView(completedTasks)}
                className="text-xs text-ink-faint hover:text-ink"
              >
                Delete all completed
              </button>
            </div>

            {showCompleted && (
              <div className="mt-2 space-y-1.5">
                {completedTasks.map((it) => (
                  <div
                    key={it.id}
                    className="flex items-center justify-between gap-3 rounded-xl border border-edge/60 bg-raised/40 px-3 py-2"
                  >
                    <button
                      type="button"
                      onClick={() => void toggleTask(it)}
                      aria-label={`Mark ${it.title} incomplete`}
                      className="flex size-5 shrink-0 items-center justify-center rounded-full border-2 border-signal bg-signal text-white"
                    >
                      <Icon name="check" className="size-3" />
                    </button>
                    <span className="min-w-0 flex-1 truncate text-sm text-ink-faint line-through">{it.title}</span>
                    <button
                      type="button"
                      onClick={() => void deleteTask(it.id)}
                      className="rounded-full p-1 text-ink-faint hover:text-ink"
                      aria-label="Delete completed task"
                    >
                      <Icon name="trash" className="size-4" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </section>
    </div>
  );
}
