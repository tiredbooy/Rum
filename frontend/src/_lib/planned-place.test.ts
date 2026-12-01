import { describe, expect, it } from "vitest";
import { plannedPlace } from "./planned-place";

const rules = [
  { name: "Video", extensions: [".mkv"], dest_dir: "Videos" },
];

describe("plannedPlace", () => {
  it("uses the category folder when no folder was typed", () => {
    expect(
      plannedPlace({
        url: "https://cdn.example/movie.mkv",
        outDir: "/data",
        rules,
        categoriesOn: true,
      }),
    ).toEqual({ name: "movie.mkv", folder: "/data/Videos" });
  });

  it("keeps an explicit folder and a typed name", () => {
    expect(
      plannedPlace({
        url: "https://cdn.example/movie.mkv",
        filename: "film.mkv",
        destPath: "/keep",
        rules,
        categoriesOn: true,
      }),
    ).toEqual({ name: "film.mkv", folder: "/keep" });
  });
});
