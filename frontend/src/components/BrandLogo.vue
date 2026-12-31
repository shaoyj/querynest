<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 64 64"
    role="img"
    aria-label="QueryNest"
    class="brand-logo"
  >
    <defs>
      <linearGradient :id="gid" x1="0" y1="0" x2="1" y2="1">
        <stop offset="0" stop-color="#3b82f6" />
        <stop offset="0.55" stop-color="#2f6feb" />
        <stop offset="1" stop-color="#1b45b8" />
      </linearGradient>
    </defs>
    <rect x="2" y="2" width="60" height="60" rx="15" :fill="`url(#${gid})`" />
    <circle cx="30" cy="29" r="14.5" fill="none" stroke="#fff" stroke-width="5.4" />
    <circle cx="30" cy="29" r="4.8" fill="#ffc857" />
    <path d="M40 39.5 L51 50.5" fill="none" stroke="#fff" stroke-width="5.4" stroke-linecap="round" />
  </svg>
</template>

<script setup lang="ts">
import { useId } from 'vue'

withDefaults(defineProps<{ size?: number }>(), { size: 26 })

const gid = useId()
</script>

<style scoped>
.brand-logo {
  display: block;
  flex: none;
  user-select: none;
}
</style>
