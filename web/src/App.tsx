import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { hooks, refreshCsrf } from "./server";
import Akun from "./pages/Akun";
import Login from "./pages/Login";
import Papan from "./pages/Papan";
import Segera from "./pages/Segera";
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

  if (!ready || me.isPending) return <p className="center muted">Memuat…</p>;
  // A server that is away for a moment does not close the page someone is
  // typing in: the last known user stays, unless the login itself ended.
  if (me.isError && (me.error.status === 401 || !me.data)) {
    if (me.error.status === 401) return <Login onLogin={() => { navigate("/"); reload(); }} />;
    return <p className="center" role="alert">Tidak bisa terhubung ke server.</p>;
  }

  let page;
  switch (path) {
    case "/":
      page = <Papan user={me.data} />;
      break;
    case "/kalender":
      page = <Segera title="Kalender" stage={4} />;
      break;
    case "/link":
      page = <Segera title="Link" stage={5} />;
      break;
    case "/akun":
      page = <Akun user={me.data} onLogout={() => { queryClient.clear(); navigate("/"); reload(); }} />;
      break;
    default:
      page = <Segera title="Halaman tidak ada" stage={0} />;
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
