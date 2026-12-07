<script setup lang="ts">
import { computed } from 'vue'

const arts = {
  elephant: ['...####......', '..######.###.', '.#######.####', '.#o#####.####', '.#######.####', '###.####.####', '##...###.####', '##....#######', '##....##..##.', '.##...##..##.'],
  key: ['.####........', '##..##.......', '#....########', '#....########', '##..##...##.#', '.####....##.#'],
}

// build puts it together one square at a time.
const props = withDefaults(defineProps<{ art?: keyof typeof arts; build?: boolean }>(), { art: 'elephant' })
const rows = computed(() => arts[props.art])
const cells = computed(() =>
  rows.value.flatMap((row, y) => [...row].map((c, x) => ({ x, y, c, delay: x * 24 + (rows.value.length - y) * 46 })).filter(({ c }) => c !== '.')),
)
</script>

<template>
  <svg :class="[art, { build }]" :viewBox="`0 0 13 ${rows.length}`" shape-rendering="crispEdges" aria-hidden="true">
    <rect v-for="p in cells" :key="`${p.x}-${p.y}`" :x="p.x" :y="p.y" width="1.02" height="1.02" :class="{ eye: p.c === 'o' }" :style="build ? { animationDelay: `${p.delay}ms` } : undefined" />
  </svg>
</template>
