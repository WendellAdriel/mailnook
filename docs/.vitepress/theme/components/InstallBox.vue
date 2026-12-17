<script setup lang="ts">
import { ref } from 'vue'

const command = 'curl -fsSL https://mailnook.wendelladriel.com/install | sh'
const copied = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined

async function copy() {
  try {
    await navigator.clipboard.writeText(command)
    copied.value = true
  } catch {
    copied.value = false
    return
  }
  clearTimeout(timer)
  timer = setTimeout(() => (copied.value = false), 2000)
}
</script>

<template>
  <div class="mn-install">
    <span class="mn-prompt">$</span>
    <code>{{ command }}</code>
    <button type="button" @click="copy">{{ copied ? 'copied' : 'copy' }}</button>
  </div>
  <p class="mn-install-note">
    Linux and macOS. On Windows, see <a href="/getting-started/installation#windows">installation</a>.
  </p>
</template>
