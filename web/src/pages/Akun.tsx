import { type FormEvent, useState } from "react";
import type { User } from "../api/client";
import { hooks, refreshCsrf } from "../server";
import { errorMessage } from "../messages";

export default function Akun({ user, onLogout }: { user: User; onLogout: () => void }) {
  const [oldPassword, setOld] = useState("");
  const [newPassword, setNew] = useState("");
  const [repeat, setRepeat] = useState("");
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null);
  const change = hooks.usePutApiMePassword();
  const logout = hooks.usePostApiLogout();

  function submit(event: FormEvent) {
    event.preventDefault();
    setNote(null);
    if (newPassword !== repeat) {
      setNote({ ok: false, text: "Ulangi password baru dengan sama persis." });
      return;
    }
    change.mutate(
      { body: { old_password: oldPassword, new_password: newPassword } },
      {
        onSuccess: async () => {
          await refreshCsrf(); // a password change gives the session a new id
          setOld("");
          setNew("");
          setRepeat("");
          setNote({ ok: true, text: "Password sudah diganti. Perangkat lain harus masuk lagi." });
        },
        onError: (e) => setNote({ ok: false, text: errorMessage(e) }),
      },
    );
  }

  function out() {
    logout.mutate(undefined, {
      onSettled: async () => {
        await refreshCsrf();
        onLogout();
      },
    });
  }

  return (
    <section className="stack">
      <h1>Akun</h1>
      <p>
        {user.name} · {user.email}
      </p>

      <h2>Ganti password</h2>
      <form onSubmit={submit} className="stack">
        <label>
          Password lama
          <input type="password" autoComplete="current-password" value={oldPassword} onChange={(e) => setOld(e.target.value)} />
        </label>
        <label>
          Password baru (minimal 8 karakter)
          <input type="password" autoComplete="new-password" value={newPassword} onChange={(e) => setNew(e.target.value)} />
        </label>
        <label>
          Ulangi password baru
          <input type="password" autoComplete="new-password" value={repeat} onChange={(e) => setRepeat(e.target.value)} />
        </label>
        <button type="submit" disabled={change.isPending}>
          Simpan
        </button>
        {note && <p role={note.ok ? "status" : "alert"}>{note.text}</p>}
      </form>

      <button className="secondary" onClick={out} disabled={logout.isPending}>
        Keluar
      </button>
    </section>
  );
}
