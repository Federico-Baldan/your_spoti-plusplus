import { describe, expect, it } from "vitest";
import { LANGUAGES } from ".";

type Messages = Record<string, unknown>;

const files = import.meta.glob<{ default: Messages }>("./locales/*/*.json", {
  eager: true,
});

const PLURAL = /_(zero|one|two|few|many|other)$/;

/** All texts of a namespace by "a.b.c" key. */
function leaves(obj: Messages, prefix = ""): [string, unknown][] {
  return Object.entries(obj).flatMap(([k, v]) =>
    v !== null && typeof v === "object"
      ? leaves(v as Messages, `${prefix}${k}.`)
      : [[`${prefix}${k}`, v] as [string, unknown]],
  );
}

/** Keys without their plural suffix, with the texts and plural forms. */
function grouped(m: Messages) {
  const out = new Map<string, { forms: string[]; texts: string[] }>();
  for (const [key, value] of leaves(m)) {
    const base = key.replace(PLURAL, "");
    const g = out.get(base) ?? { forms: [], texts: [] };
    g.forms.push(PLURAL.exec(key)?.[1] ?? "");
    g.texts.push(String(value));
    out.set(base, g);
  }
  return out;
}

/** "{{name}}" and "<link>" of all forms of a text, without duplicates. */
const marks = (texts: string[], re: RegExp) =>
  [...new Set(texts.flatMap((t) => t.match(re) ?? []))].sort();

function byLanguage(lang: string): Map<string, Messages> {
  const out = new Map<string, Messages>();
  for (const [path, mod] of Object.entries(files)) {
    const [, l, ns] = /\/locales\/([^/]+)\/([^/]+)\.json$/.exec(path) ?? [];
    if (l === lang && ns) out.set(ns, mod.default);
  }
  return out;
}

describe("translations", () => {
  const en = byLanguage("en");

  it("offers a language for every folder of texts", () => {
    const folders = new Set(Object.keys(files).map((p) => p.split("/")[2]));
    expect([...folders].sort()).toEqual([...LANGUAGES].sort());
    expect(LANGUAGES).toContain("it");
  });

  describe.each(LANGUAGES)("%s", (lang) => {
    const own = byLanguage(lang);
    // The plural forms i18next asks for; a missing one would show English.
    const forms = new Intl.PluralRules(lang)
      .resolvedOptions()
      .pluralCategories.sort();

    it("has every namespace", () => {
      expect([...own.keys()].sort()).toEqual([...en.keys()].sort());
    });

    it.each([...en.keys()].sort())("has every text of %s", (ns) => {
      const want = grouped(en.get(ns)!);
      const got = grouped(own.get(ns) ?? {});
      expect([...got.keys()].sort()).toEqual([...want.keys()].sort());

      const problems: string[] = [];
      for (const [key, w] of want) {
        const g = got.get(key);
        if (!g) continue;
        const plural = w.forms[0] !== "";
        const expected = plural ? forms : [""];
        if (String([...g.forms].sort()) !== String(expected))
          problems.push(`${key}: forms ${g.forms} instead of ${expected}`);
        if (g.texts.some((t) => t.trim() === ""))
          problems.push(`${key}: empty`);
        for (const re of [/\{\{[^}]*\}\}/g, /<\/?[a-zA-Z0-9]+\s*\/?>/g])
          if (String(marks(g.texts, re)) !== String(marks(w.texts, re)))
            problems.push(
              `${key}: ${marks(g.texts, re)} ≠ ${marks(w.texts, re)}`,
            );
      }
      expect(problems).toEqual([]);
    });
  });
});
