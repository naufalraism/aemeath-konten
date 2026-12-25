import { useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useRef, useState } from "react";
import type { Content } from "../api/client";
import { columns, day, type Kind, kinds, sessionEnded, type Status } from "../contents";
import { errorMessage } from "../messages";
import { Link, navigate } from "../router";
import { hooks } from "../server";
import BuatLink from "./BuatLink";
import Klik from "./Klik";

function size(bytes: number): string {
  return bytes < 1 << 20 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / (1 << 20)).toFixed(1)} MB`;
}

export default function Detail({ id }: { id: number }) {
  const queryClient = useQueryClient();
  const detail = hooks.useGetApiContentsById({ path: { id } }, { retry: false });
  const users = hooks.useGetApiUsers();
  const links = hooks.useGetApiLinks();
  const move = hooks.usePutApiContentsByIdMove();
  const remove = hooks.useDeleteApiContentsById();
  const upload = hooks.usePostApiContentsByIdAttachments();
  const removeFile = hooks.useDeleteApiAttachmentsById();
  const comment = hooks.usePostApiContentsByIdComments();
  const file = useRef<HTMLInputElement>(null);
  const [text, setText] = useState("");
  const [sure, setSure] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (detail.isPending) return <p className="muted">Memuat…</p>;
  if (!detail.data) return <p role="alert">{errorMessage(detail.error)}</p>;

  const { content } = detail.data;
  const names = new Map(users.data?.map((u) => [u.id, u.name]));
  const mine = (links.data ?? []).filter((l) => l.content_id === id);

  // The new state comes back through "changed" (see App), like everyone's.
  function failed(e: unknown) {
    if (sessionEnded(e)) queryClient.invalidateQueries({ queryKey: ["getApiMe"] });
    setError(errorMessage(e));
  }
  const report = { onError: failed };

  function send() {
    const picked = file.current?.files?.[0];
    setError(null);
    if (!picked) {
      setError("Pilih file dulu.");
      return;
    }
    if (picked.size > 50 << 20) {
      setError("File terlalu besar. Paling besar 50MB.");
      return;
    }
    upload.mutate(
      { path: { id }, form: { file: picked } },
      { ...report, onSuccess: () => file.current && (file.current.value = "") },
    );
  }

  function say(event: FormEvent) {
    event.preventDefault();
    setError(null);
    comment.mutate({ path: { id }, body: { body: text } }, { ...report, onSuccess: () => setText("") });
  }

  return (
    <section className="detail">
      <p>
        <Link to="/">‹ Papan</Link>
      </p>
      {error && <p role="alert">{error}</p>}
      <Isian content={content} users={users.data ?? []} onError={failed} onStart={() => setError(null)} />

      <label className="status">
        Status
        <select
          value={content.status}
          onChange={(e) => {
            setError(null);
            // Past the end means the bottom of the column.
            move.mutate({ path: { id }, body: { status: e.target.value as Status, position: 1_000_000 } }, report);
          }}
        >
          {columns.map((k) => (
            <option key={k.status} value={k.status}>
              {k.label}
            </option>
          ))}
        </select>
      </label>

      <h2>Lampiran</h2>
      <div className="files">
        {(detail.data.attachments ?? []).map((a) => {
          const address = `/api/attachments/${a.id}/file`;
          return (
            <figure key={a.id}>
              {a.type.startsWith("video/") ? (
                <video src={address} controls preload="metadata" />
              ) : (
                <a href={address} target="_blank" rel="noreferrer">
                  <img src={address} alt={a.name} />
                </a>
              )}
              <figcaption className="small">
                {a.name} <span className="muted">{size(a.size)}</span>
              </figcaption>
              <button className="secondary" onClick={() => removeFile.mutate({ path: { id: a.id } }, report)}>
                Hapus lampiran
              </button>
            </figure>
          );
        })}
      </div>
      <div className="add">
        <label>
          Gambar (PNG, JPG, WebP) atau video MP4, paling besar 50 MB
          <input ref={file} type="file" accept="image/png,image/jpeg,image/webp,video/mp4" />
        </label>
        <button onClick={send} disabled={upload.isPending}>
          {upload.isPending ? "Mengunggah…" : "Unggah"}
        </button>
      </div>

      <h2>Shortlink</h2>
      {mine.map((l) => (
        <div key={l.id}>
          <strong>/r/{l.code}</strong> → <span className="muted">{l.target}</span>
          {!l.active && " (nonaktif)"}
          <Klik id={l.id} />
        </div>
      ))}
      <BuatLink contentId={id} />

      <h2>Komentar</h2>
      <ul className="comments">
        {(detail.data.comments ?? []).map((k) => (
          <li key={k.id}>
            <strong>{names.get(k.user_id) ?? "…"}</strong> <span className="muted small">{new Date(k.created_at).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" })}</span>
            <p>{k.body}</p>
          </li>
        ))}
      </ul>
      <form onSubmit={say} className="add">
        <label className="grow">
          Tulis komentar
          <textarea rows={2} value={text} onChange={(e) => setText(e.target.value)} />
        </label>
        <button type="submit" disabled={comment.isPending}>
          Kirim
        </button>
      </form>

      <h2>Hapus</h2>
      {sure ? (
        <p>
          Konten ini, lampiran dan komentarnya hilang selamanya. Shortlink-nya tetap ada.{" "}
          <button className="danger" onClick={() => remove.mutate({ path: { id } }, { ...report, onSuccess: () => navigate("/") })}>
            Ya, hapus
          </button>{" "}
          <button className="secondary" onClick={() => setSure(false)}>
            Batal
          </button>
        </p>
      ) : (
        <button className="secondary" onClick={() => setSure(true)}>
          Hapus konten
        </button>
      )}
    </section>
  );
}

// The fields that are saved together. Only what was changed here is kept as a
// draft and sent, so a change by someone else shows up in the other fields and
// is never overwritten.
type Draft = Partial<{ title: string; caption: string; kind: Kind; publish_on: string; pic_id: number }>;

function Isian({ content, users, onError, onStart }: { content: Content; users: { id: number; name: string }[]; onError: (e: unknown) => void; onStart: () => void }) {
  const [draft, setDraft] = useState<Draft>({});
  const [saved, setSaved] = useState(false);
  const change = hooks.usePatchApiContentsById();
  const now = { title: content.title, caption: content.caption, kind: content.kind as Kind, publish_on: content.publish_on ?? "", pic_id: content.pic_id, ...draft };
  const dirty = Object.keys(draft).length > 0;

  function set(part: Draft) {
    setSaved(false);
    setDraft((old) => ({ ...old, ...part }));
  }

  function save(event: FormEvent) {
    event.preventDefault();
    onStart();
    change.mutate(
      { path: { id: content.id }, body: draft },
      {
        onSuccess: () => {
          setDraft({});
          setSaved(true);
        },
        onError,
      },
    );
  }

  return (
    <form onSubmit={save} className="stack wide">
      <label>
        Judul
        <input className="title" value={now.title} onChange={(e) => set({ title: e.target.value })} />
      </label>
      <label>
        Caption ({now.caption.length}/2200)
        <textarea rows={5} value={now.caption} onChange={(e) => set({ caption: e.target.value })} />
      </label>
      <div className="add">
        <label>
          Jenis
          <select value={now.kind} onChange={(e) => set({ kind: e.target.value as Kind })}>
            {kinds.map((k) => (
              <option key={k.kind} value={k.kind}>
                {k.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          Tayang {content.publish_on ? `(tersimpan: ${day(content.publish_on)})` : "(belum dijadwalkan)"}
          <input type="date" value={now.publish_on} onChange={(e) => set({ publish_on: e.target.value })} />
        </label>
        <label>
          Dikerjakan
          <select value={now.pic_id} onChange={(e) => set({ pic_id: Number(e.target.value) })}>
            {users.map((u) => (
              <option key={u.id} value={u.id}>
                {u.name}
              </option>
            ))}
          </select>
        </label>
        <button type="submit" disabled={!dirty || change.isPending}>
          Simpan
        </button>
        {saved && !dirty && <span role="status">Tersimpan</span>}
      </div>
    </form>
  );
}
