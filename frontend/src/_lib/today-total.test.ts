import { describe, expect, it } from "vitest";
import { bytesFinishedToday, todayLabel } from "./today-total";

describe("bytesFinishedToday", () => {
  const now = new Date("2026-12-01T15:00:00");
  it("sums only files finished today", () => {
    const n = bytesFinishedToday(
      [
        { status: "completed", completed_at: "2026-12-01T01:00:00", total_size: 100 },
        { status: "completed", completed_at: "2026-11-30T23:00:00", total_size: 900 },
        { status: "running", completed_at: "2026-12-01T02:00:00", total_size: 50 },
      ],
      now,
    );
    expect(n).toBe(100);
    expect(todayLabel(100)).toBe("Today 0 MB");
  });
});
