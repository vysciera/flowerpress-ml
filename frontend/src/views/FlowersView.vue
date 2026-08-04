<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const adjectives = ['quiet','ashen','little','north','soft','hollow','still','silver','late','pale','feral','hidden','low','patient','distant','velvet','winter','glass','sleepless','after','small','tender','wild','lunar','dust','blue','fallow','brief','open','slow','salt','paper','iron','wax','lucid','marrow','black','white','amber','violet','minute','weathered','subterranean','electric','moth','rain','hushed','nameless','western','brackish','threadbare','porcelain','burnt','cold','terminal','verdant','ghost','radiant','shallow','secret','remote','starless','early','unmade']
const nouns = ['poppy','reed','aster','bell','clover','sprig','button','bloom','anemone','dahlia','thistle','violet','marigold','iris','cosmos','fern','lily','orchid','tulip','yarrow','crocus','primrose','foxglove','daisy','lotus','snowdrop','zinnia','heather','moss','star','carnation','hellebore','lupine','amaranth','gentian','hyacinth','camellia','peony','verbena','ranunculus','wisteria','milkweed','nightshade','honeysuckle','fritillary','delphinium','chrysanthemum','gardenia','magnolia','lavender','borage','calendula','celandine','valerian','meadowsweet','saxifrage','hawthorn','dogwood','moonwort','sundew','bindweed','stonecrop','sea-holly','feverfew']
const crowns = [
  ['  . .  ',' . * . ','  \\|/  '], ['  o o  ','o  •  o','  /|\\  '], [' .-.-. ','(  o  )'," '-.-' "], ['  \\|/  ','--*-- ','  /|\\  '],
  ['  * *  ',' * o * ','  * *  '], ['   o   ',' o(O)o ','   o   '], [' . * . ','* · * · *',' . * . '], ['  /\\  ','< ** > ','  \\/  '],
  [' .---. ','( * * )'," '---' "], ['  + +  ','+  o  +','  + +  '], ['  ~*~  ','~*o*~ ','  ~*~  '], ['  <o>  ','<o*o> ','  <o>  '],
  ['  .^.  ','<  *  >',"  ''  "], ['   *   ',' * | * ','***o***'], ['  ( )  ','( (o) )','  ( )  '], ['  :*:  ',':*o*:','  :*:  '],
  [' .\\|/. ','<--o-->'," '/|\\' "], ['  {o}  ','{o*o} ','  {o}  '], ['  _*_  ','_/o\\_ ','  | |  '], ['  °°°  ','° * ° ','  °°°  '],
  ['  /o\\  ','/o*o\\ ','  \\o/  '], ['  [ ]  ','[*o*] ','  [ ]  '], ['  <>  ','<*o*> ','  <>  '], ['  :::  ',': o : ','  :::  '],
]
const stems = [
  ['   |   ','  / \\  '], ['   |   ',' --|   ','   |   '], ['   |   ','   |-- ','  / \\  '], ['   |   ','  /|   ','   |   '],
  ['   |   ','   |\\  ','  / \\  '], ['   !   ','  /!\\  '], ['   :   ','  /:\\  '], ['   |   ','  <|>  ','   |   '],
  ['   |   ','  /|\\  ','   |   '], ['   |   ',' _/ \\_ '], ['   |   ','  { }  ','   |   '], ['   |   ','  / \\  ',' /   \\ '],
  ['   |   ',' --+-- ','   |   '], ['   :   ',' ./:\\. ','   :   '], ['   |   ','  (|)  ','   |   '], ['   |   ',' < | > ','  / \\  '],
  ['   !   ',' --!-- ','   !   '], ['   |   ','  /|\\  ',' _/ | \\_'], ['   :   ','  {:}  ','   :   '], ['   |   ','   Y   ','  / \\  '],
  ['   ║   ','  ╱║╲  '], ['   │   ',' ╭─┤   ','   │   '], ['   ┆   ','  ├┈┤  ','   ┆   '], ['   |   ','  V|V  ','   |   '],
]
const rareCrowns = [
  ['   *   ',' * | * ','***†***'], ['  \\|/  ','--†-- ','  /|\\  '], ['  * *  ','*  †  *','  * *  '], [' .-†-. ','(  |  )'," '-.-' "],
  ['  <†>  ','<†|†> ','  <†>  '], ['  :†:  ',':†|†:','  :†:  '], ['   †   ',' † o † ','†††††††'], ['  /†\\  ','< †† > ','  \\†/  '],
  [' †-† ','†--|--†',' †-† '], [' .†. ','†(o)†'," '†' "], ['  ††  ','† o †','  ††  '], [' <†> ','<†o†>',' <†> '],
]

const STORAGE_KEY = 'neworigami-garden-v2'
const LEGACY_KEY = 'neworigami-garden-v1'
const GARDEN_WIDTH = 760
const GARDEN_HEIGHT = 340
const MIN_DISTANCE = 42
const MAX_GARDEN_FLOWERS = 72
const garden = ref([])
const collection = ref([])
const seasons = ref([])
const notebook = ref([])
const gardenSnapshots = ref([])
const snapshotName = ref('')
const seasonName = ref('garden 1')
const collapsed = ref(true)
const seedInput = ref('')
const generated = ref(0)
const totalCrosses = ref(0)
const tickCount = ref(0)
const selectedFlower = ref(null)
const seasonOpen = ref(false)
const selectedSeason = ref(null)
const notebookOpen = ref(false)
const notebookSeed = ref('')
const notebookName = ref('')
const notebookNote = ref('')
const notebookTags = ref('')
const notebookIntent = ref('observation')
const notebookQuery = ref('')
const notebookFilter = ref('all')
const selectedNotebookEntry = ref(null)
const copied = ref('')
let timer

