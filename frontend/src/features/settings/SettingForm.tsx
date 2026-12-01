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
import { ScheduleEditor } from "./ScheduleEditor";
import { NightPlanEditor } from "./NightPlanEditor";
import { CategoryManager } from "./CategoryManager";
import { DesktopSettings } from "./DesktopSettings";
import { BackupSettings } from "./BackupSettings";
import { UpdateSettings } from "./UpdateSettings";
import { YtdlpSettings } from "./YtdlpSettings";

import { BrowserExtensionSettings } from "./BrowserExtensionSettings";
import { SettingsSection } from "./SettingsSection";

export function SettingsForm() {
  return (
    <div className="space-y-6">
      <div className="grid gap-6 md:grid-cols-2 xl:grid-cols-3">
        <SettingsSection eager>
          <GeneralSettings />
        </SettingsSection>
        <SettingsSection eager>
          <DownloadSettings />
        </SettingsSection>
        <SettingsSection eager>
          <PostDownloadSettings />
        </SettingsSection>
        <SettingsSection>
          <IntegritySettings />
        </SettingsSection>
        <SettingsSection>
          <AppearanceSettings />
        </SettingsSection>
        <SettingsSection>
          <StorageSettings />
        </SettingsSection>
        <SettingsSection>
          <YtdlpSettings />
        </SettingsSection>
      </div>

      <SettingsSection>
        <ScheduleEditor />
      </SettingsSection>
      <SettingsSection>
        <NightPlanEditor />
      </SettingsSection>
      <SettingsSection>
        <CategoryManager />
      </SettingsSection>
      <SettingsSection>
        <DesktopSettings />
      </SettingsSection>
      <SettingsSection>
        <UpdateSettings />
      </SettingsSection>
      <SettingsSection>
        <BackupSettings />
      </SettingsSection>
      <SettingsSection>
        <BrowserExtensionSettings />
      </SettingsSection>
    </div>
  );
}
