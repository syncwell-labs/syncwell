import Layout from "./Layout.vue";
import SyncwellLanding from "./components/SyncwellLanding.vue";
import "./custom.css";
import type { Theme } from "vitepress";

export default {
  Layout,
  enhanceApp({ app }) {
    app.component("SyncwellLanding", SyncwellLanding);
  },
} satisfies Theme;