const descendants = computed(() => selectedFlower.value ? allFlowers().filter((flower) => flower.parents?.some((parent) => parent.id === selectedFlower.value.id || parent.seed === selectedFlower.value.seed)) : [])
const selectedParents = computed(() => (selectedFlower.value?.parents || []).map((parent) => findFlower(parent.id, parent.seed)).filter(Boolean))
const notebookStats = computed(() => ({
  total: notebook.value.length,
  pressed: notebook.value.filter((entry) => entry.pressed).length,
  crosses: notebook.value.filter((entry) => entry.parents?.length || rareSeed(entry.seed)).length,
}))
const selectedNotebookParents = computed(() => (selectedNotebookEntry.value?.parentEntryIds || []).map((id) => notebook.value.find((entry) => entry.id === id)).filter(Boolean))
const selectedNotebookChildren = computed(() => selectedNotebookEntry.value ? notebook.value.filter((entry) => (entry.parentEntryIds || []).includes(selectedNotebookEntry.value.id)) : [])
const filteredNotebook = computed(() => {
  const query = notebookQuery.value.trim().toLowerCase()
  return notebook.value.filter((entry) => {
    if (notebookFilter.value === 'seeds' && entry.pressed) return false
    if (notebookFilter.value === 'pressed' && !entry.pressed) return false
    if (notebookFilter.value === 'crosses' && !(entry.parents?.length || rareSeed(entry.seed))) return false
    if (!query) return true
    const haystack = [entry.name, entry.seed, entry.note, entry.intent, entry.outcome, entry.resultNote, ...(entry.tags || [])].join(' ').toLowerCase()
    return haystack.includes(query)
  })
})

