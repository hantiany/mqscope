<script setup lang="ts">
const paths = {
  add: 'M12 5v14M5 12h14',
  pause: 'M8 5v14M16 5v14',
  play: 'M6 4l13 8-13 8z',
  stop: 'M6 6h12v12H6z',
  search: 'M17.5 10.5a7 7 0 1 1-14 0 7 7 0 0 1 14 0zM16 16l5 5',
  close: 'M6 6l12 12M6 18L18 6',
  copy: 'M9 9h11v12H9zM5 15H3V3h11v2',
  clear: 'M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7',
  link: 'M10 14l4-4M8 10l-3 3a4.25 4.25 0 1 0 6 6l3-3M10 8l3-3a4.25 4.25 0 1 1 6 6l-3 3',
  pulse: 'M2 12h5l3-8 4 16 3-8h5',
  up: 'M5 11l7-7 7 7m-7-7v16',
  list: 'M4 5h16v4H4zM4 15h16v4H4z',
  code: 'M7 7l-5 5 5 5m10-10 5 5-5 5m-4-14-2 18',
  locale: 'M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20Zm0 0c-6 5-6 15 0 20 6-5 6-15 0-20Zm-10 10h20',
}
defineProps<{ name:keyof typeof paths }>()
</script>

<template>
  <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path :d="paths[name]" />
  </svg>
</template>
