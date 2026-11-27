export class ApiError extends Error {
  status: number;
  errors: string[];
  constructor(status: number, message: string, errors: string[] = []) {
    super(message);
    this.status = status;
    this.errors = errors;
  }
}

type Listener = () => void;
const authListeners = new Set<Listener>();
export const onAuthRequired = (fn: Listener) => { authListeners.add(fn); return () => { authListeners.delete(fn); }; };

async function parse(res: Response): Promise<any> {
  return (await parseRaw(res)).data;
}

/** The parsed body and its text: callers compare the text to skip unchanged data. */
async function parseRaw(res: Response): Promise<{ data: any; raw: string }> {
  const text = await res.text();
  let body: any = null;
  try { body = text ? JSON.parse(text) : null; } catch { body = text; }
  if (!res.ok) {
    if (res.status === 401) authListeners.forEach((f) => f());
    // RFC 9457 problem document: string detail, structured data as members.
    const d = body?.detail ?? body;
    const msg = typeof d === "string" ? d : d?.message ?? `HTTP ${res.status}`;
    const list = Array.isArray(body?.errors) ? body.errors : d?.errors;
    const errs: string[] = Array.isArray(list) ? list.map((e: any) => (typeof e === "string" ? e : e.error ? `#${e.record ?? e.line}: ${e.error}` : JSON.stringify(e))) : [];
    throw new ApiError(res.status, msg, errs);
  }
  return { data: body, raw: text };
}

export const api = {
  get: <T = any>(path: string, signal?: AbortSignal): Promise<T> => fetch(path, { signal, credentials: "same-origin" }).then(parse),
  /** GET with the response text. The server's ETag lets the browser revalidate (304, no body). */
  getRaw: <T = any>(path: string): Promise<{ data: T; raw: string }> => fetch(path, { credentials: "same-origin" }).then(parseRaw),
  post: <T = any>(path: string, body?: unknown): Promise<T> =>
    fetch(path, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body) }).then(parse),
  del: <T = any>(path: string): Promise<T> => fetch(path, { method: "DELETE", credentials: "same-origin" }).then(parse),
  form: <T = any>(path: string, form: FormData): Promise<T> => fetch(path, { method: "POST", credentials: "same-origin", body: form }).then(parse),
};

/** POST that streams Server-Sent Events back (used by the playground). */
export async function postStream(path: string, body: unknown, onEvent: (e: any) => void, signal?: AbortSignal): Promise<void> {
  const res = await fetch(path, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal });
  if (!res.ok || !res.body) { await parse(res); return; }
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    let idx: number;
    while ((idx = buf.indexOf("\n\n")) >= 0) {
      const chunk = buf.slice(0, idx);
      buf = buf.slice(idx + 2);
      for (const line of chunk.split("\n")) {
        if (line.startsWith("data:")) {
          try { onEvent(JSON.parse(line.slice(5))); } catch { /* ignore malformed */ }
        }
      }
    }
  }
}
