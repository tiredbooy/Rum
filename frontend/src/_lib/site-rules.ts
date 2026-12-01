export interface SiteRule {
  host: string;
  folder: string;
  night: boolean;
  user?: string;
  password?: string;
}

const KEY = "rum.siteRules";

export function hostOf(url: string): string {
  try {
    return new URL(url).hostname.toLowerCase();
  } catch {
    return "";
  }
}

export function ruleFor(url: string, rules: SiteRule[]): SiteRule | undefined {
  const host = hostOf(url);
  if (!host) return undefined;
  return rules.find((r) => r.host.toLowerCase() === host);
}

export function loadSiteRules(): SiteRule[] {
  try {
    const raw = localStorage.getItem(KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as SiteRule[];
    return Array.isArray(parsed) ? parsed.filter((r) => r && r.host) : [];
  } catch {
    return [];
  }
}

export function saveSiteRules(rules: SiteRule[]) {
  localStorage.setItem(KEY, JSON.stringify(rules));
}
