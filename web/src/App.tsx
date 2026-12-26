import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { hooks, refreshCsrf } from "./server";
import Akun from "./pages/Akun";
import Detail from "./pages/Detail";
import Kalender from "./pages/Kalender";
import Links from "./pages/Links";
import Login from "./pages/Login";
import Papan from "./pages/Papan";
import { Link, navigate, usePath } from "./router";

const pages = [
  { to: "/", label: "Papan" },
  { to: "/kalender", label: "Kalender" },
  { to: "/link", label: "Link" },
  { to: "/akun", label: "Akun" },
];

export default function App() {
  const queryClient = useQueryClient();
  const path = usePath();
  const [ready, setReady] = useState(false);

  // The CSRF token first: every write needs it.
  useEffect(() => {
    refreshCsrf().finally(() => setReady(true));
  }, []);

  // Coming back to this tab checks the login again, but only for someone who
  // was logged in. For a visitor, that check would replace the login form with
  // "Memuat…" and empty what was typed.
  const wasLoggedIn = (query: { state: { data?: unknown } }) => query.state.data !== undefined;
  const me = hooks.useGetApiMe({ enabled: ready, retry: false, refetchOnWindowFocus: wasLoggedIn, refetchOnReconnect: wasLoggedIn });
  const reload = () => queryClient.invalidateQueries({ queryKey: ["getApiMe"] });

  // The server says "changed" after every write, by anyone, and once at each
  // (re)connection; the browser reconnects by itself. Everything on screen
  // is then asked again, except who is logged in.
  //
  // The browser gives up when the answer is an error: this device was logged
  // out (the password changed elsewhere), or the server is away. So ask who is
  // logged in, which shows the login page if needed, and otherwise try again.
  const loggedIn = me.data !== undefined && me.error?.status !== 401;
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!loggedIn) return;
    const events = new EventSource("/api/events");
    events.addEventListener("changed", () =>
      queryClient.invalidateQueries({ predicate: (q) => q.queryKey[0] !== "getApiMe" }),
    );
    let retry: ReturnType<typeof setTimeout> | undefined;
    events.addEventListener("error", () => {
      if (events.readyState !== EventSource.CLOSED) return;
      queryClient.invalidateQueries({ queryKey: ["getApiMe"] });
      retry = setTimeout(() => setAttempt((n) => n + 1), 3000);
    });
    return () => {
      clearTimeout(retry);
      events.close();
    };
  }, [loggedIn, attempt, queryClient]);

  if (!ready || me.isPending) return <p className="center muted">Memuat…</p>;
  // A server that is away for a moment does not close the page someone is
  // typing in: the last known user stays, unless the login itself ended.
  if (me.isError && (me.error.status === 401 || !me.data)) {
    if (me.error.status === 401) return <Login onLogin={() => { navigate("/"); reload(); }} />;
    return <p className="center" role="alert">Tidak bisa terhubung ke server.</p>;
  }

  const content = /^\/konten\/(\d+)$/.exec(path)?.[1];
  let page;
  switch (path) {
    case "/":
      page = <Papan user={me.data} />;
      break;
    case "/kalender":
      page = <Kalender />;
      break;
    case "/link":
      page = <Links />;
      break;
    case "/akun":
      page = <Akun user={me.data} onLogout={() => { queryClient.clear(); navigate("/"); reload(); }} />;
      break;
    default:
      page = content ? <Detail key={content} id={Number(content)} /> : <h1>Halaman tidak ada</h1>;
  }

  return (
    <div className="layout">
      <nav>
        <strong>Aemeath Konten</strong>
        {pages.map((p) => (
          <Link key={p.to} to={p.to} className={p.to === path ? "active" : undefined}>
            {p.label}
          </Link>
        ))}
        <span className="muted user">{me.data.name}</span>
      </nav>
      <main>{page}</main>
    </div>
  );
}
