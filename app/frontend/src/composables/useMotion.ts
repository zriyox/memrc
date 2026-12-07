import { onUnmounted, ref, watch, type Ref } from 'vue'

// still is true when nothing should move: someone asked for that, or nobody is
// looking.
export const still = (): boolean => document.hidden || matchMedia('(prefers-reduced-motion: reduce)').matches

// tween calls step with 0 to 1 over so many milliseconds, slowing down at the
// end. It returns a way to stop.
export function tween(ms: number, step: (x: number) => void): () => void {
  if (still()) {
    step(1)
    return () => {}
  }
  const start = performance.now()
  let frame = 0
  const tick = (now: number) => {
    const x = Math.min(Math.max((now - start) / ms, 0), 1)
    step(1 - (1 - x) ** 3)
    if (x < 1) frame = requestAnimationFrame(tick)
  }
  frame = requestAnimationFrame(tick)
  return () => cancelAnimationFrame(frame)
}

// useCount follows a number, counting its way there.
export function useCount(to: () => number): Ref<number> {
  const shown = ref(0)
  let stop = () => {}
  watch(
    to,
    (n) => {
      stop()
      const from = shown.value
      stop = tween(700, (x) => (shown.value = Math.round(from + (n - from) * x)))
    },
    { immediate: true },
  )
  onUnmounted(() => stop())
  return shown
}
