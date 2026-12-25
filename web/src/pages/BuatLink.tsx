import { type FormEvent, useState } from "react";
import { errorMessage } from "../messages";
import { hooks } from "../server";

export default function BuatLink({ contentId }: { contentId?: number }) {
  const [code, setCode] = useState("");
  const [target, setTarget] = useState("https://");
  const [error, setError] = useState<string | null>(null);
  const add = hooks.usePostApiLinks();

  function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    add.mutate(
      { body: { code: code.trim().toLowerCase(), target: target.trim(), content_id: contentId ?? null } },
      {
        onSuccess: () => {
          setCode("");
          setTarget("https://");
        },
        onError: (e) => setError(errorMessage(e)),
      },
    );
  }

  return (
    <form onSubmit={submit} className="add">
      <label>
        Kode
        <input value={code} onChange={(e) => setCode(e.target.value)} placeholder="ep1" />
      </label>
      <label className="grow">
        Tujuan
        <input value={target} onChange={(e) => setTarget(e.target.value)} inputMode="url" />
      </label>
      <button type="submit" disabled={add.isPending}>
        Buat link
      </button>
      {error && <p role="alert">{error}</p>}
    </form>
  );
}
