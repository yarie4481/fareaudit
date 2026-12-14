const API_BASE = process.env.NEXT_PUBLIC_API_BASE || "http://127.0.0.1:18080";

export function getToken(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem("fareaudit_token");
}

export function setToken(token: string) {
  localStorage.setItem("fareaudit_token", token);
}

export function clearToken() {
  localStorage.removeItem("fareaudit_token");
  localStorage.removeItem("fareaudit_role");
  localStorage.removeItem("fareaudit_name");
}

export function setUser(user: { role?: string; name?: string }) {
  if (user.role) localStorage.setItem("fareaudit_role", user.role);
  if (user.name) localStorage.setItem("fareaudit_name", user.name);
}

export function getRole(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem("fareaudit_role");
}

export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

export async function api<T = any>(path: string, opts: RequestInit = {}): Promise<T> {
  const headers = new Headers(opts.headers || {});
  if (!headers.has("Content-Type") && opts.body) {
    headers.set("Content-Type", "application/json");
  }
  const token = getToken();
  if (token) headers.set("Authorization", `Bearer ${token}`);

  const timeoutMs = 20000;
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  let res: Response;
  try {
    res = await fetch(`${API_BASE}${path}`, { ...opts, headers, signal: opts.signal ?? controller.signal });
  } catch (e: any) {
    clearTimeout(timer);
    if (e?.name === "AbortError") {
      throw new ApiError("Request timed out — try again or check the API is running", 408);
    }
    throw e;
  }
  clearTimeout(timer);

  if (!res.ok) {
    const text = await res.text();
    let message = text || res.statusText;
    try {
      const j = JSON.parse(text);
      if (j.error) message = j.error;
    } catch {
      // keep raw text
    }
    if (res.status === 401) {
      clearToken();
    }
    throw new ApiError(message, res.status);
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

export { API_BASE };
