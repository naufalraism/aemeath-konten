import { type FormEvent, useState } from "react";
import { postApiLoginBodySchema } from "../api/schemas";
import { hooks, refreshCsrf } from "../server";
import { errorMessage } from "../messages";

export default function Login({ onLogin }: { onLogin: () => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const login = hooks.usePostApiLogin();

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const body = { email: email.trim(), password };
    // The same rules as the server, checked in the browser first.
    if (!postApiLoginBodySchema.safeParse(body).success) {
      setError("Isi email dan password dengan benar.");
      return;
    }
    // A new token first: when the session ended while the page was open (the
    // server restarted), the token from before is refused.
    try {
      await refreshCsrf();
    } catch (e) {
      setError(errorMessage(e));
      return;
    }
    login.mutate(
      { body },
      {
        onSuccess: async () => {
          await refreshCsrf(); // the session, and its token, changed at login
          onLogin();
        },
        onError: (e) => setError(errorMessage(e)),
      },
    );
  }

  return (
    <main className="login">
      <h1>Aemeath Konten</h1>
      <form onSubmit={submit} className="stack">
        <label>
          Email
          <input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label>
          Password
          <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        <button type="submit" disabled={login.isPending}>
          {login.isPending ? "Masuk…" : "Masuk"}
        </button>
        {error && <p role="alert">{error}</p>}
      </form>
    </main>
  );
}
