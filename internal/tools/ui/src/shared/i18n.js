// the views' words in the host's language, English where a language or a word is missing; a
// language is a file in src/locales and a line here
import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import de from "@/locales/de.json";
import en from "@/locales/en.json";

i18n.use(initReactI18next).init({
  resources: { de: { translation: de }, en: { translation: en } },
  // the browser's until the host says its locale
  lng: navigator.language,
  fallbackLng: "en",
  supportedLngs: ["de", "en"],
  nonExplicitSupportedLngs: true,
  load: "languageOnly",
  // the words are here, so t works before the first render
  initAsync: false,
  // React escapes what it renders
  interpolation: { escapeValue: false },
});

// speak follows a host context's locale, like de-DE; a change without one keeps the language
export const speak = (ctx) => {
  if (ctx?.locale && ctx.locale !== i18n.language) {
    i18n.changeLanguage(ctx.locale);
  }
};

export default i18n;
