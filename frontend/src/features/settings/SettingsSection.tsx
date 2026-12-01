import { useEffect, useRef, useState, type ReactNode } from "react";

interface Props {
  children: ReactNode;
  /** Mount immediately (above-the-fold cards). */
  eager?: boolean;
}

/**
 * Keeps off-screen settings cards out of the layout/paint tree until they
 * approach the viewport. Once shown they stay mounted so draft fields survive.
 */
export function SettingsSection({ children, eager = false }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const [show, setShow] = useState(eager);

  useEffect(() => {
    if (show) return;
    const el = ref.current;
    if (!el) return;
    const io = new IntersectionObserver(
      ([entry]) => {
        if (!entry?.isIntersecting) return;
        setShow(true);
        io.disconnect();
      },
      { rootMargin: "240px 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [show]);

  return (
    <div ref={ref} className="rum-settings-section">
      {show ? children : <div className="min-h-48" aria-hidden />}
    </div>
  );
}
