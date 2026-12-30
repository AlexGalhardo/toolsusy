/**
 * Direct in-app printing for images and PDFs using a clean hidden iframe so
 * only the chosen document or image is sent to the printer (not the sidebar or
 * page chrome).
 */
export function isPreviewableImage(mime?: string, name?: string): boolean {
  if (mime?.toLowerCase().startsWith("image/")) {
    return true;
  }

  return /\.(png|jpe?g|webp|gif|svg|bmp|avif|ico)$/i.test(name ?? "");
}

export function isPreviewablePDF(mime?: string, name?: string): boolean {
  if (mime?.toLowerCase() === "application/pdf") {
    return true;
  }

  return /\.pdf$/i.test(name ?? "");
}

export function printMedia(src: string, kind: "image" | "pdf", title = "Toolsusy"): void {
  if (typeof document === "undefined" || !src) {
    return;
  }

  const iframe = document.createElement("iframe");
  iframe.style.position = "fixed";
  iframe.style.right = "0";
  iframe.style.bottom = "0";
  iframe.style.width = "0";
  iframe.style.height = "0";
  iframe.style.border = "0";
  iframe.setAttribute("aria-hidden", "true");

  const cleanup = () => {
    window.setTimeout(() => iframe.remove(), 1500);
  };

  if (kind === "pdf") {
    iframe.src = src;
    iframe.onload = () => {
      try {
        iframe.contentWindow?.focus();
        iframe.contentWindow?.print();
      } catch {
        window.open(src, "_blank", "noopener,noreferrer");
      }
      cleanup();
    };
    document.body.appendChild(iframe);
    return;
  }

  document.body.appendChild(iframe);
  const doc = iframe.contentDocument;
  if (!doc) {
    window.print();
    cleanup();
    return;
  }

  doc.open();
  doc.write(
    `<!doctype html><html><head><title>${escapeHTML(title)}</title>` +
      `<style>@page{margin:12mm}body{margin:0;display:flex;align-items:center;justify-content:center;min-height:100vh}` +
      `img{max-width:100%;max-height:100vh;object-fit:contain}</style></head>` +
      `<body><img src="${escapeHTML(src)}" alt="${escapeHTML(title)}" /></body></html>`,
  );
  doc.close();

  const img = doc.querySelector("img");
  const trigger = () => {
    try {
      iframe.contentWindow?.focus();
      iframe.contentWindow?.print();
    } finally {
      cleanup();
    }
  };

  if (img && !img.complete) {
    img.onload = trigger;
    img.onerror = cleanup;
  } else {
    trigger();
  }
}

function escapeHTML(value: string): string {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}
