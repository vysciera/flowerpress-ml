<script setup>
import { computed, nextTick, ref } from 'vue'
import { markdownStats, renderMarkdown } from '../lib/text.js'

const model = defineModel({ type: String, default: '' })
const emit = defineEmits(['insert-image', 'insert-spread'])
const props = defineProps({
  rows: { type: Number, default: 20 },
  ariaLabel: { type: String, default: 'Markdown content' },
  internalLinks: { type: Array, default: () => [] },
  allowPageBreak: { type: Boolean, default: false },
  allowImageInsert: { type: Boolean, default: false },
  allowSpreadInsert: { type: Boolean, default: false },
})
const textarea = ref(null)
const selectedLink = ref('')
const stats = computed(() => markdownStats(model.value))

function replaceSelection(before, after = before, placeholder = '') {
  const element = textarea.value
  if (!element) return
  const start = element.selectionStart
  const end = element.selectionEnd
  const selected = model.value.slice(start, end) || placeholder
  model.value = model.value.slice(0, start) + before + selected + after + model.value.slice(end)
  nextTick(() => {
    element.focus()
    element.setSelectionRange(start + before.length, start + before.length + selected.length)
  })
}
function prefixLines(prefix) {
  const element = textarea.value
  if (!element) return
  const start = model.value.lastIndexOf('\n', Math.max(0, element.selectionStart - 1)) + 1
  const selectionEnd = element.selectionEnd
  const endBreak = model.value.indexOf('\n', selectionEnd)
  const end = endBreak === -1 ? model.value.length : endBreak
  const block = model.value.slice(start, end).split('\n').map((line) => prefix + line).join('\n')
  model.value = model.value.slice(0, start) + block + model.value.slice(end)
  nextTick(() => { element.focus(); element.setSelectionRange(start, start + block.length) })
}
function insertBlock(block) {
  const element = textarea.value
  if (!element) return
  const start = element.selectionStart
  const before = model.value.slice(0, start)
  const after = model.value.slice(element.selectionEnd)
  const leading = before && !before.endsWith('\n\n') ? (before.endsWith('\n') ? '\n' : '\n\n') : ''
  const trailing = after && !after.startsWith('\n\n') ? (after.startsWith('\n') ? '\n' : '\n\n') : ''
  model.value = before + leading + block + trailing + after
  nextTick(() => { element.focus(); const position = (before + leading + block).length; element.setSelectionRange(position, position) })
}
function align(direction) { replaceSelection(`::: align-${direction}\n`, '\n:::', 'paragraph') }
function insertInternalLink() {
  const project = props.internalLinks.find((item) => String(item.id) === selectedLink.value)
  if (!project) return
  replaceSelection(`[[project:${project.id}|`, ']]', project.title || `project ${project.id}`)
  selectedLink.value = ''
}
defineExpose({ insertBlock, replaceSelection })

function onKeydown(event) {
  if (!(event.metaKey || event.ctrlKey)) return
  const key = event.key.toLowerCase()
  if (key === 'b') { event.preventDefault(); replaceSelection('**', '**', 'bold text') }
  if (key === 'i') { event.preventDefault(); replaceSelection('_', '_', 'italic text') }
  if (key === 'u') { event.preventDefault(); replaceSelection('++', '++', 'underlined text') }
  if (key === 'k') { event.preventDefault(); replaceSelection('[', '](/)', 'link text') }
}
</script>

<template>
  <div class="markdown-editor">
    <div class="format-toolbar" aria-label="Markdown formatting">
      <button type="button" aria-label="Heading" @click="prefixLines('## ')">H</button>
      <button type="button" aria-label="Bold" @click="replaceSelection('**', '**', 'bold text')"><b>B</b></button>
      <button type="button" aria-label="Italic" @click="replaceSelection('_', '_', 'italic text')"><i>I</i></button>
      <button type="button" aria-label="Underline" @click="replaceSelection('++', '++', 'underlined text')"><u>U</u></button>
      <button type="button" aria-label="Strikethrough" @click="replaceSelection('~~', '~~', 'struck text')">S</button>
      <button type="button" @click="replaceSelection('[', '](/)', 'link text')">link</button>
      <button type="button" @click="prefixLines('- ')">• list</button>
      <button type="button" @click="prefixLines('1. ')">1. list</button>
      <button type="button" @click="prefixLines('> ')">quote</button>
      <button type="button" aria-label="Inline code" @click="replaceSelection('`', '`', 'code')">&lt;/&gt;</button>
      <button type="button" @click="insertBlock('```\ncode\n```')">code block</button>
      <button type="button" @click="insertBlock('| heading | heading |\n| --- | --- |\n| cell | cell |')">table</button>
      <button type="button" @click="insertBlock('---')">rule</button>
      <button type="button" @click="align('left')">left</button>
      <button type="button" @click="align('center')">center</button>
      <button type="button" @click="align('right')">right</button>
      <button v-if="props.allowPageBreak" type="button" @click="insertBlock('::: pagebreak')">page break</button>
      <button v-if="props.allowImageInsert" type="button" @click="emit('insert-image')">insert image</button>
      <button v-if="props.allowSpreadInsert" type="button" @click="emit('insert-spread')">insert spread</button>
    </div>
    <div v-if="props.internalLinks.length" class="internal-link-inserter">
      <label>internal link
        <select v-model="selectedLink"><option value="">select a project</option><option v-for="project in props.internalLinks" :key="project.id" :value="String(project.id)">{{ project.title }} · {{ project.type }}</option></select>
      </label>
      <button type="button" :disabled="!selectedLink" @click="insertInternalLink">insert</button>
    </div>
    <textarea ref="textarea" v-model="model" :rows="props.rows" :aria-label="props.ariaLabel" @keydown="onKeydown"></textarea>
    <div class="markdown-editor-stats" aria-live="polite"><span>{{ stats.words }} words</span><span>{{ stats.characters }} characters</span><span>{{ stats.minutes }} min read</span></div>
    <details class="markdown-preview">
      <summary>preview</summary>
      <div class="markdown-body" v-html="renderMarkdown(model)"></div>
    </details>
  </div>
</template>
