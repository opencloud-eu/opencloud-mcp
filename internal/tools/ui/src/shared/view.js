// what every view shares: the connection to the host, the tool result it sends, OpenCloud's colors
// in the host's light or dark, the host's font, as a view brings none, and the host's language
import { applyHostFonts, useApp } from "@modelcontextprotocol/ext-apps/react";
import { useEffect, useState } from "react";
import i18n, { speak } from "@/shared/i18n";

const root = document.documentElement;

const theme = (ctx) => {
  const scheme = ctx?.theme === "dark" ? "dark" : "light";
  for (const [role, color] of Object.entries(OPENCLOUD_ROLES[scheme])) {
    root.style.setProperty(`--oc-role-${role.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`, color);
  }
  // the dark variant goes by the data attribute, not color-scheme: a frame whose color-scheme
  // differs from its host's (LibreChat leaves it normal) gets an opaque canvas behind the corners
  root.dataset.colorScheme = scheme;

  if (ctx?.styles?.css?.fonts) {
    applyHostFonts(ctx.styles.css.fonts);
  }
  // only the font of the host's variables: its colors would take the names of Tailwind's
  const font = ctx?.styles?.variables?.["--font-sans"];
  if (font) {
    root.style.setProperty("--font-sans", font);
  }
};

// the colors are there before the first render
theme();

// the _meta key under which every result of the server names the tools it offers
const offeredKey = "opencloud.eu/tools";

// a call the host did not run, as when the user cancelled it, comes back as an error without a
// word, the server's errors always say what failed; a view leaves its page as it was and says
// only that, the host says why if anything
export const notRun = (r) => r.isError && !r.content?.some((c) => c.type === "text" && c.text);

// the call of a tool that only reads, as the server names it with its result, to show the page anew;
// a change has none, it is never repeated
export const againOf = (r) => r?._meta?.["opencloud.eu/again"] ?? null;

// useCall calls the server's tools through the host: call gives the result when want finds what it
// needs in it, null otherwise, with failed saying what went wrong, nothing when the result is
// empty, or note when the host did not run the call
export const useCall = (app) => {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const [note, setNote] = useState("");

  const clear = () => {
    setFailed("");
    setNote("");
  };

  const call = async (name, args, want = (r) => r.structuredContent, nothing = i18n.t("common.nothing")) => {
    clear();
    setBusy(true);
    try {
      const r = await app.callServerTool({ name, arguments: args });
      if (notRun(r)) {
        setNote(i18n.t("common.notRun"));
        return null;
      }
      if (r.isError || !want(r)) {
        setFailed(r.content?.find((c) => c.type === "text")?.text ?? nothing);
        return null;
      }
      return r;
    } catch (e) {
      setFailed(i18n.t("common.unreachable", { reason: e.message }));
      return null;
    } finally {
      setBusy(false);
    }
  };

  return { busy, setBusy, failed, setFailed, note, clear, call };
};

// useView connects the view name to its host: result is the tool's structuredContent once it
// comes, content the rest of the result, like an image, again the call that gives it anew, error
// what went wrong instead; can says whether the view may call a tool, as the host passes calls
// and the server offers it
export const useView = (name) => {
  const [offered, setOffered] = useState(null);
  const [result, setResult] = useState(null);
  const [again, setAgain] = useState(null);
  const [content, setContent] = useState([]);
  const [error, setError] = useState("");

  const { app, error: unreachable } = useApp({
    appInfo: { name: `opencloud-${name}`, version: "1.0.0" },
    capabilities: {},
    // before connecting, the host may send the result right after
    onAppCreated: (app) => {
      app.ontoolresult = (r) => {
        if (Array.isArray(r._meta?.[offeredKey])) {
          setOffered(r._meta[offeredKey]);
        }
        if (r.isError || !r.structuredContent) {
          setError(r.content?.find((c) => c.type === "text")?.text ?? i18n.t("common.nothing"));
          return;
        }
        setResult(r.structuredContent);
        setContent(r.content ?? []);
        setAgain(againOf(r));
      };
      // a change carries only what changed, the SDK merges it into the host context
      app.onhostcontextchanged = () => {
        theme(app.getHostContext());
        speak(app.getHostContext());
      };
    },
  });

  useEffect(() => {
    if (app) {
      theme(app.getHostContext());
      speak(app.getHostContext());
    }
  }, [app]);

  // a host that passes no _meta leaves every tool to try, a missing one answers with an error
  const can = (tool) => !!app?.getHostCapabilities()?.serverTools && (!offered || offered.includes(tool));

  return {
    app,
    can,
    result,
    content,
    again,
    error: error || (unreachable ? i18n.t("common.noHost", { reason: unreachable.message }) : ""),
  };
};
