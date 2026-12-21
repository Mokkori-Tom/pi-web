// Which image URLs in rendered model output may load on their own. A reply
// is attacker-influenced (the agent may have read a mail or page written to
// steer it), and an image the browser fetches by itself carries whatever its
// URL holds to that server — no click needed. Only pi-web's own origin and
// in-page data load automatically; anything else becomes a link the
// operator opens on purpose. The server's CSP (img-src 'self' data: blob:)
// is the backstop if a path slips past this.

export function isSelfImage(src: string, origin: string = location.origin): boolean {
  const u = parse(src, origin);
  if (!u) return false;
  if (u.protocol === "data:" || u.protocol === "blob:") return true;
  return u.origin === origin;
}

// The link offered in place of an external image: only http(s) is worth
// opening (never javascript: and friends); null means show the alt text only.
export function externalImage(src: string, origin: string = location.origin): { href: string; host: string } | null {
  const u = parse(src, origin);
  if (!u || (u.protocol !== "http:" && u.protocol !== "https:")) return null;
  return { href: u.href, host: u.host };
}

function parse(src: string, origin: string): URL | null {
  try {
    return new URL(src.trim(), origin + "/");
  } catch {
    return null;
  }
}
