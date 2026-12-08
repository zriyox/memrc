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
      <hr v-else-if="b.kind === 'rule'" />
      <div v-else-if="b.kind === 'table'" class="md-table">
        <table>
          <thead>
            <tr><th v-for="(c, j) in b.head" :key="j"><component :is="tags[p.kind]" v-for="(p, k) in c" :key="k">{{ p.text }}</component></th></tr>
          </thead>
          <tbody>
            <tr v-for="(r, j) in b.rows" :key="j">
              <td v-for="(c, k) in r" :key="k"><component :is="tags[p.kind]" v-for="(p, l) in c" :key="l">{{ p.text }}</component></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else :class="[`md-${b.kind}`, b.kind === 'heading' ? `h${b.level}` : '']" :style="b.kind === 'item' ? { marginLeft: `${b.depth * 16}px` } : undefined">
        <i v-if="b.kind === 'item'">{{ b.mark }}</i>
        <div><component :is="tags[p.kind]" v-for="(p, j) in b.parts" :key="j">{{ p.text }}</component></div>
      </div>
    </template>
  </div>
</template>