function hashSeed(value) { let hash = 2166136261; for (const character of String(value)) { hash ^= character.charCodeAt(0); hash = Math.imul(hash, 16777619) }; return hash >>> 0 }
function seededRandom(seed) { let value = seed >>> 0; return () => { value += 0x6D2B79F5; let result = value; result = Math.imul(result ^ (result >>> 15), result | 1); result ^= result + Math.imul(result ^ (result >>> 7), result | 61); return ((result ^ (result >>> 14)) >>> 0) / 4294967296 } }
function canonicalSeed(raw = '') { const value = String(raw).trim(); if (value) return value.slice(0, 96); const random = crypto.getRandomValues?.(new Uint32Array(1))[0] ?? Math.floor(Math.random() * 0xffffffff); return random.toString(16).toUpperCase().padStart(8, '0') }
function rareSeed(seed) { return /^X-/i.test(String(seed)) }
function traitsFor(seed) {
  const hash = hashSeed(String(seed).replace(/^X-/i, ''))
  return { crown: hash % crowns.length, stem: Math.floor(hash / crowns.length) % stems.length, petals: 3 + (hash % 10), symmetry: ['radial','bilateral','broken','spiral'][Math.floor(hash / 17) % 4], branching: ['single','forked','lateral','dense'][Math.floor(hash / 31) % 4], innerRing: ['open','closed','double','absent'][Math.floor(hash / 47) % 4], density: ['sparse','balanced','dense','compressed'][Math.floor(hash / 67) % 4], rotation: hash % 360, name: `${adjectives[hash % adjectives.length]} ${nouns[Math.floor(hash / adjectives.length) % nouns.length]}` }
}
function environmentalTraits(seed, position) {
  const random = seededRandom(hashSeed(`${seed}:${seasonName.value}:${tickCount.value}`))
  const neighbors = garden.value.filter((flower) => pixelDistance(flower, position) < 150).length
  return { season: seasonName.value, born_on_tick: tickCount.value, density_at_birth: garden.value.length, neighbors_at_birth: neighbors, light: random() > 0.5 ? 'open' : 'shaded', moisture: ['dry','balanced','wet'][Math.floor(random() * 3)], exposure: ['sheltered','edge','exposed'][Math.floor(random() * 3)] }
}
function cardArt(flower) { const traits = flower.traits || traitsFor(flower.seed); return [...(flower.rare ? rareCrowns[traits.crown % rareCrowns.length] : crowns[traits.crown % crowns.length]), ...stems[traits.stem % stems.length]].join('\n') }
function flowerSymbol(flower) { return flower.rare ? '𖤓' : flower.kind === 'natural' ? '𖧷' : 'ꕥ' }
function flowerName(flower) { return flower.customName || flower.name || traitsFor(flower.seed).name }
function pixelDistance(left, right) { return Math.hypot(((left.x - right.x) / 100) * GARDEN_WIDTH, ((left.y - right.y) / 100) * GARDEN_HEIGHT) }
function positionIsOpen(candidate, occupied) { return occupied.every((flower) => pixelDistance(candidate, flower) >= MIN_DISTANCE) }
function openPosition(seed, preferred = null, occupied = garden.value) {
  const columns = 15; const rows = 7; const random = seededRandom(hashSeed(`${seed}:position`)); const candidates = []
  for (let row = 0; row < rows; row++) for (let column = 0; column < columns; column++) candidates.push({ x: 5 + column * (90 / (columns - 1)), y: 10 + row * (80 / (rows - 1)), order: random() })
  if (preferred) candidates.sort((a,b) => Math.hypot(a.x - preferred.x, a.y - preferred.y) - Math.hypot(b.x - preferred.x, b.y - preferred.y) || a.order - b.order)
  else candidates.sort((a,b) => a.order - b.order)
  const available = candidates.find((candidate) => positionIsOpen(candidate, occupied)); return available ? { x: available.x, y: available.y } : null
}
function specimenState(flower) {
  if (flower.state === 'pressed') return 'pressed'
  const age = Math.max(0, tickCount.value - (flower.bornTick || 0))
  if (age === 0) return 'seed'
  if (age < 2) return 'emerging'
  if (age > 18) return 'dormant'
  return 'mature'
}
function normalizeStoredFlower(flower) {
  const seed = flower.rare && !rareSeed(flower.seed) ? `X-${flower.seed}` : flower.seed
  const normalized = { ...flower, id: flower.id || crypto.randomUUID?.() || `${Date.now()}-${Math.random()}`, seed, rare: Boolean(flower.rare || rareSeed(seed)), traits: flower.traits || traitsFor(seed), environment: flower.environment || {}, customName: flower.customName || '', note: flower.note || '', bornTick: Number(flower.bornTick) || 0, state: flower.state || 'mature' }
  normalized.state = specimenState(normalized)
  return normalized
}
function normalizeNotebookEntry(entry) {
  const seed = canonicalSeed(entry.seed)
  return {
    ...entry,
    id: entry.id || crypto.randomUUID?.() || String(Date.now()),
    seed,
    name: entry.name || traitsFor(seed).name,
    note: entry.note || '',
    tags: Array.isArray(entry.tags) ? entry.tags.filter(Boolean) : String(entry.tags || '').split(',').map((tag) => tag.trim()).filter(Boolean),
    intent: entry.intent || (entry.pressed ? 'specimen' : 'observation'),
    outcome: entry.outcome || 'open',
    resultNote: entry.resultNote || '',
    parentEntryIds: Array.isArray(entry.parentEntryIds) ? entry.parentEntryIds.filter(Boolean) : [],
    seasonIds: Array.isArray(entry.seasonIds) ? entry.seasonIds.filter(Boolean) : [],
    createdAt: Number(entry.createdAt || entry.pressedAt) || Date.now(),
    updatedAt: Number(entry.updatedAt) || 0,
  }
}
function snapshot() { return { garden: garden.value, collection: collection.value, generated: generated.value, totalCrosses: totalCrosses.value, tickCount: tickCount.value, seasonName: seasonName.value, notebook: notebook.value, snapshots: gardenSnapshots.value } }
function persist() { localStorage.setItem(STORAGE_KEY, JSON.stringify({ version: 3, ...snapshot(), seasons: seasons.value })) }
function reflowGarden() {
  const placed = []
  garden.value = garden.value.map((stored) => { const flower = normalizeStoredFlower(stored); const position = openPosition(flower.seed, { x: flower.x, y: flower.y }, placed); if (!position) return null; const next = { ...flower, ...position, name: flower.name || traitsFor(flower.seed).name }; placed.push(next); return next }).filter(Boolean)
  collection.value = collection.value.map(normalizeStoredFlower)
  seasons.value = seasons.value.map((season) => ({ ...season, garden: (season.garden || []).map(normalizeStoredFlower), collection: (season.collection || []).map(normalizeStoredFlower) }))
  gardenSnapshots.value = gardenSnapshots.value.map((item) => ({ ...item, kind: 'snapshot', garden: (item.garden || []).map(normalizeStoredFlower), collection: (item.collection || []).map(normalizeStoredFlower) }))
}
function restore() {
  try {
    const data = JSON.parse(localStorage.getItem(STORAGE_KEY) || localStorage.getItem(LEGACY_KEY) || 'null')
    if (!data) return
    garden.value = data.garden || []; collection.value = data.collection || []; seasons.value = data.seasons || []; notebook.value = (data.notebook || []).map(normalizeNotebookEntry); gardenSnapshots.value = data.snapshots || []; generated.value = data.generated || 0; totalCrosses.value = data.totalCrosses || 0; tickCount.value = data.tickCount || 0; seasonName.value = data.seasonName || `garden ${seasons.value.length + 1}`; reflowGarden(); persist()
  } catch { /* Invalid browser state is ignored. */ }
}
function addFlower(kind, options = {}) {
  while (garden.value.length >= MAX_GARDEN_FLOWERS) garden.value.shift()
  const suppliedSeed = canonicalSeed(options.seed); const rare = kind === 'rare' || rareSeed(suppliedSeed); const seed = rare && !rareSeed(suppliedSeed) ? `X-${suppliedSeed}` : suppliedSeed
  if (rare) totalCrosses.value++
  const traits = traitsFor(seed); let position = openPosition(seed, options.position)
  while (!position && garden.value.length) { garden.value.shift(); position = openPosition(seed, options.position) }
  if (!position) return null
  const flower = { id: crypto.randomUUID?.() || `${Date.now()}-${Math.random()}`, seed, kind, rare, name: options.name || traits.name, customName: '', note: '', traits, environment: environmentalTraits(seed, position), ...position, generation: options.generation || 1, parents: options.parents || [], bornAt: Date.now(), bornTick: tickCount.value, state: 'seed', new: Boolean(options.new) }
  garden.value.push(flower); generated.value++; persist(); return flower
}
function decodeSeedInput(raw) { if (!raw.startsWith('fp1:')) return { seed: raw }; const [, kind, encodedSeed] = raw.split(':'); try { return { kind: kind || 'user', seed: decodeURIComponent(encodedSeed || '') } } catch { return { seed: raw } } }
function generate() { const raw = seedInput.value.trim(); const decoded = decodeSeedInput(raw); const encodedSeed = /^(?:X-)?[0-9A-F]{8}$/i.test(decoded.seed); addFlower(decoded.kind || 'user', { seed: decoded.seed, name: decoded.seed && !encodedSeed && !raw.startsWith('fp1:') ? decoded.seed : undefined }); seedInput.value = '' }
function advanceTick() {
  tickCount.value++
  const now = Date.now()
  garden.value.forEach((flower) => { flower.state = specimenState(flower); if (flower.new && now - flower.bornAt > 12000) flower.new = false })
  if (garden.value.length < 64 && Math.random() < 0.78) addFlower(Math.random() < 0.018 ? 'rare' : 'natural')
  if (garden.value.length > 1 && garden.value.length < 68 && Math.random() < 0.24) {
    const candidates = garden.value.flatMap((left, index) => garden.value.slice(index + 1).map((right) => [left,right])).filter(([left,right]) => pixelDistance(left,right) < 128)
    if (candidates.length) {
      const [left,right] = candidates[Math.floor(Math.random() * candidates.length)]; const rare = Math.random() < ((left.rare || right.rare) ? 0.08 : 0.008); const childSeed = hashSeed(`${left.seed}:${right.seed}:${generated.value}:${tickCount.value}`).toString(16).toUpperCase().padStart(8,'0')
      addFlower(rare ? 'rare' : 'user', { seed: childSeed, position: { x: (left.x + right.x) / 2, y: (left.y + right.y) / 2 }, generation: Math.max(left.generation,right.generation) + 1, parents: [{ id:left.id, seed:left.seed, rare:left.rare, name:flowerName(left) }, { id:right.id, seed:right.seed, rare:right.rare, name:flowerName(right) }], new: true })
    }
  }
  persist()
}
function collect(flower) { if (!collection.value.some((item) => item.id === flower.id)) { collection.value.push(JSON.parse(JSON.stringify(flower))); persist() } }
function allFlowers() { return [...garden.value,...collection.value,...seasons.value.flatMap((season) => [...(season.garden || []),...(season.collection || [])]),...gardenSnapshots.value.flatMap((item) => [...(item.garden || []),...(item.collection || [])])].filter((flower,index,all) => all.findIndex((item) => item.id === flower.id) === index) }
function findFlower(id, seed) { return allFlowers().find((flower) => (id && flower.id === id) || (!id && flower.seed === seed)) }
function openFlower(flower) { selectedFlower.value = flower }
function saveAnnotation() { const flower = selectedFlower.value; if (!flower) return; allFlowers().filter((item) => item.id === flower.id).forEach((item) => { item.customName = flower.customName || ''; item.note = flower.note || '' }); persist() }
function clearGarden() { garden.value = []; collection.value = []; generated.value = 0; totalCrosses.value = 0; tickCount.value = 0; selectedFlower.value = null; persist() }
function archiveGarden() {
  if (garden.value.length || collection.value.length) seasons.value.unshift({ id: crypto.randomUUID?.() || String(Date.now()), name: seasonName.value || `garden ${seasons.value.length + 1}`, createdAt: Date.now(), closedAt: Date.now(), garden: JSON.parse(JSON.stringify(garden.value)), collection: JSON.parse(JSON.stringify(collection.value)), generated: generated.value, totalCrosses: totalCrosses.value, ticks: tickCount.value })
  clearGarden(); seasonName.value = `garden ${seasons.value.length + 1}`; persist()
}
function clearSeasons() { seasons.value = []; selectedSeason.value = null; persist() }
function loadSeason(season) { selectedSeason.value = season; seasonOpen.value = true }
function encodeFlower(flower) { return `fp1:${flower.kind}:${encodeURIComponent(flower.seed)}` }
async function copySeed(flower) { const code = encodeFlower(flower); try { await navigator.clipboard.writeText(code); copied.value = flower.id; setTimeout(() => { copied.value = '' },1500) } catch { seedInput.value = code } }
function exportGarden() { const blob = new Blob([JSON.stringify({ version: 3, exportedAt: new Date().toISOString(), ...snapshot(), seasons: seasons.value },null,2)], { type:'application/json' }); const url = URL.createObjectURL(blob); const link = document.createElement('a'); link.href=url; link.download='neworigami-garden.json'; link.click(); URL.revokeObjectURL(url) }
async function importGarden(event) { const file=event.target.files?.[0]; event.target.value=''; if(!file)return; try { const data=JSON.parse(await file.text()); garden.value=data.garden||[]; collection.value=data.collection||[]; seasons.value=data.seasons||[]; notebook.value=(data.notebook||[]).map(normalizeNotebookEntry); gardenSnapshots.value=data.snapshots||[]; generated.value=data.generated||0; totalCrosses.value=data.totalCrosses||0; tickCount.value=data.tickCount||0; seasonName.value=data.seasonName||`garden ${seasons.value.length+1}`; reflowGarden(); persist() } catch { /* Invalid imports do not replace state. */ } }
function saveToNotebook(flower = selectedFlower.value) {
  if (flower) {
    notebookSeed.value = flower.seed
    notebookName.value = flowerName(flower)
    notebookNote.value = flower.note || ''
    notebookTags.value = [flower.kind, specimenState(flower), flower.rare ? 'cross' : ''].filter(Boolean).join(', ')
    notebookIntent.value = flower.parents?.length ? 'crossing' : 'observation'
  }
  notebookOpen.value = true
}
function addNotebookEntry() {
  const seed = canonicalSeed(notebookSeed.value)
  const tags = notebookTags.value.split(',').map((tag) => tag.trim()).filter(Boolean)
  const existing = notebook.value.find((entry) => entry.seed === seed && !entry.pressed)
  if (existing) {
    existing.name = notebookName.value || existing.name
    existing.note = notebookNote.value || existing.note
    existing.tags = tags.length ? tags : existing.tags
    existing.intent = notebookIntent.value || existing.intent
    existing.updatedAt = Date.now()
  } else {
    notebook.value.unshift(normalizeNotebookEntry({
      id: crypto.randomUUID?.() || String(Date.now()), seed, name: notebookName.value || traitsFor(seed).name,
      note: notebookNote.value, tags, intent: notebookIntent.value, createdAt: Date.now(), pressed: false,
    }))
  }
  notebookSeed.value = ''
  notebookName.value = ''
  notebookNote.value = ''
  notebookTags.value = ''
  notebookIntent.value = 'observation'
  persist()
}
function pressToNotebook(flower = selectedFlower.value) {
  if (!flower) return
  const entry = {
    id: crypto.randomUUID?.() || String(Date.now()), seed: flower.seed, name: flowerName(flower), note: flower.note || '',
    pressed: true, pressedAt: Date.now(), symbol: flowerSymbol(flower), art: cardArt(flower), kind: flower.kind,
    generation: flower.generation, parents: JSON.parse(JSON.stringify(flower.parents || [])), traits: JSON.parse(JSON.stringify(flower.traits || {})),
    environment: JSON.parse(JSON.stringify(flower.environment || {})),
    parentEntryIds: (flower.parents || []).map((parent) => notebook.value.find((candidate) => candidate.seed === parent.seed)?.id).filter(Boolean),
    seasonIds: seasons.value.filter((season) => (season.collection || []).some((item) => item.seed === flower.seed)).map((season) => season.id),
  }
  notebook.value.unshift(normalizeNotebookEntry(entry))
  allFlowers().filter((item) => item.id === flower.id).forEach((item) => { item.state = 'pressed' })
  selectedFlower.value = { ...flower, state: 'pressed' }
  persist()
}
function plantNotebook(entry) { addFlower(entry.kind || 'user', { seed: entry.seed, name: entry.name }); notebookOpen.value = false }
async function copyNotebookSeed(entry) {
  const code = `fp1:${entry.kind || 'user'}:${encodeURIComponent(entry.seed)}`
  try { await navigator.clipboard.writeText(code); copied.value = entry.id; setTimeout(() => { copied.value = '' }, 1500) }
  catch { seedInput.value = code }
}
function openNotebookEntry(entry) { selectedNotebookEntry.value = entry }
function saveNotebookEntry() {
  if (!selectedNotebookEntry.value) return
  const target = notebook.value.find((entry) => entry.id === selectedNotebookEntry.value.id)
  if (!target) return
  target.name = selectedNotebookEntry.value.name || traitsFor(target.seed).name
  target.note = selectedNotebookEntry.value.note || ''
  target.intent = selectedNotebookEntry.value.intent || 'observation'
  target.tags = Array.isArray(selectedNotebookEntry.value.tags) ? selectedNotebookEntry.value.tags : String(selectedNotebookEntry.value.tags || '').split(',').map((tag) => tag.trim()).filter(Boolean)
  target.outcome = selectedNotebookEntry.value.outcome || 'open'
  target.resultNote = selectedNotebookEntry.value.resultNote || ''
  target.parentEntryIds = [...new Set((selectedNotebookEntry.value.parentEntryIds || []).filter((id) => id !== target.id))]
  target.seasonIds = [...new Set(selectedNotebookEntry.value.seasonIds || [])]
  target.updatedAt = Date.now()
  selectedNotebookEntry.value = target
  persist()
}
function removeNotebookEntry(id) { notebook.value = notebook.value.filter((item) => item.id !== id).map((entry) => ({ ...entry, parentEntryIds: (entry.parentEntryIds || []).filter((parentID) => parentID !== id) })); if (selectedNotebookEntry.value?.id === id) selectedNotebookEntry.value = null; persist() }
function createGardenSnapshot() {
  const name = snapshotName.value.trim() || `${seasonName.value} — snapshot ${gardenSnapshots.value.length + 1}`
  gardenSnapshots.value.unshift({ id: crypto.randomUUID?.() || String(Date.now()), kind: 'snapshot', name, createdAt: Date.now(), garden: JSON.parse(JSON.stringify(garden.value)), collection: JSON.parse(JSON.stringify(collection.value)), generated: generated.value, totalCrosses: totalCrosses.value, ticks: tickCount.value })
  snapshotName.value = ''
  persist()
}
function clearGardenSnapshots() { gardenSnapshots.value = []; if (selectedSeason.value?.kind === 'snapshot') selectedSeason.value = null; persist() }
function loadSnapshot(item) { selectedSeason.value = item; seasonOpen.value = true }
function notebookEntryName(id) { return notebook.value.find((entry) => entry.id === id)?.name || 'missing entry' }
function keydown(event) { if(event.key==='Escape'){ selectedFlower.value=null; selectedNotebookEntry.value=null; seasonOpen.value=false; notebookOpen.value=false } }

