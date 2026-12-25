import { useQueryClient } from "@tanstack/react-query";
import { type DragEvent, type FormEvent, useState } from "react";
import type { Content, User } from "../api/client";
import { columns, day, type Kind, kinds, sessionEnded, type Status } from "../contents";
import { errorMessage } from "../messages";
import { Link } from "../router";
import { hooks } from "../server";

// The hook's key: the route's name, then its input (the board has none).
const board = ["getApiContents", undefined];

// The board after a move, the way the server will answer it: position counts
// the other cards of the new column.
function moved(contents: Content[], id: number, status: Status, position: number): Content[] {
  const card = contents.find((c) => c.id === id);
  if (!card) return contents;
  const rest = contents.filter((c) => c.id !== id);
  const column = rest.filter((c) => c.status === status);
  column.splice(position, 0, { ...card, status });
  return [...rest.filter((c) => c.status !== status), ...column];
}

export default function Papan({ user }: { user: User }) {
  const queryClient = useQueryClient();
  const contents = hooks.useGetApiContents();
  const users = hooks.useGetApiUsers();
  const move = hooks.usePutApiContentsByIdMove();
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState<number | null>(null);
  const [over, setOver] = useState<{ status: Status; position: number } | null>(null);

  // A session that ended (the server restarted) shows the login page again.
  function failed(e: unknown) {
    if (sessionEnded(e)) queryClient.invalidateQueries({ queryKey: ["getApiMe"] });
    setError(errorMessage(e));
  }

  async function moveTo(id: number, status: Status, position: number) {
    setError(null);
    // Show the move at once; the server's answer, or its refusal, follows.
    await queryClient.cancelQueries({ queryKey: ["getApiContents"] });
    queryClient.setQueryData<Content[]>(board, (old) => old && moved(old, id, status, position));
    move.mutate(
      { path: { id }, body: { status, position } },
      { onError: failed, onSettled: () => queryClient.invalidateQueries({ queryKey: ["getApiContents"] }) },
    );
  }

  if (contents.isPending) return <p className="muted">Memuat…</p>;
  if (contents.isError) return <p role="alert">{errorMessage(contents.error)}</p>;

  const all = contents.data ?? [];
  const names = new Map(users.data?.map((u) => [u.id, u.name]));

  function drop(event: DragEvent) {
    event.preventDefault();
    if (dragging !== null && over) moveTo(dragging, over.status, over.position);
    setDragging(null);
    setOver(null);
  }

  return (
    <section>
      <h1>Papan</h1>
      <TambahIde user={user} users={users.data ?? []} onError={failed} onStart={() => setError(null)} />
      {error && <p role="alert">{error}</p>}
      <div className="board">
        {columns.map(({ status, label }) => {
          const cards = all.filter((c) => c.status === status);
          // Where a card can land: counted without the card being dragged.
          const others = cards.filter((c) => c.id !== dragging);
          const lineAt = over?.status === status ? over.position : -1;
          return (
            <div
              key={status}
              className="column"
              data-status={status}
              onDragOver={(e) => {
                e.preventDefault();
                setOver({ status, position: others.length });
              }}
              onDrop={drop}
            >
              <h2>
                {label} <span className="muted">{cards.length}</span>
              </h2>
              {cards.map((c) => {
                const place = others.indexOf(c);
                return (
                  <article
                    key={c.id}
                    className={[
                      "card",
                      c.id === dragging && "dragging",
                      place >= 0 && lineAt === place && "line-above",
                      place >= 0 && place === others.length - 1 && lineAt === others.length && "line-below",
                    ]
                      .filter(Boolean)
                      .join(" ")}
                    draggable
                    onDragStart={(e) => {
                      e.dataTransfer.effectAllowed = "move";
                      e.dataTransfer.setData("text/plain", c.title);
                      setDragging(c.id);
                    }}
                    onDragEnd={() => {
                      setDragging(null);
                      setOver(null);
                    }}
                    onDragOver={(e) => {
                      e.preventDefault();
                      e.stopPropagation();
                      if (place < 0) return; // over itself: keep the last place
                      const box = e.currentTarget.getBoundingClientRect();
                      const lower = e.clientY > box.top + box.height / 2;
                      setOver({ status, position: lower ? place + 1 : place });
                    }}
                  >
                    <strong>
                      <Link to={`/konten/${c.id}`}>{c.title}</Link>
                    </strong>
                    <span className="muted">
                      {kinds.find((k) => k.kind === c.kind)?.label ?? c.kind} · {names.get(c.pic_id) ?? "…"}
                    </span>
                    {c.publish_on && <span className="muted">{day(c.publish_on)}</span>}
                    {/* Dragging does not work on a phone or with a keyboard; this does. */}
                    <select
                      aria-label={`Pindahkan ${c.title}`}
                      value={status}
                      onChange={(e) => {
                        const to = e.target.value as Status;
                        moveTo(c.id, to, all.filter((x) => x.status === to).length);
                      }}
                    >
                      {columns.map((k) => (
                        <option key={k.status} value={k.status}>
                          {k.label}
                        </option>
                      ))}
                    </select>
                  </article>
                );
              })}
              {cards.length === 0 && <p className="muted empty">Belum ada konten</p>}
            </div>
          );
        })}
      </div>
    </section>
  );
}

function TambahIde({ user, users, onError, onStart }: { user: User; users: { id: number; name: string }[]; onError: (e: unknown) => void; onStart: () => void }) {
  const queryClient = useQueryClient();
  const [title, setTitle] = useState("");
  const [kind, setKind] = useState<Kind>("reel");
  const [publishOn, setPublishOn] = useState("");
  const [pic, setPic] = useState(user.id);
  const add = hooks.usePostApiContents();

  function submit(event: FormEvent) {
    event.preventDefault();
    onStart();
    add.mutate(
      { body: { title, kind, publish_on: publishOn || null, pic_id: pic } },
      {
        onSuccess: () => {
          setTitle("");
          setPublishOn("");
          queryClient.invalidateQueries({ queryKey: ["getApiContents"] });
        },
        onError,
      },
    );
  }

  return (
    <form onSubmit={submit} className="add">
      <label className="grow">
        Judul
        <input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Ide konten baru" />
      </label>
      <label>
        Jenis
        <select value={kind} onChange={(e) => setKind(e.target.value as Kind)}>
          {kinds.map((k) => (
            <option key={k.kind} value={k.kind}>
              {k.label}
            </option>
          ))}
        </select>
      </label>
      <label>
        Tayang (opsional)
        <input type="date" value={publishOn} onChange={(e) => setPublishOn(e.target.value)} />
      </label>
      <label>
        Dikerjakan
        <select value={pic} onChange={(e) => setPic(Number(e.target.value))}>
          {(users.length > 0 ? users : [user]).map((u) => (
            <option key={u.id} value={u.id}>
              {u.name}
            </option>
          ))}
        </select>
      </label>
      <button type="submit" disabled={add.isPending}>
        Tambah ide
      </button>
    </form>
  );
}
