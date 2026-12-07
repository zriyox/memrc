<script setup lang="ts">
import { computed, nextTick, onUnmounted, reactive, ref, useId, useTemplateRef } from 'vue'

// A drop-down of our own. The browser's looks different on every system.
const props = defineProps<{ label: string; options: { value: string; text: string; note?: string }[] }>()
const model = defineModel<string>({ required: true })

const id = useId()
const open = ref(false)
const at = ref(0)
const place = reactive({ left: '0', top: '0', minWidth: '0', maxHeight: '0' })
const button = useTemplateRef('button')
const list = useTemplateRef('list')
const current = computed(() => props.options.find((o) => o.value === model.value))
let typed = ''
let timer = 0

async function show(): Promise<void> {
  const r = button.value!.getBoundingClientRect()
  Object.assign(place, { left: `${r.left}px`, top: `${r.bottom + 6}px`, minWidth: `${r.width}px`, maxHeight: `${Math.max(120, Math.min(320, innerHeight - r.bottom - 24))}px` })
  open.value = true
  document.addEventListener('pointerdown', outside)
  addEventListener('resize', hide)
  await move(Math.max(0, props.options.findIndex((o) => o.value === model.value)))
  // No room on the right? Then line it up with the button's other end.
  const width = list.value?.offsetWidth ?? 0
  if (r.left + width > innerWidth - 16) place.left = `${Math.max(16, r.right - width)}px`
}

function hide(): void {
  open.value = false
  document.removeEventListener('pointerdown', outside)
  removeEventListener('resize', hide)
}
onUnmounted(hide)

function outside(e: Event): void {
  if (!list.value?.contains(e.target as Node) && !button.value?.contains(e.target as Node)) hide()
}

function pick(i: number): void {
  const o = props.options[i]
  if (o) model.value = o.value
  hide()
  button.value?.focus()
}

async function move(to: number): Promise<void> {
  at.value = Math.min(Math.max(to, 0), props.options.length - 1)
  await nextTick()
  list.value?.children[at.value]?.scrollIntoView({ block: 'nearest' })
}

// Typing a few letters jumps to the first option that starts with them.
function type(letter: string): void {
  clearTimeout(timer)
  timer = window.setTimeout(() => (typed = ''), 600)
  typed += letter.toLowerCase()
  const i = props.options.findIndex((o) => o.text.toLowerCase().startsWith(typed))
  if (i >= 0) void move(i)
}

function press(e: KeyboardEvent): void {
  if (e.isComposing || e.metaKey || e.ctrlKey) return
  if (!open.value) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    void show()
  } else if (e.key === 'ArrowDown') void move(at.value + 1)
  else if (e.key === 'ArrowUp') void move(at.value - 1)
  else if (e.key === 'Home') void move(0)
  else if (e.key === 'End') void move(props.options.length - 1)
  else if (e.key === 'Enter' || e.key === ' ') pick(at.value)
  else if (e.key === 'Escape') hide()
  else if (e.key === 'Tab') return hide()
  else if (e.key.length === 1) type(e.key)
  else return
  e.preventDefault()
  e.stopPropagation()
}
</script>

<template>
  <div class="pick">
    <button
      ref="button" class="pickb" type="button" role="combobox" aria-haspopup="listbox" :aria-label="`${label} ${current?.text ?? ''}`" :aria-expanded="open" :aria-controls="id"
      :aria-activedescendant="open ? `${id}-${at}` : undefined" @click="open ? hide() : show()" @keydown="press"
    >
      <span>{{ current?.text }}</span>
      <svg viewBox="0 0 10 6" aria-hidden="true"><path d="M1 1l4 4 4-4" /></svg>
    </button>
    <div v-if="open" :id="id" ref="list" class="picklist" role="listbox" :aria-label="label" :style="place">
      <div v-for="(o, i) in options" :id="`${id}-${i}`" :key="o.value" role="option" :class="{ at: i === at }" :aria-selected="o.value === model" @pointermove="at = i" @click="pick(i)">
        <span>{{ o.text }}</span><span v-if="o.note" class="mono">{{ o.note }}</span>
      </div>
    </div>
  </div>
</template>
