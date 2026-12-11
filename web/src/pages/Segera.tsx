// A page that a later stage fills.
export default function Segera({ title, stage }: { title: string; stage: number }) {
  return (
    <section>
      <h1>{title}</h1>
      <p className="muted">Halaman ini dibuat di tahap {stage}.</p>
    </section>
  );
}
