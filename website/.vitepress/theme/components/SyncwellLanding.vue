<script setup lang="ts">
import LandingHeroConvergence from "./LandingHeroConvergence.vue";
import LandingQuickstart from "./LandingQuickstart.vue";
import LandingPrimitives from "./LandingPrimitives.vue";
import LandingArchitecture from "./LandingArchitecture.vue";
import LandingSpecs from "./LandingSpecs.vue";
import LandingDemos from "./LandingDemos.vue";
import LandingFooter from "./LandingFooter.vue";
</script>

<template>
  <div class="sw-landing">
    <LandingHeroConvergence />
    <LandingQuickstart />
    <LandingPrimitives />
    <LandingArchitecture />
    <LandingSpecs />
    <LandingDemos />
    <LandingFooter />
  </div>
</template>

<style scoped>
.sw-landing {
  background-color: var(--sw-bg);
  color: var(--sw-ink);
}
</style>
