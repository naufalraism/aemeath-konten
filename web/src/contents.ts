import { ApiError } from "./api/client";

export type Status = "ide" | "draf" | "siap" | "tayang";
export type Kind = "story" | "reel" | "post";

export const columns: { status: Status; label: string }[] = [
  { status: "ide", label: "Ide" },
  { status: "draf", label: "Draf" },
  { status: "siap", label: "Siap" },
  { status: "tayang", label: "Tayang" },
];

export const kinds: { kind: Kind; label: string }[] = [
  { kind: "reel", label: "Reel" },
  { kind: "story", label: "Story" },
  { kind: "post", label: "Post" },
];

// "2026-12-31" as "31 Des 2026". The day is read as UTC and written as UTC,
// so no time zone can shift it.
export function day(date: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
}

// The session is gone (the server restarted): the app shows the login page.
export function sessionEnded(e: unknown): boolean {
  return e instanceof ApiError && (e.status === 401 || e.status === 403);
}
