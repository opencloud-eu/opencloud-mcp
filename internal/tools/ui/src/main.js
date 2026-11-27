// the page of every view; vite.config.js points "view" at the component of the one it builds
import View from "view";
import "./main.css";
import { createApp } from "vue";
import { createGettext } from "vue3-gettext";

// the design system's components translate through vue3-gettext; the views speak English
createApp(View).use(createGettext({ silent: true })).mount("#app");
