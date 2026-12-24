// Translations (i18next). Every namespace is one JSON file per language:
// src/i18n/locales/<language>/<namespace>.json. New files are picked up
// automatically; every language must have every key (locales.test.ts).
import i18n from "i18next";
import { initReactI18next } from "react-i18next";

export const LANGUAGES = ["de", "en", "it"] as const;
export type Language = (typeof LANGUAGES)[number];

const LANGUAGE_KEY = "your_spoti:language";

type Messages = Record<string, unknown>;

const files = import.meta.glob<{ default: Messages }>("./locales/*/*.json", {
  eager: true,
});
const resources: Record<string, Record<string, Messages>> = {};
for (const [path, mod] of Object.entries(files)) {
  const [, lang, ns] = /\/locales\/([^/]+)\/([^/]+)\.json$/.exec(path) ?? [];
  if (!lang || !ns) continue;
  (resources[lang] ??= {})[ns] = mod.default;
}

function isLanguage(v: unknown): v is Language {
  return LANGUAGES.includes(v as Language);
}

/**
 * Stored choice, else the first of German or Italian among the browser
 * languages, else English.
 */
export function detectLanguage(): Language {
  try {
    const stored = localStorage.getItem(LANGUAGE_KEY);
    if (isLanguage(stored)) return stored;
  } catch {
    // ignore
  }
  const browser =
    typeof navigator === "undefined"
      ? []
      : (navigator.languages ?? [navigator.language]);
  for (const l of browser) {
    const base = l?.toLowerCase().split("-")[0];
    if (base !== "en" && isLanguage(base)) return base;
  }
  return "en";
}

/** Current UI language. */
export function currentLanguage(): Language {
  return isLanguage(i18n.resolvedLanguage) ? i18n.resolvedLanguage : "en";
}

/** Switches the UI language and remembers the choice in this browser. */
export async function setLanguage(lang: Language) {
  try {
    localStorage.setItem(LANGUAGE_KEY, lang);
  } catch {
    // ignore
  }
  await i18n.changeLanguage(lang);
}

i18n.on("languageChanged", (lng) => {
  if (typeof document !== "undefined") document.documentElement.lang = lng;
});

void i18n.use(initReactI18next).init({
  resources,
  lng: detectLanguage(),
  fallbackLng: "en",
  supportedLngs: [...LANGUAGES],
  defaultNS: "common",
  ns: Object.keys(resources.en ?? {}),
  interpolation: { escapeValue: false }, // React escapes already
  returnNull: false,
});

export default i18n;
