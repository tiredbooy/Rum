import { request } from "./api";

export function copyScp(body: { user: string; host: string; path: string }) {
  return request<{ path: string }>("/api/v1/downloads/scp", {
    method: "POST",
    body: JSON.stringify(body),
  });
}
