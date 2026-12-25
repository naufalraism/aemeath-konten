import { useState } from "react";
import { columns } from "../contents";
import { errorMessage } from "../messages";
import { Link } from "../router";
import { hooks } from "../server";

const weekdays = ["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"];
const iso = (y: number, m: number, d: number) => new Date(Date.UTC(y, m, d)).toISOString().slice(0, 10);

export default function Kalender() {
  const now = new Date();
  const [{ year, month }, setMonth] = useState({ year: now.getFullYear(), month: now.getMonth() });
  const days = new Date(Date.UTC(year, month + 1, 0)).getUTCDate();
  const blanks = (new Date(Date.UTC(year, month, 1)).getUTCDay() + 6) % 7; // the week starts on Monday
  const today = iso(now.getFullYear(), now.getMonth(), now.getDate());
  const contents = hooks.useGetApiContents({ query: { from: iso(year, month, 1), to: iso(year, month, days) } });

  function go(by: number) {
    const d = new Date(Date.UTC(year, month + by, 1));
    setMonth({ year: d.getUTCFullYear(), month: d.getUTCMonth() });
  }

  const name = new Date(Date.UTC(year, month, 1)).toLocaleDateString("id-ID", { month: "long", year: "numeric", timeZone: "UTC" });
  return (
    <section>
      <h1>Kalender</h1>
      <div className="month">
        <button className="secondary" onClick={() => go(-1)} aria-label="Bulan sebelumnya">
          ‹
        </button>
        <h2 aria-live="polite">{name}</h2>
        <button className="secondary" onClick={() => go(1)} aria-label="Bulan berikutnya">
          ›
        </button>
      </div>
      {contents.isError && <p role="alert">{errorMessage(contents.error)}</p>}
      {contents.data?.length === 0 && <p className="muted">Belum ada konten terjadwal di bulan ini.</p>}
      <div className="calendar">
        {weekdays.map((w) => (
          <span key={w} className="muted weekday">
            {w}
          </span>
        ))}
        {Array.from({ length: days }, (_, i) => {
          const date = iso(year, month, i + 1);
          const due = (contents.data ?? []).filter((c) => c.publish_on === date);
          return (
            <div
              key={date}
              className={["date", date === today && "today", due.length === 0 && "free"].filter(Boolean).join(" ")}
              data-date={date}
              style={i === 0 ? { gridColumnStart: blanks + 1 } : undefined}
            >
              <span className="muted">
                {i + 1}
                <span className="long"> {weekdays[(blanks + i) % 7]}</span>
              </span>
              {due.map((c) => (
                <Link key={c.id} to={`/konten/${c.id}`} className={`due ${c.status}`}>
                  {c.title} <small>{columns.find((k) => k.status === c.status)?.label}</small>
                </Link>
              ))}
            </div>
          );
        })}
      </div>
    </section>
  );
}
