<script setup lang="ts">
import { ref } from 'vue'

type Shot = { src: string, alt: string, caption: string, width: number, height: number }

const views: Record<'web' | 'terminal', { label: string, bar: string, shots: Shot[] }> = {
  web: {
    label: 'Web inbox',
    bar: '127.0.0.1:9025',
    shots: [
      { src: '/preview/web-dashboard.webp', alt: 'The web dashboard with a card and a chart per inbox', caption: 'A dashboard that counts mail across every inbox', width: 1600, height: 756 },
      { src: '/preview/web-message.webp', alt: 'An inbox with the message list and an open HTML email', caption: 'Each message with its HTML, text, headers and source', width: 1600, height: 867 },
    ],
  },
  terminal: {
    label: 'Terminal',
    bar: 'mailnook --inboxes=3',
    shots: [
      { src: '/preview/tui-dashboard.webp', alt: 'The terminal dashboard with inbox cards, charts and the session log', caption: 'The same dashboard, with every SMTP session as it happens', width: 1600, height: 1074 },
      { src: '/preview/tui-inbox.webp', alt: 'The terminal inbox with the message list and an open message beside it', caption: 'Read, filter and delete mail without leaving the terminal', width: 1600, height: 1074 },
    ],
  },
}

const active = ref<keyof typeof views>('web')
</script>

<template>
  <section class="mn-preview">
    <div class="mn-preview-container">
      <h2>See it in action</h2>
      <p class="mn-preview-lead">One web inbox and one terminal view, fed by the same inboxes.</p>

      <div class="mn-preview-tabs" role="tablist" aria-label="Preview">
        <button
          v-for="(view, key) in views"
          :key="key"
          type="button"
          role="tab"
          :aria-selected="active === key"
          :class="{ active: active === key }"
          @click="active = key"
        >{{ view.label }}</button>
      </div>

      <div class="mn-preview-grid" role="tabpanel">
        <figure v-for="shot in views[active].shots" :key="shot.src">
          <div class="mn-preview-frame" :class="active">
            <div class="mn-preview-bar">
              <i /><i /><i />
              <span>{{ views[active].bar }}</span>
            </div>
            <a :href="shot.src" target="_blank" rel="noopener">
              <img :src="shot.src" :alt="shot.alt" :width="shot.width" :height="shot.height" loading="lazy" decoding="async">
            </a>
          </div>
          <figcaption>{{ shot.caption }}</figcaption>
        </figure>
      </div>
    </div>
  </section>
</template>

<style scoped>
.mn-preview {
  padding: 64px 24px 96px;
}

.mn-preview-container {
  max-width: 1152px;
  margin: 0 auto;
}

h2 {
  font-family: var(--vp-font-family-mono);
  font-size: 28px;
  line-height: 1.3;
  color: var(--mn-coral);
}

.mn-preview-lead {
  margin-top: 8px;
  color: var(--vp-c-text-2);
}

.mn-preview-tabs {
  display: inline-flex;
  gap: 4px;
  margin-top: 24px;
  padding: 4px;
  border: 1px solid var(--mn-line);
  border-radius: 10px;
  background: var(--mn-panel);
}

.mn-preview-tabs button {
  padding: 6px 16px;
  border-radius: 7px;
  font-family: var(--vp-font-family-mono);
  font-size: 14px;
  color: var(--vp-c-text-2);
  transition: color 0.2s, background-color 0.2s;
}

.mn-preview-tabs button:hover {
  color: var(--mn-ink);
}

.mn-preview-tabs button.active {
  color: var(--mn-charcoal);
  background: var(--mn-lime);
}

.mn-preview-grid {
  display: grid;
  gap: 24px;
  margin-top: 24px;
}

figure {
  margin: 0;
}

.mn-preview-frame {
  overflow: hidden;
  border: 1px solid var(--mn-line);
  border-radius: 12px;
  background: var(--mn-panel);
  box-shadow: 0 16px 40px rgba(0, 0, 0, 0.35);
  transition: border-color 0.2s;
}

.mn-preview-frame:hover {
  border-color: var(--mn-coral);
}

.mn-preview-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border-bottom: 1px solid var(--mn-line);
}

.mn-preview-bar i {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--mn-line);
}

.mn-preview-bar span {
  margin-left: 10px;
  padding: 1px 10px;
  border-radius: 6px;
  font-family: var(--vp-font-family-mono);
  font-size: 12px;
  color: var(--vp-c-text-3);
}

.web .mn-preview-bar span {
  background: var(--mn-charcoal);
}

.terminal .mn-preview-bar span::before {
  content: '$ ';
  color: var(--mn-lime);
}

.mn-preview-frame a,
.mn-preview-frame img {
  display: block;
  width: 100%;
  height: auto;
}

figcaption {
  margin-top: 12px;
  font-size: 14px;
  color: var(--vp-c-text-2);
}

@media (min-width: 640px) {
  .mn-preview {
    padding: 64px 48px 96px;
  }
}

@media (min-width: 960px) {
  .mn-preview {
    padding: 80px 64px 112px;
  }

  .mn-preview-grid {
    gap: 40px;
  }
}
</style>
