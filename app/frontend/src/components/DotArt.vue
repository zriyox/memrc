<script setup lang="ts">
import { onMounted, onUnmounted, useTemplateRef, watch } from 'vue'
import { tween } from '../composables/useMotion'
import { theme } from '../composables/useTheme'

// Dunes, drawn in dots. Whenever at changes they move along a little.
const props = defineProps<{ at: number }>()

const canvas = useTemplateRef('canvas')
const bayer = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5]
const step = 3.2
let where = props.at
let stop = () => {}

function draw(): void {
  const c = canvas.value
  const g = c?.getContext('2d')
  if (!c || !g) return
  const { clientWidth: width, clientHeight: height } = c
  const w = Math.round(width * devicePixelRatio)
  const h = Math.round(height * devicePixelRatio)
  if (c.width !== w || c.height !== h) Object.assign(c, { width: w, height: h })
  g.setTransform(devicePixelRatio, 0, 0, devicePixelRatio, 0, 0)
  g.clearRect(0, 0, width, height)
  g.fillStyle = `rgba(${getComputedStyle(document.documentElement).getPropertyValue('--dot')},.17)`
  for (let i = 0; i * step < width; i++) {
    const u = (i * step) / width
    const s = u + where * 0.11
    const base = 0.16 * Math.sin(s * 5 + 1) - 0.22 * u * u
    for (let j = 0; j * step < height; j++) {
      const v = (j * step) / height
      const b = (((v + base + 0.07 * Math.sin(s * 13 + v * 4) + 0.04 * Math.sin(s * 27 - v * 9)) * 5) % 1 + 1) % 1
      if ((1 - b) ** 2.1 * 0.95 > (bayer[(j % 4) * 4 + (i % 4)]! + 0.5) / 16) g.fillRect(i * step, j * step, 1.5, 1.5)
    }
  }
}

watch(
  () => props.at,
  (to) => {
    stop()
    const from = where
    stop = tween(900, (x) => {
      where = from + (to - from) * x
      draw()
    })
  },
)

onMounted(() => {
  draw()
  addEventListener('resize', draw)
})
onUnmounted(() => {
  stop()
  removeEventListener('resize', draw)
})
watch(theme, draw, { flush: 'post' })
</script>

<template>
  <canvas ref="canvas" class="art" aria-hidden="true" />
</template>
