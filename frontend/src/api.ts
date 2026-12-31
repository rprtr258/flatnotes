import {ApiOptions} from "./types.js";

export class ApiError extends Error {
  status: number;
  body: unknown;

  constructor(status: number, body: unknown) {
    super(`API error ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.body = body;
  }
}

export default async function api<T = unknown>(path: string, options: ApiOptions = {}): Promise<T> {
  const {body, params: queryParams, method} = options;

  let url = path;
  if (queryParams !== undefined) {
    const sp = new URLSearchParams();
    for (const [key, value] of Object.entries(queryParams)) {
      if (value !== null && value !== undefined) sp.set(key, String(value));
    }
    url += "?" + sp.toString();
  }

  const hasBody = Boolean(body);
  const headers: Record<string, string> = body instanceof Blob ? {} : {"Content-Type": "application/json"};
  const response = await fetch(url, {
    method: method !== undefined && method !== "" ? method : hasBody ? "POST" : "GET",
    headers,
    body: body instanceof Blob ? body : hasBody ? JSON.stringify(body) : undefined,
  });

  const text = await response.text();
  let parsed: unknown = null;
  if (text !== "") {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }

  if (!response.ok) {
    throw new ApiError(response.status, parsed);
  }

  return parsed as T;
}
