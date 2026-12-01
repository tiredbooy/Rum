import { SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar";
import { Outlet } from "react-router-dom";
import { AppSidebar } from "./Sidebar";
import { ConnectionBanner } from "@/components/connection-banner";
import { DiskFullAlert } from "./DiskFullAlert";
import { bannerMessage } from "@/_lib/network-banner";
import { useNetworkBanner } from "./useNetworkBanner";
import { RetryAllButton } from "@/features/dashboard/list-view/RetryAllButton";
import { FinishCountdownDialog } from "./FinishCountdownDialog";
import { UpdateNotice } from "./UpdateNotice";

/** Banners sit in their own tree so progress ticks do not re-paint the page. */
function ShellNotices() {
  const { kind, failed } = useNetworkBanner();
  const back = kind === "back";
  return (
    <>
      <ConnectionBanner
        online={kind === "none"}
        resetKey={kind}
        tone={back ? "success" : "warning"}
        message={bannerMessage(kind, failed)}
        action={kind === "offline" || back ? <RetryAllButton /> : undefined}
      />
      <UpdateNotice />
      <DiskFullAlert />
    </>
  );
}

export default function Layout() {
  return (
    <SidebarProvider defaultOpen={true}>
      <div className="flex h-dvh w-full min-h-0 overflow-hidden text-foreground">
        <AppSidebar />

        <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
          <header className="flex h-16 shrink-0 items-center gap-3 border-b border-border bg-sidebar px-4">
            <SidebarTrigger className="-ml-1" />
            <h2 className="text-lg font-semibold">Rum</h2>
          </header>

          <ShellNotices />

          <main className="min-h-0 flex-1 overflow-y-scroll overscroll-y-contain p-6">
            <Outlet />
          </main>
        </div>
      </div>
      <FinishCountdownDialog />
    </SidebarProvider>
  );
}
