<script setup lang="ts">
withDefaults(
  defineProps<{
    size?: number
  }>(),
  {
    size: 36,
  }
)
</script>

<template>
  <div
    class="relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-xl border border-slate-700/40"
    :style="{
      width: `${size}px`,
      height: `${size}px`,
      background: 'linear-gradient(135deg, #1a223f 0%, #111936 100%)',
    }"
  >
    <svg
      viewBox="0 0 36 36"
      class="h-[80%] w-[80%]"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
    >
      <defs>
        <linearGradient id="vtbWaveGrad" x1="4" y1="8" x2="32" y2="28" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stop-color="#2196f3" />
          <stop offset="100%" stop-color="#7c4dff" />
        </linearGradient>
      </defs>
      <!-- Headphones arc -->
      <path
        d="M8 18v-2a10 10 0 0 1 20 0v2"
        stroke="url(#vtbWaveGrad)"
        stroke-width="2.6"
        stroke-linecap="round"
      />
      <rect x="5" y="17" width="4.5" height="9" rx="2.25" fill="#2196f3" />
      <rect x="26.5" y="17" width="4.5" height="9" rx="2.25" fill="#7c4dff" />
      <!-- Audio waveform bars -->
      <line x1="13" y1="19" x2="13" y2="23" stroke="#64b5f6" stroke-width="2.2" stroke-linecap="round" />
      <line x1="16.5" y1="15.5" x2="16.5" y2="26.5" stroke="#2196f3" stroke-width="2.2" stroke-linecap="round" />
      <line x1="20" y1="13" x2="20" y2="28" stroke="#7c4dff" stroke-width="2.2" stroke-linecap="round" />
      <line x1="23.5" y1="17.5" x2="23.5" y2="24.5" stroke="#b388ff" stroke-width="2.2" stroke-linecap="round" />
    </svg>
  </div>
</template>
