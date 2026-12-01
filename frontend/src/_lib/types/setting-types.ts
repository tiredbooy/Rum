/** UI density mode. Mirrors config.Setting.UIDensity (Go). */
export type UIDensity = "comfortable" | "compact";

/**
 * How much the app logs. Mirrors config.Setting.LogLevel (Go). Only "debug"
 * changes observable behaviour today — it turns on the verbose per-download
 * trace in logs/debug.log; the rest leave it off.
 */
export type LogLevel = "debug" | "info" | "warn" | "error";

export interface Setting {
  confirm_on_exit?: boolean;
  silent?: boolean;
  out_dir?: string;
  speed_limit_kb?: number;
  max_parallel?: number;
  // connections: parallel connections (segments) per download, 1–16. More beats
  // per-connection CDN throttling. Mirrors config.Setting.Connections (Go).
  connections?: number;
  max_retries?: number;
  preferred_theme: "system" | "light" | "dark";
  // log_level: "debug" writes a verbose download trace to logs/debug.log.
  log_level?: LogLevel;
  // Desktop preferences (persisted via PATCH /api/v1/settings). snake_case to
  // match the Go json tags on config.Setting.
  launch_on_startup?: boolean;
  minimize_to_tray?: boolean;
  close_to_tray?: boolean;
  enable_clipboard_watch?: boolean;
  // notify_when_hidden: native notices for disk-full / failures / all-finished
  // while the window is hidden. Default true.
  notify_when_hidden?: boolean;

  // --- Reliability / integrity (defaults shown; Go: config.Setting) ---
  // verify_integrity: verify every finished download (server-free re-verify via
  // a stored full-file hash). Default true — this is the corruption fix.
  verify_integrity?: boolean;
  // block_private_hosts: opt-in SSRF guard; refuses downloads whose host
  // resolves to a loopback/link-local/private IP. Default false so LAN/NAS
  // downloads keep working.
  block_private_hosts?: boolean;

  // enable_categories mirrors the master auto-organize switch. It is edited
  // through PUT /settings/categories but GET /settings reports it too.
  enable_categories?: boolean;
  // scheduled_start_enabled mirrors the schedule toggle (PUT /settings/schedule).
  scheduled_start_enabled?: boolean;

  // --- Auto-retry / resume policy ---
  // auto_resume_on_reconnect / auto_resume_on_launch default true.
  auto_resume_on_reconnect?: boolean;
  auto_resume_on_launch?: boolean;
  // retry_backoff_sec: base exponential-backoff delay in seconds, clamped 1–60.
  retry_backoff_sec?: number;

  // --- Theme / appearance ---
  // accent_color: "" = app default, otherwise a #RRGGBB or #RGB hex color
  // (the backend rejects invalid values back to "").
  accent_color?: string;
  ui_density?: UIDensity;
  reduced_motion?: boolean;

  // --- Temp / partial handling ---
  // temp_dir: "" = write in-progress files next to the output, otherwise a dir
  // where partials live until the finished file is moved to out_dir.
  temp_dir?: string;
  // keep_partial_on_failure: keep partial data on a FAILED download so it can be
  // resumed/repaired (default true). Explicit deletes always remove partials.
  keep_partial_on_failure?: boolean;
  // prevent_sleep: keep the system awake (not the display) while downloading.
  // Default true.
  prevent_sleep?: boolean;
  // check_for_updates: look for a newer release at startup, once a day. Default
  // true. update_mirrors are URL prefixes tried when GitHub is unreachable
  // (empty = built-in list); edit in settings.json.
  check_for_updates?: boolean;
  update_mirrors?: string[];
  // ytdlp_path: explicit yt-dlp binary for video-page downloads ("" = PATH,
  // then Rum's own tools folder).
  ytdlp_path?: string;
}

/** GET /api/v1/finish-action: a sleep/shutdown countdown the user can cancel. */
export interface FinishPending {
  action: "sleep" | "shutdown";
  deadline_ms: number;
  seconds_left: number;
}

export interface SettingReq extends Partial<Setting> {
  post_download: {
    auto_open_dir?: boolean;
    action?: "none" | "shutdown" | "sleep" | "close";
  };
  file_confilict?: "rename" | "overwrite" | "skip";
  proxy?: string;
}

/* ------------------------------------------------------------------ */
/* Bandwidth schedule (GET|PUT /api/v1/settings/schedule)             */
/* ------------------------------------------------------------------ */

/**
 * A single bandwidth-window rule. JSON is snake_case on the wire:
 *   { start_hour, end_hour, limit_kbps, days? }
 * - start_hour / end_hour: 0–23 local hours (wrap-around allowed, e.g. 22→6).
 * - limit_kbps: kB/s cap, 0 = unlimited.
 * - days: 0=Sun..6=Sat; empty/omitted = every day.
 */
export interface SpeedRule {
  start_hour: number;
  end_hour: number;
  limit_kbps: number;
  days?: number[];
}

export interface ScheduleSettings {
  scheduled_start_enabled: boolean;
  rules: SpeedRule[];
}

/* ------------------------------------------------------------------ */
/* Categories (GET|PUT /api/v1/settings/categories)                   */
/* ------------------------------------------------------------------ */

/**
 * A category auto-organize rule. JSON: { name, extensions, dest_dir }.
 * - extensions: lower-case, dot-prefixed (e.g. ".mp4").
 * - dest_dir: absolute, or relative to the configured download directory.
 */
export interface CategoryRule {
  name: string;
  extensions: string[];
  dest_dir: string;
}

export interface CategorySettings {
  enabled: boolean;
  rules: CategoryRule[];
}

/* ------------------------------------------------------------------ */
/* Night plan (GET|PUT /api/v1/settings/night-plan)                   */
/* ------------------------------------------------------------------ */

/**
 * Daily night-internet window. Times are local "HH:MM"; end earlier than start
 * means the window crosses midnight. cap_gb 0 = no cap.
 */
export interface NightPlan {
  enabled: boolean;
  start: string;
  end: string;
  start_at_open: boolean;
  pause_at_close: boolean;
  cap_gb: number;
}

/** GET response: the saved plan plus the engine's live window state. */
export interface NightPlanState extends NightPlan {
  active: boolean;
  cap_reached: boolean;
  used_bytes?: number;
  next_start?: string;
}
