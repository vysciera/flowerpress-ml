<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const props = defineProps({
  images: { type: Array, default: () => [] },
  selectedIds: { type: Array, default: () => [] },
  projectTitle: { type: String, default: 'project' },
  thumbnailToken: { type: String, default: '' },
  photographic: { type: Boolean, default: false },
  allowCompositions: { type: Boolean, default: false },
})
const emit = defineEmits(['apply', 'close'])
const items = ref([])
const mode = ref('organize')
const thumbnail = ref('')
const spreadSelection = ref([])
const draggedBlock = ref('')
const draggedImage = ref('')
const dragZone = ref('')
const memberDragZone = ref('')

const included = computed(() => items.value.filter((item) => item.included))
const omitted = computed(() => items.value.filter((item) => !item.included))
const compositionEnabled = computed(() => props.photographic || props.allowCompositions)
const spreadGroups = computed(() => {
  const groups = []
  const byKey = new Map()
  included.value.forEach((item) => {
    const key = String(item.spread_id || '').trim()
    if (!key) return
    if (!byKey.has(key)) {
      const group = { key, items: [], note: '', proseEnabled: false }
      byKey.set(key, group)
      groups.push(group)
    }
    const group = byKey.get(key)
    group.items.push(item)
    if (!group.note && item.spread_note) group.note = item.spread_note
    if (item.spread_prose_enabled || item.spread_note) group.proseEnabled = true
  })
  return groups
})
const sequenceBlocks = computed(() => {
  const out = []
  const seenSpreads = new Set()
  const grouped = new Map(spreadGroups.value.map((group) => [group.key, group]))
  included.value.forEach((item) => {
    const spreadID = String(item.spread_id || '').trim()
    if (!spreadID) {
      out.push({ key: `image:${item.id}`, type: 'image', items: [item] })
      return
    }
    if (seenSpreads.has(spreadID)) return
    seenSpreads.add(spreadID)
    const group = grouped.get(spreadID)
    if (group) out.push({ key: `spread:${spreadID}`, type: 'spread', ...group })
  })
  return out
})

