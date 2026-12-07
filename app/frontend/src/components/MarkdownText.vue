<script setup lang="ts">
import { computed } from 'vue'
import { markdown } from '../markdown'

const props = defineProps<{ text: string }>()
const blocks = computed(() => markdown(props.text))
const tags = { text: 'span', bold: 'strong', code: 'code' }
</script>

<template>
  <div class="md">
    <template v-for="(b, i) in blocks" :key="i">
      <pre v-if="b.kind === 'code'">{{ b.text }}</pre>
      <div v-else :class="`md-${b.kind}`" :style="b.kind === 'item' ? { marginLeft: `${b.depth * 16}px` } : undefined">
        <i v-if="b.kind === 'item'">{{ b.mark }}</i>
        <div><component :is="tags[p.kind]" v-for="(p, j) in b.parts" :key="j">{{ p.text }}</component></div>
      </div>
    </template>
  </div>
</template>
