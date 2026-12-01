function quote(url: string): string {
  return `'${url.replaceAll("'", `'\\''`)}'`;
}

/** A rum get command for the jobs that are still waiting. */
export function rumGetCommand(urls: string[]): string {
  const list = urls.map((u) => u.trim()).filter(Boolean);
  if (list.length === 0) return "";
  return `rum get ${list.map(quote).join(" ")}`;
}
