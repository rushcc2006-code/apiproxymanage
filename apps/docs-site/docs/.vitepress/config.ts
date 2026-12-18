import { defineConfig } from "vitepress";

export default defineConfig({
  title: "API Proxy Platform",
  description: "Dynamic HTTPS IP Discovery & Tiered Data API Platform",
  locales: {
    root: {
      label: "简体中文",
      lang: "zh-CN",
      themeConfig: {
        nav: [
          { text: "动态 IP 接入指南", link: "/guide/dynamic-ip" },
          { text: "产品路线图", link: "/roadmap" }
        ]
      }
    },
    en: {
      label: "English",
      lang: "en-US",
      link: "/en/",
      themeConfig: {
        nav: [
          { text: "Dynamic IP Guide", link: "/en/guide/dynamic-ip" },
          { text: "Roadmap", link: "/en/roadmap" }
        ]
      }
    }
  }
});
