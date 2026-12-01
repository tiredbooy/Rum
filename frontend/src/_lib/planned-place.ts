import type { CategoryRule } from "@/_lib/types/setting-types";

export interface PlannedPlace {
  name: string;
  folder: string;
}

function fileNameFromUrl(url: string): string {
  try {
    const seg = new URL(url.trim()).pathname.split("/").filter(Boolean).pop();
    if (seg) return decodeURIComponent(seg);
  } catch {
    /* fall through */
  }
  const raw = url.trim().split("/").filter(Boolean).pop();
  return raw ? decodeURIComponent(raw) : "Download";
}

function extOf(name: string): string {
  const i = name.lastIndexOf(".");
  if (i <= 0) return "";
  return name.slice(i).toLowerCase();
}

/** Where this file will land: explicit folder, else a category rule, else the default. */
export function plannedPlace(input: {
  url: string;
  filename?: string;
  destPath?: string;
  outDir?: string;
  rules?: CategoryRule[];
  categoriesOn?: boolean;
}): PlannedPlace {
  const name = input.filename?.trim() || fileNameFromUrl(input.url);
  const explicit = input.destPath?.trim();
  if (explicit) return { name, folder: explicit };
  const ext = extOf(name);
  if (input.categoriesOn && ext && input.rules) {
    const rule = input.rules.find((r) =>
      r.extensions.some((e) => e.trim().toLowerCase() === ext),
    );
    if (rule?.dest_dir) {
      const base = input.outDir?.replace(/[/\\]+$/, "") ?? "";
      return { name, folder: base ? `${base}/${rule.dest_dir}` : rule.dest_dir };
    }
  }
  return { name, folder: input.outDir?.trim() || "Default folder" };
}
