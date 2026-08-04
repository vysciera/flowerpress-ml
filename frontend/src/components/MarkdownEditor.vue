<script setup>
import { nextTick, ref } from 'vue'
import { renderMarkdown } from '../lib/text.js'

const model = defineModel({ type: String, default: '' })
const props = defineProps({ rows: { type: Number, default: 20 }, ariaLabel: { type: String, default: 'Markdown content' } })
const textarea = ref(null)
const codeMark = String.fromCharCode(96)

function format(before, after = before) {
  const element = textarea.value
  if (!element) return
  const start = element.selectionStart
  const end = element.selectionEnd
  model.value = model.value.slice(0, start) + before + model.value.slice(start, end) + after + model.value.slice(end)
  nextTick(() => {
    element.focus()
    element.setSelectionRange(start + before.length, end + before.length)
  })
}
</script>

<template>
  <div class="markdown-editor">
    <div class="format-toolbar" aria-label="Markdown formatting">
      <button type="button" aria-label="Bold" @click="format('**')"><b>B</b></button>
      <button type="button" aria-label="Italic" @click="format('_')"><i>I</i></button>
      <button type="button" @click="format('[', '](https://)')">link</button>
      <button type="button" @click="format('- ', '')">• list</button>
      <button type="button" @click="format('1. ', '')">1. list</button>
      <button type="button" aria-label="Inline code" @click="format(codeMark)">&lt;/&gt;</button>
    </div>
    <textarea ref="textarea" v-model="model" :rows="props.rows" :aria-label="props.ariaLabel" required></textarea>
    <details class="markdown-preview">
      <summary>preview</summary>
      <div class="markdown-body" v-html="renderMarkdown(model)"></div>
    </details>
  </div>
</template>
