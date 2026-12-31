<script setup lang="ts">
import DefaultTheme from 'vitepress/theme'
import RihhaDemo from './components/RihhaDemo.vue'

const { Layout } = DefaultTheme
</script>

<template>
  <Layout>
    <template #home-hero-image>
      <div class="hero-demo">
        <RihhaDemo compact />
      </div>
    </template>
  </Layout>
</template>

<style scoped>
.hero-demo {
  position: relative;
  width: 100%;
  max-width: 600px;
  margin: 0 auto;
}

.hero-demo::before {
  content: "";
  position: absolute;
  inset: -10% -8%;
  z-index: 0;
  background: radial-gradient(closest-side, rgba(255, 122, 89, 0.18), transparent 72%);
  filter: blur(18px);
  pointer-events: none;
}

.hero-demo > * {
  position: relative;
  z-index: 1;
}

@media (max-width: 959px) {
  .hero-demo {
    max-width: 560px;
  }
}
</style>
