import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, type PublicStatus as PublicStatusData } from "@/lib/api";

export function PublicStatusPage() {
  const [data, setData] = useState<PublicStatusData | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .publicStatus()
      .then(setData)
      .catch((e: Error) => setError(e.message));
  }, []);

  return (
    <div className="mx-auto flex min-h-screen max-w-3xl flex-col px-4 py-16">
      <header className="mb-10">
        <p className="mb-2 text-xs uppercase tracking-[0.2em]" style={{ color: "var(--fg-muted)" }}>
          System status
        </p>
        <h1 className="text-4xl font-semibold tracking-tight" style={{ fontFamily: "var(--font-display)" }}>
          {data?.title ?? "Status"}
        </h1>
        {data?.blurb ? (
          <p className="mt-3 max-w-xl text-base" style={{ color: "var(--fg-muted)" }}>
            {data.blurb}
          </p>
        ) : null}
      </header>

      <section
        className="rounded-2xl border p-6"
        style={{ borderColor: "var(--border)", background: "var(--bg-elevated)" }}
      >
        {error ? (
          <p style={{ color: "var(--danger)" }}>{error}</p>
        ) : (
          <>
            <div className="text-sm uppercase tracking-wide" style={{ color: "var(--fg-muted)" }}>
              Current status
            </div>
            <div className="mt-2 text-2xl font-medium capitalize">{data?.overall ?? "…"}</div>
            <p className="mt-3" style={{ color: "var(--fg-muted)" }}>
              {data?.message ?? "Loading…"}
            </p>
          </>
        )}
      </section>

      <p className="mt-auto pt-12 text-sm" style={{ color: "var(--fg-muted)" }}>
        <Link to="/admin" className="underline-offset-2 hover:underline">
          Admin
        </Link>
      </p>
    </div>
  );
}
