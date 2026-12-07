<script setup lang="ts">
import { t } from '../composables/useText'
import { question } from '../composables/useUi'
import AppDialog from './AppDialog.vue'
</script>

<template>
  <AppDialog v-if="question" :title="question.title" @close="question.answer(false)">
    <p v-if="question.text">{{ question.text }}</p>
    <ul v-if="question.steps?.length" class="plan">
      <li v-for="s in question.steps" :key="s.where + s.what">{{ s.what }}<span v-if="s.where" class="mono">{{ s.where }}</span></li>
    </ul>
    <ul v-if="question.lines.length">
      <li v-for="line in question.lines" :key="line">{{ line }}</li>
    </ul>
    <div class="acts end">
      <button class="btn" type="button" @click="question.answer(false)">{{ t('cancel') }}</button>
      <button class="btn main" :class="{ danger: question.danger }" type="button" autofocus @click="question.answer(true)">{{ question.yes }}</button>
    </div>
  </AppDialog>
</template>
