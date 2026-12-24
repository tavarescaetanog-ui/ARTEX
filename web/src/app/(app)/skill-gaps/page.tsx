"use client";

import { useCallback, useEffect, useState } from "react";

import { t } from "@/i18n";

type Gap = {
  skill_slug: string;
  gap_type: string;
  occurrences: number;
  example_trigger: string;
  last_seen: string;
};

type Lesson = { id: number; skill_slug: string; gap_type: string; trigger: string };

export default function SkillGapsPage() {
  const [gaps, setGaps] = useState<Gap[]>([]);
  const [pending, setPending] = useState<Lesson[]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    const res = await fetch("/api/skill-gaps", { credentials: "same-origin" });
    if (!res.ok) {
      setError(t(res.status === 401 ? "rsi.error.auth" : "rsi.error.list"));
      return;
    }
    const body = await res.json();
    setGaps(body.gaps ?? []);
    setPending(body.pending_lessons ?? []);
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const decide = async (id: number, action: "approve" | "reject") => {
    const question = t("rsi.confirm")
      .replace("{action}", t(`rsi.action.${action}`))
      .replace("{id}", String(id));
    if (!window.confirm(question)) {
      return;
    }
    const res = await fetch(`/api/skill-gaps/${id}/${action}`, {
      method: "POST",
      credentials: "same-origin",
    });
    if (!res.ok) {
      setError(t(res.status === 404 ? "rsi.error.not_found" : "rsi.error.decide"));
      return;
    }
    await load();
  };

  return (
    <main className="p-6 space-y-6">
      <header>
        <h1 className="text-xl font-semibold">{t("rsi.title")}</h1>
        <p className="text-sm opacity-70">{t("rsi.subtitle")}</p>
      </header>
      {error && <p className="text-sm text-red-600">{error}</p>}
      <section className="space-y-2">
        <h2 className="font-medium">{t("rsi.status.pending")}</h2>
        {pending.length === 0 ? (
          <p className="text-sm opacity-70">{t("rsi.empty")}</p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left">
                <th>{t("rsi.column.skill")}</th>
                <th>{t("rsi.column.gap")}</th>
                <th>{t("rsi.column.trigger")}</th>
                <th>{t("rsi.column.actions")}</th>
              </tr>
            </thead>
            <tbody>
              {pending.map((l) => (
                <tr key={l.id} className="border-t">
                  <td className="py-1 font-mono">{l.skill_slug}</td>
                  <td>{t(`rsi.gap_type.${l.gap_type}`)}</td>
                  <td className="opacity-80">{l.trigger}</td>
                  <td className="space-x-2 whitespace-nowrap">
                    <button type="button" onClick={() => decide(l.id, "approve")}>
                      {t("rsi.action.approve")}
                    </button>
                    <button type="button" onClick={() => decide(l.id, "reject")}>
                      {t("rsi.action.reject")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
      <section className="space-y-2">
        <h2 className="font-medium">{t("rsi.title")}</h2>
        <button type="button" onClick={() => void load()}>
          {t("rsi.action.reload")}
        </button>
        {gaps.length === 0 ? (
          <p className="text-sm opacity-70">{t("rsi.empty")}</p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left">
                <th>{t("rsi.column.skill")}</th>
                <th>{t("rsi.column.gap")}</th>
                <th>{t("rsi.column.occurrences")}</th>
                <th>{t("rsi.column.trigger")}</th>
                <th>{t("rsi.column.last_seen")}</th>
              </tr>
            </thead>
            <tbody>
              {gaps.map((g) => (
                <tr key={`${g.skill_slug}/${g.gap_type}`} className="border-t">
                  <td className="py-1 font-mono">{g.skill_slug}</td>
                  <td>{t(`rsi.gap_type.${g.gap_type}`)}</td>
                  <td>{g.occurrences}</td>
                  <td className="opacity-80">{g.example_trigger}</td>
                  <td className="opacity-80">{g.last_seen}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <p className="text-xs opacity-60">{t("rsi.injected_note")}</p>
      </section>
    </main>
  );
}