restore()
onMounted(() => { timer = setInterval(advanceTick, 5000); window.addEventListener('keydown', keydown) })
onBeforeUnmount(()=>{ clearInterval(timer); window.removeEventListener('keydown',keydown) })
</script>

<template>
  <section class="flowers-page">
    <header class="flowers-intro">
      <div><h2>flowers/</h2><p>a small garden.<br>each flower is unique,<br>for a moment.</p></div>
      <form @submit.prevent="generate"><h2>plant by name or seed</h2><div class="inline-form"><input v-model="seedInput" aria-label="Flower name, seed, or fp1 code" placeholder="name, seed, or fp1 code"><button type="submit">plant</button></div><p class="flower-note flower-note--seed">flowers grow naturally on each tick.<br>nearby flowers may breed and create new ones.</p></form>
    </header>
    <div class="garden-tools"><label>season<input v-model="seasonName"></label><button type="button" @click="archiveGarden">archive / new garden</button><button type="button" @click="selectedSeason=null; seasonOpen=true">seasons ({{ seasons.length }} / {{ gardenSnapshots.length }} snapshots)</button><button type="button" @click="notebookOpen=true">seed notebook ({{ notebook.length }})</button><button type="button" @click="clearGarden">clear garden</button></div>
    <div class="flower-stats"><span>tick: 5s</span><span>generated: {{ generated }}</span><span>total crosses: {{ totalCrosses }}</span></div>
    <div class="flower-legend"><span>ꕥ user flower</span><span>𖧷 natural flower</span><span>𖤓 rare flower (cross)</span></div>
    <section class="garden-box" aria-label="Growing flower garden">
      <button v-for="flower in garden" :key="flower.id" type="button" class="growing-flower" :class="`state-${specimenState(flower)}`" :style="{ left:`${flower.x}%`, top:`${flower.y}%` }" :aria-label="`Collect ${flowerName(flower)}`" @click="collect(flower)"><span>{{ flowerSymbol(flower) }}</span><small v-if="flower.new">new</small></button>
    </section>
    <div class="collection-bar"><button type="button" class="collapse-toggle" :aria-expanded="!collapsed" @click="collapsed=!collapsed"><span>𖧷<br>|</span> {{ collection.length }} flowers {{ collapsed ? '▸' : '▾' }}</button></div>
    <section v-if="!collapsed" class="flower-cards">
      <button v-for="flower in collection" :key="flower.id" type="button" class="flower-card" @click="openFlower(flower)"><h3>{{ flowerName(flower) }}<span v-if="flower.rare"> - cross</span></h3><pre>{{ cardArt(flower) }}</pre><p>seed: {{ flower.seed }}</p><p>state: {{ specimenState(flower) }}</p><p v-if="flower.parents?.length">parents: {{ flower.parents.map((parent)=>parent.seed).join(' / ') }}</p><p v-if="flower.generation>1">generation: {{ flower.generation }}</p><small v-if="flower.note">annotated</small></button>
    </section>
  </section>

  <div v-if="selectedFlower" class="flower-detail-overlay" @click.self="selectedFlower=null">
    <section class="flower-detail-dialog" role="dialog" aria-modal="true" :aria-label="flowerName(selectedFlower)">
      <button type="button" class="dialog-x" aria-label="Close flower details" @click="selectedFlower=null">X</button>
      <h2>{{ flowerName(selectedFlower) }}<span v-if="selectedFlower.rare"> — cross</span></h2><pre>{{ cardArt(selectedFlower) }}</pre>
      <dl>
        <div><dt>seed</dt><dd>{{ selectedFlower.seed }} <button type="button" class="link-button" @click="copySeed(selectedFlower)">{{ copied===selectedFlower.id?'copied':'copy fp1' }}</button></dd></div>
        <div><dt>origin</dt><dd>{{ selectedFlower.kind }}</dd></div><div><dt>generation</dt><dd>{{ selectedFlower.generation }}</dd></div><div><dt>state</dt><dd>{{ specimenState(selectedFlower) }}</dd></div>
        <div><dt>traits</dt><dd>{{ selectedFlower.traits.petals }} petals · {{ selectedFlower.traits.symmetry }} · {{ selectedFlower.traits.branching }} · {{ selectedFlower.traits.innerRing }} ring · {{ selectedFlower.traits.density }} · {{ selectedFlower.traits.rotation }}°</dd></div>
        <div><dt>environment</dt><dd>{{ selectedFlower.environment.season || 'unknown season' }} · {{ selectedFlower.environment.light }} · {{ selectedFlower.environment.moisture }} · {{ selectedFlower.environment.exposure }} · {{ selectedFlower.environment.neighbors_at_birth || 0 }} neighbors</dd></div>
        <div v-if="selectedParents.length"><dt>parents</dt><dd><button v-for="parent in selectedParents" :key="parent.id" type="button" class="link-button" @click="openFlower(parent)">{{ flowerName(parent) }}</button></dd></div>
        <div v-if="descendants.length"><dt>descendants</dt><dd><button v-for="child in descendants" :key="child.id" type="button" class="link-button" @click="openFlower(child)">{{ flowerName(child) }}</button></dd></div>
      </dl>
      <div class="flower-annotation"><label>personal name<input v-model="selectedFlower.customName" @change="saveAnnotation"></label><label>note<textarea v-model="selectedFlower.note" rows="4" @change="saveAnnotation"></textarea></label><div class="editor-actions"><button type="button" @click="saveAnnotation">save annotation</button><button type="button" @click="saveToNotebook(selectedFlower)">save seed</button><button type="button" @click="pressToNotebook(selectedFlower)">press specimen into notebook</button></div></div>
    </section>
  </div>

  <div v-if="seasonOpen" class="flower-detail-overlay" @click.self="seasonOpen=false">
    <section class="flower-detail-dialog season-dialog" role="dialog" aria-modal="true" aria-label="Garden seasons">
      <button type="button" class="dialog-x" @click="seasonOpen=false">X</button>
      <template v-if="selectedSeason"><button type="button" class="link-button" @click="selectedSeason=null">← seasons</button><h2>{{ selectedSeason.name }}</h2><p><template v-if="selectedSeason.kind === 'snapshot'">read-only garden snapshot · {{ new Date(selectedSeason.createdAt).toLocaleString() }} · </template>{{ selectedSeason.collection.length }} collected · {{ selectedSeason.generated }} generated · {{ selectedSeason.totalCrosses }} crosses · {{ selectedSeason.ticks || 0 }} ticks</p><div class="flower-cards"><button v-for="flower in selectedSeason.collection" :key="flower.id" type="button" class="flower-card" @click="openFlower(flower);seasonOpen=false"><h3>{{ flowerName(flower) }}</h3><pre>{{ cardArt(flower) }}</pre><p>{{ flower.seed }}</p></button></div></template>
      <template v-else><header class="season-dialog-header"><div><h2>garden archive</h2><p>Portable seasons, read-only snapshots, and historical specimens.</p></div><div class="editor-actions"><button type="button" @click="exportGarden">export</button><label class="link-button">import<input class="visually-hidden" type="file" accept="application/json,.json" @change="importGarden"></label><button type="button" @click="clearSeasons">clear seasons</button></div></header>
        <section class="garden-snapshot-controls"><h3>garden snapshots</h3><div class="inline-form"><input v-model="snapshotName" placeholder="snapshot name"><button type="button" @click="createGardenSnapshot">save current state</button><button type="button" :disabled="!gardenSnapshots.length" @click="clearGardenSnapshots">clear snapshots</button></div><div class="season-list snapshot-list"><button v-for="item in gardenSnapshots" :key="item.id" type="button" @click="loadSnapshot(item)"><strong>{{ item.name }}</strong><span>{{ item.garden.length }} growing · {{ item.collection.length }} collected</span><small>{{ new Date(item.createdAt).toLocaleString() }}</small></button><p v-if="!gardenSnapshots.length">No saved snapshots.</p></div></section>
        <section><h3>archived seasons</h3><div class="season-list"><button v-for="season in seasons" :key="season.id" type="button" @click="loadSeason(season)"><strong>{{ season.name }}</strong><span>{{ season.collection.length }} collected</span><small>{{ new Date(season.closedAt).toLocaleString() }}</small></button><p v-if="!seasons.length">No archived gardens.</p></div></section></template>
    </section>
  </div>

  <div v-if="notebookOpen" class="flower-detail-overlay" @click.self="notebookOpen=false">
    <section class="flower-detail-dialog notebook-dialog" role="dialog" aria-modal="true" aria-label="Seed notebook">
      <button type="button" class="dialog-x" @click="notebookOpen=false">X</button>
      <header class="notebook-header"><div><h2>seed notebook</h2><p>Saved seeds, crossing intentions, and pressed specimens.</p></div><dl><div><dt>entries</dt><dd>{{ notebookStats.total }}</dd></div><div><dt>pressed</dt><dd>{{ notebookStats.pressed }}</dd></div><div><dt>crosses</dt><dd>{{ notebookStats.crosses }}</dd></div></dl></header>
      <div class="notebook-workspace">
        <section class="notebook-entry-panel">
          <form class="seed-notebook-form" @submit.prevent="addNotebookEntry">
            <label>seed<input v-model="notebookSeed" required></label>
            <label>name<input v-model="notebookName" placeholder="generated when blank"></label>
            <label>intent<select v-model="notebookIntent"><option value="observation">observation</option><option value="crossing">crossing</option><option value="reserve">reserve</option><option value="specimen">specimen</option></select></label>
            <label>tags<input v-model="notebookTags" placeholder="comma separated"></label>
            <label class="notebook-note-field">notes<textarea v-model="notebookNote" rows="4" placeholder="conditions, intended parent, or result"></textarea></label>
            <button type="submit">save entry</button>
          </form>
          <div class="notebook-filters"><input v-model="notebookQuery" type="search" placeholder="search notebook"><select v-model="notebookFilter"><option value="all">all entries</option><option value="seeds">saved seeds</option><option value="pressed">pressed specimens</option><option value="crosses">crosses</option></select></div>
          <div class="seed-notebook-list">
            <article v-for="entry in filteredNotebook" :key="entry.id" :class="{ 'pressed-entry': entry.pressed, active: selectedNotebookEntry?.id === entry.id }">
              <button type="button" class="notebook-entry-open" @click="openNotebookEntry(entry)">
                <pre v-if="entry.pressed">{{ entry.art }}</pre>
                <span><strong>{{ entry.name }}</strong><small>{{ entry.pressed ? 'pressed specimen' : entry.intent }}</small><code>{{ entry.seed }}</code><em v-if="entry.tags?.length">{{ entry.tags.join(' · ') }}</em></span>
              </button>
              <button type="button" @click="plantNotebook(entry)">plant</button>
              <button type="button" @click="copyNotebookSeed(entry)">{{ copied === entry.id ? 'copied' : 'copy' }}</button>
              <button type="button" @click="removeNotebookEntry(entry.id)">remove</button>
            </article>
            <p v-if="!filteredNotebook.length">No matching notebook entries.</p>
          </div>
        </section>
        <aside class="notebook-detail-panel">
          <template v-if="selectedNotebookEntry">
            <header><div><strong>{{ selectedNotebookEntry.name }}</strong><code>{{ selectedNotebookEntry.seed }}</code></div><button type="button" class="link-button" @click="selectedNotebookEntry=null">close</button></header>
            <pre v-if="selectedNotebookEntry.pressed">{{ selectedNotebookEntry.art }}</pre>
            <label>name<input v-model="selectedNotebookEntry.name"></label>
            <label>intent<select v-model="selectedNotebookEntry.intent"><option value="observation">observation</option><option value="crossing">crossing</option><option value="reserve">reserve</option><option value="specimen">specimen</option></select></label>
            <label>tags<input :value="(selectedNotebookEntry.tags || []).join(', ')" @input="selectedNotebookEntry.tags = $event.target.value.split(',').map((tag) => tag.trim()).filter(Boolean)"></label>
            <label>notes<textarea v-model="selectedNotebookEntry.note" rows="7"></textarea></label>
            <section class="notebook-relationships"><h3>relationships</h3><label>parent seeds / intended crosses<select v-model="selectedNotebookEntry.parentEntryIds" multiple size="6"><option v-for="entry in notebook.filter((item) => item.id !== selectedNotebookEntry.id)" :key="entry.id" :value="entry.id">{{ entry.name }} — {{ entry.seed }}</option></select></label><label>outcome<select v-model="selectedNotebookEntry.outcome"><option value="open">open</option><option value="successful">successful</option><option value="failed">failed</option><option value="inconclusive">inconclusive</option></select></label><label>result notes<textarea v-model="selectedNotebookEntry.resultNote" rows="4"></textarea></label><label v-if="seasons.length">linked seasons<select v-model="selectedNotebookEntry.seasonIds" multiple size="4"><option v-for="season in seasons" :key="season.id" :value="season.id">{{ season.name }}</option></select></label><div v-if="selectedNotebookParents.length || selectedNotebookChildren.length" class="notebook-lineage"><p v-if="selectedNotebookParents.length"><strong>parents</strong><button v-for="entry in selectedNotebookParents" :key="entry.id" type="button" class="link-button" @click="openNotebookEntry(entry)">{{ entry.name }}</button></p><p v-if="selectedNotebookChildren.length"><strong>results / descendants</strong><button v-for="entry in selectedNotebookChildren" :key="entry.id" type="button" class="link-button" @click="openNotebookEntry(entry)">{{ entry.name }}</button></p></div></section>
            <dl v-if="selectedNotebookEntry.pressed">
              <div><dt>generation</dt><dd>{{ selectedNotebookEntry.generation || 1 }}</dd></div>
              <div v-if="selectedNotebookEntry.parents?.length"><dt>parents</dt><dd>{{ selectedNotebookEntry.parents.map((parent) => parent.seed).join(' / ') }}</dd></div>
              <div v-if="selectedNotebookEntry.environment"><dt>environment</dt><dd>{{ selectedNotebookEntry.environment.season || 'unknown season' }} · {{ selectedNotebookEntry.environment.light }} · {{ selectedNotebookEntry.environment.moisture }} · {{ selectedNotebookEntry.environment.exposure }}</dd></div>
              <div v-if="selectedNotebookEntry.traits"><dt>traits</dt><dd>{{ selectedNotebookEntry.traits.petals }} petals · {{ selectedNotebookEntry.traits.symmetry }} · {{ selectedNotebookEntry.traits.branching }}</dd></div>
            </dl>
            <div class="editor-actions"><button type="button" @click="saveNotebookEntry">save changes</button><button type="button" @click="plantNotebook(selectedNotebookEntry)">plant seed</button></div>
          </template>
          <div v-else class="notebook-detail-empty"><span>○</span><p>Select an entry to inspect or revise it.</p></div>
        </aside>
      </div>
    </section>
  </div>
</template>
