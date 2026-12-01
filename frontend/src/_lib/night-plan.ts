import type { NightPlan } from "@/_lib/types/setting-types";
import type { Download } from "@/_lib/types/download-types";

/** Upper bound for the data cap; mirrors the backend (maxNightCapGB). */
export const MAX_NIGHT_CAP_GB = 100000;

export const DEFAULT_NIGHT_PLAN: NightPlan = {
  enabled: false,
  start: "02:00",
  end: "07:00",
  start_at_open: true,
  pause_at_close: true,
  cap_gb: 0,
};

const CLOCK = /^([01]\d|2[0-3]):([0-5]\d)$/;

export function isClock(value: string): boolean {
  return CLOCK.test(value);
}

/**
 * Field -> message for every invalid field (empty when valid). Mirrors
 * config.NightPlan.Problems on the backend; messages stay short.
 */
export function validateNightPlan(plan: NightPlan): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isClock(plan.start)) out.start = "Use a time like 02:00.";
  if (!isClock(plan.end)) out.end = "Use a time like 07:00.";
  if (isClock(plan.start) && plan.start === plan.end) {
    out.window = "Start and end must differ.";
  }
  if (
    !Number.isFinite(plan.cap_gb) ||
    plan.cap_gb < 0 ||
    plan.cap_gb > MAX_NIGHT_CAP_GB
  ) {
    out.cap_gb = "Use 0 (no cap) or more.";
  }
  return out;
}

/** True when the window crosses midnight (end earlier than start). */
export function crossesMidnight(plan: Pick<NightPlan, "start" | "end">) {
  return isClock(plan.start) && isClock(plan.end) && plan.end < plan.start;
}

/** Time choices in 15-minute steps, plus `current` when it is off-grid. */
export function clockOptions(current?: string): string[] {
  const out: string[] = [];
  for (let m = 0; m < 24 * 60; m += 15) {
    out.push(
      `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`,
    );
  }
  if (current && isClock(current) && !out.includes(current)) {
    out.push(current);
    out.sort();
  }
  return out;
}

const GIB = 1024 ** 3;

/** "12 GB left" from the binary cap minus bytes already counted this window. */
export function capLeftLabel(capGb: number, usedBytes = 0): string | null {
  if (!(capGb > 0)) return null;
  const left = Math.max(0, capGb * GIB - usedBytes);
  const gb = left / GIB;
  if (gb >= 10) return `${Math.round(gb)} GB left`;
  if (gb >= 1) return `${gb.toFixed(1)} GB left`;
  return `${Math.max(1, Math.round(left / (1024 ** 2)))} MB left`;
}

/** One dashboard line, or null when the plan is off. */
export function tonightLine(
  plan: Pick<NightPlan, "enabled" | "start" | "end" | "cap_gb"> & { used_bytes?: number },
  waiting: number,
): string | null {
  if (!plan.enabled) return null;
  const parts = [`Tonight ${plan.start}–${plan.end}`];
  const left = capLeftLabel(plan.cap_gb, plan.used_bytes);
  if (left) parts.push(left);
  parts.push(`${waiting} waiting`);
  return parts.join(" · ");
}

export function isNightWaiting(job: Pick<Download, "night_queue" | "status">): boolean {
  return !!job.night_queue && job.status !== "completed";
}

export interface NightChip {
  label: string;
  tone: "waiting" | "active" | "capped";
}

/**
 * Status chip for a night job, or null when none applies. "Starts 02:00" while
 * the window is closed, "Night" while it is open, "Night limit reached" when the
 * window's data cap is spent.
 */
export function nightChip(
  job: Pick<Download, "night_queue" | "status"> & { error_code?: string },
  plan: { enabled: boolean; start: string; active: boolean; cap_reached: boolean } | undefined,
): NightChip | null {
  if (!job.night_queue || job.status === "completed" || !plan?.enabled) {
    return null;
  }
  if (job.error_code === "night_limit" || (plan.active && plan.cap_reached)) {
    return { label: "Night limit reached", tone: "capped" };
  }
  if (plan.active) return { label: "Night", tone: "active" };
  return { label: `Starts ${plan.start}`, tone: "waiting" };
}
