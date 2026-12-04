<script setup lang="ts">
import DefaultTheme from "vitepress/theme";
import { withBase } from "vitepress";

const { Layout } = DefaultTheme;
</script>

<template>
  <Layout>
    <template #nav-bar-title-after>
      <span class="sw-nav-meta">~21 MB · v0.5.0</span>
    </template>

    <template #nav-bar-content-after>
      <a class="sw-nav-cta" :href="withBase('/#quickstart')">Quickstart</a>
    </template>

    <template #nav-screen-content-after>
      <div class="sw-nav-screen-cta-wrap">
        <a class="sw-nav-screen-cta" :href="withBase('/#quickstart')">
          Quickstart
        </a>
      </div>
    </template>
  </Layout>
</template>