function cloneItem(image, index, selected) {
  return {
    id: String(image.id || index + 1),
    url: image.url,
    poster_url: image.poster_url || '',
    srcset: image.srcset || '',
    title: image.title || 'untitled',
    subtitle: image.subtitle || '',
    date: image.date || '',
    alt_text: image.alt_text || '',
    description: image.description || '',
    focal_x: Number.isFinite(Number(image.focal_x)) ? Number(image.focal_x) : 50,
    focal_y: Number.isFinite(Number(image.focal_y)) ? Number(image.focal_y) : 50,
    included: selected.size ? selected.has(String(image.id || index + 1)) : image.included !== false,
    authored: Boolean(image.authored),
    author_as_photograph: Boolean(image.authored || image.author_as_photograph),
    resource_id: image.resource_id || '',
    display_width: image.display_width || 'large',
    spread_id: String(image.spread_id || ''),
    spread_note: image.spread_note || '',
    spread_prose_enabled: Boolean(image.spread_prose_enabled || image.spread_note),
    source: image.source || '',
  }
}
function reset() {
  const selected = new Set(props.selectedIds.map(String))
  items.value = props.images.map((image, index) => cloneItem(image, index, selected))
  thumbnail.value = props.thumbnailToken || ''
  normalizeSpreads()
}
function sortBy(field) {
  items.value = [...included.value].sort((left, right) => String(left[field] || '').localeCompare(String(right[field] || ''), undefined, { numeric: true, sensitivity: 'base' })).concat(omitted.value)
}
function reverse() { items.value = [...included.value].reverse().concat(omitted.value) }
function selectAll(value) { items.value.forEach((item) => { item.included = value }) }
function setFocal(event, item) {
  const bounds = event.currentTarget.getBoundingClientRect()
  item.focal_x = Math.max(0, Math.min(100, Math.round(((event.clientX - bounds.left) / bounds.width) * 100)))
  item.focal_y = Math.max(0, Math.min(100, Math.round(((event.clientY - bounds.top) / bounds.height) * 100)))
}
function centerFocal(item) { item.focal_x = 50; item.focal_y = 50 }
function centerAllFocals() { included.value.forEach(centerFocal) }
function titlesToAlt() { included.value.forEach((item) => { if (!item.alt_text.trim() && item.title.trim()) item.alt_text = item.title.trim() }) }
function authorAll() { included.value.forEach((item) => { if (!item.authored) item.author_as_photograph = true }) }
function spreadSelected(item) { return spreadSelection.value.includes(item.id) }
function toggleSpreadSelection(item) {
  const next = new Set(spreadSelection.value)
  if (next.has(item.id)) next.delete(item.id)
  else next.add(item.id)
  spreadSelection.value = [...next]
}
function newSpreadID() {
  const token = globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(16).slice(2)}`
  return `spread-${String(token).slice(0, 12).toLowerCase().replace(/[^a-z0-9-]/g, '')}`
}
function normalizeSpreads() {
  const byKey = new Map()
  items.value.forEach((item) => {
    const key = String(item.spread_id || '').trim()
    if (!key) return
    if (!byKey.has(key)) byKey.set(key, [])
    byKey.get(key).push(item)
  })
  byKey.forEach((members) => {
    if (members.length > 1) return
    const item = members[0]
    // Historical versions assigned every image a synthetic singleton spread.
    // A singleton with no prose is not a deliberate composition, so collapse it.
    if (!item.spread_note && !item.spread_prose_enabled) {
      item.spread = ''
      item.spread_id = ''
    }
  })
}
function createSpread() {
  const selected = included.value.filter((item) => spreadSelected(item))
  if (!selected.length) return
  const key = newSpreadID()
  selected.forEach((item) => {
    item.author_as_photograph = true
    item.spread_id = key
    item.spread = key
    item.spread_note = ''
    item.spread_prose_enabled = false
  })
  spreadSelection.value = []
  makeSpreadContiguous(key)
  normalizeSpreads()
}
function separateSelected() {
  const selected = included.value.filter((item) => spreadSelected(item))
  selected.forEach((item) => {
    item.spread_id = ''
    item.spread = ''
    item.spread_note = ''
    item.spread_prose_enabled = false
  })
  spreadSelection.value = []
  normalizeSpreads()
}
function separateSpread(group) {
  group.items.forEach((item) => {
    item.spread_id = ''
    item.spread = ''
    item.spread_note = ''
    item.spread_prose_enabled = false
  })
}
function setSpreadEssayEnabled(group, enabled) {
  group.items.forEach((item, index) => {
    item.spread_prose_enabled = enabled
    if (!enabled) item.spread_note = ''
    else if (index > 0) item.spread_note = ''
  })
}
function setSpreadNote(group, value) {
  group.items.forEach((item, index) => {
    item.spread_note = index === 0 ? value : ''
    item.spread_prose_enabled = true
  })
}
function makeSpreadContiguous(key, anchorAfterID = '') {
  const members = items.value.filter((item) => item.included && item.spread_id === key)
  if (!members.length) return
  const memberIDs = new Set(members.map((item) => item.id))
  const remaining = items.value.filter((item) => !memberIDs.has(item.id))
  let insertAt = remaining.findIndex((item) => item.id === anchorAfterID)
  if (insertAt >= 0) insertAt += 1
  else {
    const firstOriginal = items.value.findIndex((item) => memberIDs.has(item.id))
    insertAt = Math.min(Math.max(firstOriginal, 0), remaining.length)
  }
  remaining.splice(insertAt, 0, ...members)
  items.value = remaining
}
function spreadSnapshot(key) {
  if (!key) return { note: '', proseEnabled: false }
  const members = items.value.filter((item) => item.included && item.spread_id === key)
  return {
    note: members.find((item) => item.spread_note)?.spread_note || '',
    proseEnabled: members.some((item) => item.spread_prose_enabled || item.spread_note),
  }
}
function applySpreadSnapshot(key, snapshot) {
  if (!key) return
  const members = items.value.filter((item) => item.included && item.spread_id === key)
  members.forEach((item, index) => {
    item.spread_note = index === 0 ? snapshot.note : ''
    item.spread_prose_enabled = Boolean(snapshot.proseEnabled)
  })
}
function clearDrag() {
  draggedBlock.value = ''
  draggedImage.value = ''
  dragZone.value = ''
  memberDragZone.value = ''
}
function rebuildSequence(blocks) {
  items.value = blocks.flatMap((block) => block.items).concat(omitted.value)
}
function moveBlockToIndex(sourceKey, insertionIndex) {
  const blocks = sequenceBlocks.value.map((block) => ({ ...block, items: [...block.items] }))
  const sourceIndex = blocks.findIndex((block) => block.key === sourceKey)
  if (sourceIndex < 0) return
  let targetIndex = Math.max(0, Math.min(Number(insertionIndex) || 0, blocks.length))
  const [moved] = blocks.splice(sourceIndex, 1)
  if (sourceIndex < targetIndex) targetIndex -= 1
  targetIndex = Math.max(0, Math.min(targetIndex, blocks.length))
  blocks.splice(targetIndex, 0, moved)
  rebuildSequence(blocks)
}
function blockDragStart(block, event) {
  draggedBlock.value = block.key
  draggedImage.value = ''
  event.stopPropagation()
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', block.key)
}
function memberDragStart(item, event) {
  draggedImage.value = item.id
  draggedBlock.value = ''
  event.stopPropagation()
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', `image:${item.id}`)
}
function extractMemberBeforeItem(id, anchorItemID = '') {
  const item = items.value.find((candidate) => candidate.id === id)
  if (!item || !item.spread_id) return
  const sourceKey = item.spread_id
  const sourceState = spreadSnapshot(sourceKey)
  item.spread_id = ''
  item.spread = ''
  item.spread_note = ''
  item.spread_prose_enabled = false
  applySpreadSnapshot(sourceKey, sourceState)
  normalizeSpreads()
  const blocks = sequenceBlocks.value
  const anchorIndex = anchorItemID ? blocks.findIndex((block) => block.items.some((member) => member.id === anchorItemID)) : blocks.length
  moveBlockToIndex(`image:${item.id}`, anchorIndex < 0 ? blocks.length : anchorIndex)
}
function moveMemberToSpread(id, targetKey, insertionIndex = null) {
  const item = items.value.find((candidate) => candidate.id === id)
  if (!item || !targetKey) return
  const sourceKey = String(item.spread_id || '')
  const sourceState = spreadSnapshot(sourceKey)
  const targetState = spreadSnapshot(targetKey)
  const originalTargetMembers = items.value.filter((candidate) => candidate.included && candidate.spread_id === targetKey)
  const sourcePosition = sourceKey === targetKey ? originalTargetMembers.findIndex((candidate) => candidate.id === id) : -1

  let working = items.value.filter((candidate) => candidate.id !== id)
  const targetMembers = working.filter((candidate) => candidate.included && candidate.spread_id === targetKey)
  let targetPosition = insertionIndex === null ? targetMembers.length : Math.max(0, Math.min(Number(insertionIndex) || 0, targetMembers.length + (sourceKey === targetKey ? 1 : 0)))
  if (sourceKey === targetKey && sourcePosition >= 0 && sourcePosition < targetPosition) targetPosition -= 1
  targetPosition = Math.max(0, Math.min(targetPosition, targetMembers.length))

  const firstTargetIndex = targetMembers.length ? working.findIndex((candidate) => candidate.id === targetMembers[0].id) : working.length
  const targetIDs = new Set(targetMembers.map((candidate) => candidate.id))
  const base = working.filter((candidate) => !targetIDs.has(candidate.id))

  item.author_as_photograph = true
  item.spread_id = targetKey
  item.spread = targetKey
  item.spread_note = ''
  item.spread_prose_enabled = false
  targetMembers.splice(targetPosition, 0, item)
  base.splice(Math.max(0, firstTargetIndex), 0, ...targetMembers)
  items.value = base

  applySpreadSnapshot(targetKey, targetState)
  if (sourceKey && sourceKey !== targetKey) applySpreadSnapshot(sourceKey, sourceState)
  normalizeSpreads()
}
function draggedImageID() {
  if (draggedImage.value) return draggedImage.value
  if (draggedBlock.value.startsWith('image:')) return draggedBlock.value.slice('image:'.length)
  return ''
}
function dropSequenceAt(insertionIndex, event) {
  event?.stopPropagation?.()
  if (draggedImage.value) {
    const blocks = sequenceBlocks.value
    let anchorItemID = ''
    for (let index = Math.max(0, Number(insertionIndex) || 0); index < blocks.length && !anchorItemID; index += 1) {
      anchorItemID = blocks[index].items.find((item) => item.id !== draggedImage.value)?.id || ''
    }
    extractMemberBeforeItem(draggedImage.value, anchorItemID)
  } else if (draggedBlock.value) {
    moveBlockToIndex(draggedBlock.value, insertionIndex)
  }
  clearDrag()
}
function dropOnSpread(group, event) {
  event?.stopPropagation?.()
  const id = draggedImageID()
  if (id) moveMemberToSpread(id, group.key, null)
  clearDrag()
}
function dropMemberAt(group, insertionIndex, event) {
  event?.stopPropagation?.()
  const id = draggedImageID()
  if (id) moveMemberToSpread(id, group.key, insertionIndex)
  clearDrag()
}
function removeItem(item) {
  item.included = false
  item.spread_id = ''
  item.spread = ''
  item.spread_note = ''
  item.spread_prose_enabled = false
  if (thumbnail.value === item.id) thumbnail.value = ''
  normalizeSpreads()
}
function restoreItem(item) { item.included = true }
function apply() {
  normalizeSpreads()
  emit('apply', {
    order: items.value.map((item) => item.id),
    selectedIds: included.value.map((item) => item.id),
    thumbnailToken: thumbnail.value,
    items: items.value.map((item) => ({ ...item })),
  })
}
function close() { emit('close') }
function keydown(event) { if (event.key === 'Escape') close() }
onMounted(() => { reset(); window.addEventListener('keydown', keydown) })
onBeforeUnmount(() => window.removeEventListener('keydown', keydown))
</script>

<template>
  <div class="image-organizer-overlay" @click.self="close">
    <section class="image-organizer image-organizer--workstation" role="dialog" aria-modal="true" :aria-label="`Organize images for ${projectTitle}`">
      <header>
        <div><strong>images / organize</strong><small>{{ projectTitle }} · {{ included.length }} active</small></div>
        <nav class="image-organizer-modes" aria-label="Image organization tools">
          <button type="button" :class="{ active: mode === 'organize' }" @click="mode = 'organize'">sequence + spreads</button>
          <button type="button" :class="{ active: mode === 'metadata' }" @click="mode = 'metadata'">metadata</button>
        </nav>
        <button type="button" aria-label="Close organizer" @click="close">X</button>
      </header>

      <div v-if="mode === 'organize'" class="image-organizer-layout image-organizer-layout--composition">
        <section class="image-organizer-library">
          <header>
            <div><strong>sequence</strong><span>drag images or spreads to reorder · select one or more images to deliberately create a spread</span></div>
            <div v-if="compositionEnabled" class="editor-actions">
              <button type="button" :disabled="!spreadSelection.length" @click="createSpread">create spread</button>
              <button type="button" :disabled="!spreadSelection.length" @click="separateSelected">remove selected from spread</button>
            </div>
          </header>
          <div class="organizer-sequence-blocks">
            <template v-for="(block, blockIndex) in sequenceBlocks" :key="block.key">
              <div
                class="organizer-block-drop-zone"
                :class="{ active: dragZone === `block:${blockIndex}` }"
                @dragover.prevent="dragZone = `block:${blockIndex}`"
                @dragleave="dragZone = ''"
                @drop="dropSequenceAt(blockIndex, $event)"
              ><span>drop here</span></div>
              <article
                class="organizer-sequence-block"
                :class="{ 'is-spread': block.type === 'spread', dragging: draggedBlock === block.key }"
              >
                <header class="organizer-sequence-block-header">
                  <div class="organizer-block-heading">
                    <span
                      class="organizer-block-drag-handle"
                      role="button"
                      tabindex="0"
                      draggable="true"
                      :aria-label="`Drag ${block.type} ${blockIndex + 1}`"
                      @dragstart="blockDragStart(block, $event)"
                      @dragend="clearDrag"
                    >↕ drag</span>
                    <div><strong>{{ String(blockIndex + 1).padStart(2, '0') }} · {{ block.type === 'spread' ? 'spread' : 'image' }}</strong><small v-if="block.type === 'spread'">{{ block.items.length }} images</small></div>
                  </div>
                  <button v-if="block.type === 'spread'" type="button" @click="separateSpread(block)">ungroup</button>
                </header>
                <div
                  class="organizer-sequence-block-stage"
                  :class="[`count-${block.items.length}`, { 'spread-drop-target': block.type === 'spread' }]"
                  @dragover.prevent
                  @drop="block.type === 'spread' ? dropOnSpread(block, $event) : null"
                >
                  <template v-for="(item, memberIndex) in block.items" :key="item.id">
                    <div
                      v-if="block.type === 'spread'"
                      class="organizer-member-drop-zone"
                      :class="{ active: memberDragZone === `${block.key}:${memberIndex}` }"
                      @dragover.prevent.stop="memberDragZone = `${block.key}:${memberIndex}`"
                      @dragleave="memberDragZone = ''"
                      @drop="dropMemberAt(block, memberIndex, $event)"
                    ><span>drop</span></div>
                    <figure :class="[`width-${item.display_width}`, { selected: spreadSelected(item) }]">
                      <button type="button" class="organizer-focal-stage" :disabled="!item.included" @click="setFocal($event, item)"><img :src="item.poster_url || item.url" :alt="item.alt_text || item.title"><i :style="{ left: `${item.focal_x}%`, top: `${item.focal_y}%` }"></i></button>
                      <figcaption>
                        <label v-if="compositionEnabled" class="organizer-spread-select"><input type="checkbox" :checked="spreadSelected(item)" @change="toggleSpreadSelection(item)"> select</label>
                        <span><strong>{{ item.title }}</strong><small v-if="item.date">{{ item.date }}</small><small>focal {{ item.focal_x }} / {{ item.focal_y }}</small></span>
                        <label v-if="block.type === 'spread'">width<select v-model="item.display_width"><option>small</option><option>medium</option><option>large</option><option>full</option></select></label>
                        <span
                          v-if="block.type === 'spread'"
                          class="organizer-member-drag-handle"
                          role="button"
                          tabindex="0"
                          draggable="true"
                          :aria-label="`Drag ${item.title} within spread`"
                          @dragstart="memberDragStart(item, $event)"
                          @dragend="clearDrag"
                        >↔ drag</span>
                      </figcaption>
                      <div class="organizer-image-actions">
                        <label class="organizer-thumbnail-choice"><span class="organizer-thumbnail-preview" :class="{ selected: thumbnail === item.id }"><img :src="item.poster_url || item.url" alt="" :style="{ objectPosition: `${item.focal_x}% ${item.focal_y}%` }"></span><span><input v-model="thumbnail" type="radio" :value="item.id">thumbnail</span></label>
                        <button type="button" @click="removeItem(item)">remove</button>
                      </div>
                    </figure>
                  </template>
                  <div
                    v-if="block.type === 'spread'"
                    class="organizer-member-drop-zone"
                    :class="{ active: memberDragZone === `${block.key}:${block.items.length}` }"
                    @dragover.prevent.stop="memberDragZone = `${block.key}:${block.items.length}`"
                    @dragleave="memberDragZone = ''"
                    @drop="dropMemberAt(block, block.items.length, $event)"
                  ><span>drop</span></div>
                </div>
                <div v-if="block.type === 'spread'" class="organizer-spread-prose">
                  <label><input type="checkbox" :checked="block.proseEnabled" @change="setSpreadEssayEnabled(block, $event.target.checked)"> attach essay / prose</label>
                  <textarea v-if="block.proseEnabled" :value="block.note" rows="5" placeholder="Optional text belonging to this spread in this publication." @input="setSpreadNote(block, $event.target.value)"></textarea>
                </div>
              </article>
            </template>
            <div
              class="organizer-block-drop-zone organizer-block-drop-zone--end"
              :class="{ active: dragZone === 'block:end' }"
              @dragover.prevent="dragZone = 'block:end'"
              @dragleave="dragZone = ''"
              @drop="dropSequenceAt(sequenceBlocks.length, $event)"
            ><span>drop at end</span></div>
          </div>
          <section v-if="omitted.length" class="organizer-removed-images"><header><strong>removed</strong><span>{{ omitted.length }}</span></header><div><button v-for="item in omitted" :key="item.id" type="button" @click="restoreItem(item)"><img :src="item.poster_url || item.url" alt=""><span>restore {{ item.title }}</span></button></div></section>
        </section>
        <aside class="image-organizer-tools">
          <section><h3>selection</h3><div class="organizer-button-grid"><button type="button" @click="selectAll(true)">restore all</button><button type="button" @click="selectAll(false)">remove all</button></div></section>
          <section><h3>sort</h3><div class="organizer-button-grid"><button type="button" @click="sortBy('title')">title</button><button type="button" @click="sortBy('date')">date</button><button type="button" @click="reverse">reverse</button></div></section>
          <section><h3>utilities</h3><div class="organizer-button-grid"><button type="button" @click="centerAllFocals">center focals</button><button type="button" @click="titlesToAlt">titles → missing alt</button><button v-if="compositionEnabled" type="button" @click="authorAll">author all</button></div></section>
          <section v-if="spreadGroups.length" class="image-organizer-preview"><h3>spreads</h3><ol><li v-for="(spread, index) in spreadGroups" :key="spread.key"><span>{{ String(index + 1).padStart(2, '0') }}</span><div><strong>{{ spread.items.length }} images</strong><small>{{ spread.proseEnabled ? 'essay attached' : 'images only' }}</small></div></li></ol></section>
        </aside>
      </div>

      <section v-else class="organizer-layout-workspace organizer-metadata-workspace">
        <header><div><strong>image metadata</strong><small>Edit image-facing fields without leaving the organizer.</small></div><div class="editor-actions"><button type="button" @click="centerAllFocals">center focals</button><button type="button" @click="titlesToAlt">titles → missing alt</button></div></header>
        <div class="organizer-metadata-list"><article v-for="item in items" :key="item.id" :class="{ omitted: !item.included }"><button type="button" class="organizer-focal-stage" :disabled="!item.included" @click="setFocal($event, item)"><img :src="item.poster_url || item.url" :alt="item.alt_text || item.title"><i :style="{ left: `${item.focal_x}%`, top: `${item.focal_y}%` }"></i></button><div><label>title<input v-model="item.title" :disabled="!item.included"></label><label>date<input v-model="item.date" :disabled="!item.included"></label><label>alt text<input v-model="item.alt_text" :disabled="!item.included"></label><label>description<textarea v-model="item.description" rows="3" :disabled="!item.included"></textarea></label><p v-if="compositionEnabled" class="organizer-authored-state">{{ item.authored || item.author_as_photograph ? 'Photograph identity enabled' : 'Photograph identity will be created on save' }}</p><button v-if="item.included" type="button" @click="removeItem(item)">remove image</button><button v-else type="button" @click="restoreItem(item)">restore image</button></div></article></div>
      </section>

      <footer><button type="button" @click="close">cancel</button><button type="button" class="primary-button" @click="apply">apply organization</button></footer>
    </section>
  </div>
</template>
