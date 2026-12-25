import { day } from "../contents";
import { hooks } from "../server";

// Clicks per day as bars. Every bar names its day and number, for a mouse and
// for a screen reader.
export default function Klik({ id, days = 30 }: { id: number; days?: number }) {
  const clicks = hooks.useGetApiLinksByIdClicks({ path: { id }, query: { days } });
  if (!clicks.data) return null;
  const top = Math.max(1, ...clicks.data.map((d) => d.clicks));
  const total = clicks.data.reduce((sum, d) => sum + d.clicks, 0);
  const first = clicks.data[0];
  const last = clicks.data[clicks.data.length - 1];
  return (
    <figure className="clicks">
      <figcaption className="muted">
        {total} klik dalam {days} hari terakhir, paling banyak {total === 0 ? 0 : top} sehari
      </figcaption>
      <div className="bars" role="list">
        {clicks.data.map((d) => (
          <span key={d.day} role="listitem" aria-label={`${day(d.day)}: ${d.clicks} klik`} title={`${day(d.day)}: ${d.clicks} klik`}>
            <i style={{ height: `${(d.clicks / top) * 100}%` }} />
          </span>
        ))}
      </div>
      {first && last && (
        <div className="muted ends">
          <span>{day(first.day)}</span>
          <span>{day(last.day)}</span>
        </div>
      )}
    </figure>
  );
}
