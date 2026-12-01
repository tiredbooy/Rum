import { request } from "./api";

export function copyScp(body: { user: string; host: string; path: string }) {
  return request<{ id: string; path: string }>("/api/v1/downloads/scp", {
    method: "POST",
    body: JSON.stringify(body),
  });
}
