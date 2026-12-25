import { Fragment, useState } from "react";
import { errorMessage } from "../messages";
import { Link } from "../router";
import { hooks } from "../server";
import BuatLink from "./BuatLink";
import Klik from "./Klik";

export default function Links() {
  const links = hooks.useGetApiLinks();
  const contents = hooks.useGetApiContents({});
  const change = hooks.usePatchApiLinksById();
  const [byClicks, setByClicks] = useState(false);
  const [open, setOpen] = useState<number | null>(null);
  const [copied, setCopied] = useState<number | null>(null);

  if (links.isPending) return <p className="muted">Memuat…</p>;
  if (links.isError) return <p role="alert">{errorMessage(links.error)}</p>;

  const titles = new Map(contents.data?.map((c) => [c.id, c.title]));
  const rows = [...(links.data ?? [])];
  if (byClicks) rows.sort((a, b) => b.clicks - a.clicks);

  async function copy(id: number, address: string) {
    try {
      await navigator.clipboard.writeText(address);
      setCopied(id);
    } catch {
      // Browsers only allow this on https and localhost.
      window.prompt("Salin alamat ini:", address);
    }
  }

  return (
    <section>
      <h1>Link</h1>
      <BuatLink />
      {change.isError && <p role="alert">{errorMessage(change.error)}</p>}
      {rows.length === 0 ? (
        <p className="muted">Belum ada link.</p>
      ) : (
        <>
          <label className="check">
            <input type="checkbox" checked={byClicks} onChange={(e) => setByClicks(e.target.checked)} />
            Urutkan menurut klik
          </label>
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Link</th>
                  <th>Konten</th>
                  <th className="num">Klik</th>
                  <th className="num">7 hari</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {rows.map((l) => {
                  const address = `${window.location.origin}/r/${l.code}`;
                  return (
                    <Fragment key={l.id}>
                      <tr className={l.active ? undefined : "off"}>
                        <td>
                          <strong>/r/{l.code}</strong>
                          <br />
                          <span className="muted small">{l.target}</span>
                        </td>
                        <td>{l.content_id ? <Link to={`/konten/${l.content_id}`}>{titles.get(l.content_id) ?? "…"}</Link> : "–"}</td>
                        <td className="num">{l.clicks}</td>
                        <td className="num">{l.clicks_week}</td>
                        <td className="actions">
                          <button className="secondary" onClick={() => copy(l.id, address)}>
                            {copied === l.id ? "Tersalin" : "Salin"}
                          </button>
                          <button className="secondary" onClick={() => setOpen(open === l.id ? null : l.id)} aria-expanded={open === l.id}>
                            Grafik
                          </button>
                          <button className="secondary" onClick={() => change.mutate({ path: { id: l.id }, body: { active: !l.active } })}>
                            {l.active ? "Nonaktifkan" : "Aktifkan"}
                          </button>
                        </td>
                      </tr>
                      {open === l.id && (
                        <tr>
                          <td colSpan={5}>
                            <Klik id={l.id} />
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  );
}
