// components/SettingsForm.tsx
//
// Thin layout that composes the self-contained settings cards. Each card owns
// its own data (useSettings/useSchedule/useCategories) and persistence, so
// editing one card never re-renders the others — this is what keeps the page
// responsive (previously a single shared `form` state here re-rendered every
// heavy card on each keystroke). All cards save live, matching the Appearance
// card's behaviour.
import { GeneralSettings } from "./GeneralSettings";
import { DownloadSettings } from "./DownloadSettings";
import { PostDownloadSettings } from "./PostDownloadSettings";
import { IntegritySettings } from "./IntegritySettings";
import { AppearanceSettings } from "./AppearanceSettings";
import { StorageSettings } from "./StorageSettings";
import { SiteRules } from "./SiteRules";
import { ScheduleEditor } from "./ScheduleEditor";
import { NightPlanEditor } from "./NightPlanEditor";
import { CategoryManager } from "./CategoryManager";
import { DesktopSettings } from "./DesktopSettings";
import { BackupSettings } from "./BackupSettings";
import { UpdateSettings } from "./UpdateSettings";
import { YtdlpSettings } from "./YtdlpSettings";

import { BrowserExtensionSettings } from "./BrowserExtensionSettings";
import { SettingsSection } from "./SettingsSection";
import type { ReactNode } from "react";

function SettingsGroup({
  title,
  children,
  open = false,
}: {
  title: string;
  children: ReactNode;
  open?: boolean;
}) {
  return (
    <details open={open} className="rounded-xl border border-border">
      <summary className="min-h-11 cursor-pointer list-none px-4 py-3 text-sm font-medium [&::-webkit-details-marker]:hidden">
        {title}
      </summary>
      <div className="grid gap-6 px-4 pb-4 md:grid-cols-2">{children}</div>
    </details>
  );
}

export function SettingsForm() {
  return (
    <div className="space-y-3">
      <SettingsGroup title="Downloads" open>
        <SettingsSection eager><DownloadSettings /></SettingsSection>
        <SettingsSection eager><PostDownloadSettings /></SettingsSection>
        <SettingsSection><IntegritySettings /></SettingsSection>
        <SettingsSection><YtdlpSettings /></SettingsSection>
      </SettingsGroup>
      <SettingsGroup title="Schedule">
        <SettingsSection><ScheduleEditor /></SettingsSection>
        <SettingsSection><NightPlanEditor /></SettingsSection>
      </SettingsGroup>
      <SettingsGroup title="Files">
        <SettingsSection><GeneralSettings /></SettingsSection>
        <SettingsSection><StorageSettings /></SettingsSection>
        <SettingsSection><SiteRules /></SettingsSection>
        <SettingsSection><CategoryManager /></SettingsSection>
        <SettingsSection><BackupSettings /></SettingsSection>
      </SettingsGroup>
      <SettingsGroup title="App">
        <SettingsSection><AppearanceSettings /></SettingsSection>
        <SettingsSection><DesktopSettings /></SettingsSection>
        <SettingsSection><UpdateSettings /></SettingsSection>
        <SettingsSection><BrowserExtensionSettings /></SettingsSection>
      </SettingsGroup>
    </div>
  );
}
