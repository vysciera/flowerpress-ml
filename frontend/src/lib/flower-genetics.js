export const COLS = 5
export const ROWS = 5
export const TOTAL = COLS * ROWS

export const ORIGINS = ['ꕥ', '𖧷', '𖤓']
export const COMMON_FORMS = ['○', '□', '△', '◇']
export const RARE_FORMS = ['𖧷', 'ꕤ', '✴︎']
export const MOST_RARE_FORMS = ['ꕥ', '𖤓', '𑁍']
export const COMMON_COLORS = ['rose', 'violet', 'blue', 'amber', 'cream']
export const RARE_COLORS = ['silver', 'cobalt', 'black-violet', 'verdigris', 'near-white']
export const INFLORESCENCES = ['solitary', 'raceme', 'racemose corymb', 'anthela', 'simple dichasium', 'spike', 'umbelliform cyme']
export const INFLO_PLACEMENTS = ['terminal', 'upper-lateral', 'crown']

export const CHROMOSOMES = [
  { name: 'chr I', loci: ['Q', 'G', 'T', 'P', 'D', 'L', 'V'] },
  { name: 'chr II', loci: ['H', 'R', 'W', 'B', 'A', 'N'] },
  { name: 'chr III', loci: ['I', 'X', 'F', 'C', 'S'] },
]

export const ALL_LOCI = CHROMOSOMES.flatMap((chromosome) => chromosome.loci)

export const LOCUS_META = [
  { key: 'F', label: 'flower form', type: 'select', options: [...COMMON_FORMS, ...RARE_FORMS, ...MOST_RARE_FORMS] },
  { key: 'C', label: 'bloom color', type: 'select', options: [...COMMON_COLORS, ...RARE_COLORS] },
  { key: 'I', label: 'inflorescence', type: 'select', options: INFLORESCENCES },
  { key: 'X', label: 'inflorescence placement', type: 'select', options: INFLO_PLACEMENTS },
  { key: 'Q', label: 'seed dormancy', type: 'number', min: 0, max: 3, step: 1 },
  { key: 'G', label: 'germination duration', type: 'number', min: 1, max: 3, step: 1 },
  { key: 'H', label: 'height', type: 'number', min: 38, max: 78, step: 1 },
  { key: 'R', label: 'shade response', type: 'number', min: 5, max: 60, step: 1 },
  { key: 'W', label: 'moisture response', type: 'number', min: 5, max: 60, step: 1 },
  { key: 'B', label: 'branching', type: 'number', min: 10, max: 88, step: 1 },
  { key: 'A', label: 'branch angle', type: 'number', min: 26, max: 52, step: 1 },
  { key: 'T', label: 'growth tempo', type: 'number', min: 3, max: 6, step: 1 },
  { key: 'P', label: 'flowering onset', type: 'number', min: 1, max: 5, step: 1 },
  { key: 'D', label: 'flower decay', type: 'number', min: 2, max: 6, step: 1 },
  { key: 'L', label: 'longevity', type: 'number', min: 2, max: 6, step: 1 },
  { key: 'V', label: 'seed viability', type: 'number', min: 70, max: 100, step: 1 },
  { key: 'N', label: 'developmental noise', type: 'number', min: 0, max: 30, step: 1 },
  { key: 'S', label: 'fertility', type: 'number', min: 40, max: 100, step: 1 },
]

export const COLOR_HEX = {
  rose: '#a8737c', violet: '#7b7194', blue: '#6f8199', amber: '#b08a55', cream: '#b6aa8f',
  mauve: '#8f748b', indigo: '#656d8f', blush: '#b28c8e', 'pale amber': '#b9a174',
  'powder blue': '#8395a5', lilac: '#9586a4', coral: '#b17c69', plum: '#806577', sage: '#7f8b79',
  silver: '#85878a', cobalt: '#51688f', 'black-violet': '#514858', verdigris: '#668b7b', 'near-white': '#c3c0b9',
}

const COLOR_MIX = {
  'blue|rose': 'mauve', 'blue|violet': 'indigo', 'cream|rose': 'blush', 'amber|cream': 'pale amber',
  'blue|cream': 'powder blue', 'cream|violet': 'lilac', 'amber|rose': 'coral', 'rose|violet': 'plum', 'amber|blue': 'sage',
}

export function clone(value) {
  return value == null ? value : JSON.parse(JSON.stringify(value))
}

export function clamp(value, min, max) {
  return Math.max(min, Math.min(max, value))
}

export function hash(text) {
  let value = 2166136261
  for (const character of String(text)) {
    value ^= character.charCodeAt(0)
    value = Math.imul(value, 16777619)
  }
  return value >>> 0
}

export function seededValue(seed, salt, max = 1000) {
  return hash(`${seed}|${salt}`) % max
}

export function choose(seed, salt, values) {
  return values[seededValue(seed, salt, values.length)]
}

export function average(pair) {
  return (Number(pair?.[0] ?? 0) + Number(pair?.[1] ?? 0)) / 2
}

export function coordinate(index) {
  return `${String.fromCharCode(65 + (index % COLS))}${Math.floor(index / COLS) + 1}`
}

export function randomSeedCode() {
  const alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'
  let value = ''
  for (let index = 0; index < 8; index += 1) value += alphabet[Math.floor(Math.random() * alphabet.length)]
  return `${value.slice(0, 4)}-${value.slice(4)}`
}

export function randomSeed() {
  return `FP-${ORIGINS[Math.floor(Math.random() * ORIGINS.length)]}-${randomSeedCode()}`
}

export function normalizeSeed(raw) {
  const value = String(raw || '').trim()
  if (!value) return ''
  if (/^FP-[^\s-]+-[A-Z0-9]{4}-[A-Z0-9]{4}$/u.test(value)) return value
  const legacy = value.slice(0, 96)
  const code = hash(legacy).toString(36).toUpperCase().padStart(8, '0').slice(0, 8)
  const origin = ORIGINS[seededValue(legacy, 'legacy-origin', ORIGINS.length)]
  return `FP-${origin}-${code.slice(0, 4)}-${code.slice(4)}`
}

export function isMostRareForm(value) {
  return MOST_RARE_FORMS.includes(value)
}

export function isRareForm(value) {
  return RARE_FORMS.includes(value) || MOST_RARE_FORMS.includes(value)
}

export function isRareColor(value) {
  return RARE_COLORS.includes(value)
}

export function rarity(value) {
  if (isMostRareForm(value)) return 'most rare'
  if (RARE_FORMS.includes(value) || isRareColor(value)) return 'rare'
  return 'common'
}

export function randomGenome(seed) {
  const formPool = [...COMMON_FORMS, ...COMMON_FORMS, ...COMMON_FORMS, ...COMMON_FORMS, ...RARE_FORMS, ...RARE_FORMS, ...MOST_RARE_FORMS]
  const colorPool = [...COMMON_COLORS, ...COMMON_COLORS, ...COMMON_COLORS, ...RARE_COLORS]
  return {
    F: [choose(seed, 'F0', formPool), choose(seed, 'F1', formPool)],
    C: [choose(seed, 'C0', colorPool), choose(seed, 'C1', colorPool)],
    I: [choose(seed, 'I0', INFLORESCENCES), choose(seed, 'I1', INFLORESCENCES)],
    X: [choose(seed, 'X0', INFLO_PLACEMENTS), choose(seed, 'X1', INFLO_PLACEMENTS)],
    Q: [seededValue(seed, 'Q0', 4), seededValue(seed, 'Q1', 4)],
    G: [1 + seededValue(seed, 'G0', 3), 1 + seededValue(seed, 'G1', 3)],
    H: [42 + seededValue(seed, 'H0', 29), 42 + seededValue(seed, 'H1', 29)],
    R: [10 + seededValue(seed, 'R0', 41), 10 + seededValue(seed, 'R1', 41)],
    W: [10 + seededValue(seed, 'W0', 41), 10 + seededValue(seed, 'W1', 41)],
    B: [18 + seededValue(seed, 'B0', 58), 18 + seededValue(seed, 'B1', 58)],
    A: [28 + seededValue(seed, 'A0', 21), 28 + seededValue(seed, 'A1', 21)],
    T: [3 + seededValue(seed, 'T0', 4), 3 + seededValue(seed, 'T1', 4)],
    P: [1 + seededValue(seed, 'P0', 5), 1 + seededValue(seed, 'P1', 5)],
    D: [2 + seededValue(seed, 'D0', 5), 2 + seededValue(seed, 'D1', 5)],
    L: [2 + seededValue(seed, 'L0', 5), 2 + seededValue(seed, 'L1', 5)],
    V: [70 + seededValue(seed, 'V0', 31), 70 + seededValue(seed, 'V1', 31)],
    N: [seededValue(seed, 'N0', 31), seededValue(seed, 'N1', 31)],
    S: [40 + seededValue(seed, 'S0', 61), 40 + seededValue(seed, 'S1', 61)],
  }
}

export function expressedForm(pair) {
  const mostRare = pair.filter(isMostRareForm)
  const rare = pair.filter((value) => RARE_FORMS.includes(value))
  const common = pair.filter((value) => COMMON_FORMS.includes(value))
  if (mostRare.length === 2 && mostRare[0] === mostRare[1]) return mostRare[0]
  if (mostRare.length === 2) return choose(pair.join('|'), 'most-rare-form', mostRare)
  if (rare.length === 2 && rare[0] === rare[1]) return rare[0]
  if (rare.length === 2) return choose(pair.join('|'), 'rare-form', rare)
  if (common.length) return common[seededValue(pair.join('|'), 'common-form', common.length)]
  return pair[0]
}

export function expressedColor(pair) {
  const rare = pair.filter(isRareColor)
  if (rare.length === 2 && rare[0] === rare[1]) return rare[0]
  if (rare.length === 2) return choose(pair.join('|'), 'rare-color', rare)
  if (rare.length === 1) return pair.find((value) => !isRareColor(value)) || rare[0]
  if (pair[0] === pair[1]) return pair[0]
  const key = [...pair].sort().join('|')
  return COLOR_MIX[key] || pair[seededValue(key, 'color-expression', 2)]
}

export function expressedChoice(pair, salt) {
  if (pair[0] === pair[1]) return pair[0]
  return pair[seededValue(pair.join('|'), salt, 2)]
}

export function homozygosity(genome) {
  const fixed = ALL_LOCI.filter((locus) => String(genome?.[locus]?.[0]) === String(genome?.[locus]?.[1])).length
  return Math.round((fixed / ALL_LOCI.length) * 100)
}

export function developmentFor(flower, env) {
  const genome = flower.genome
  const dormancy = clamp(Math.round(average(genome.Q)), 0, 3)
  const germination = clamp(Math.round(average(genome.G)), 1, 3)
  const moistureDelay = env.moisture < 28 ? 1 : 0
  const vegetative = clamp(Math.round(average(genome.T)) + moistureDelay, 3, 7)
  const flowering = clamp(Math.round(average(genome.P)) + ((env.light < 28 || env.moisture < 24) ? 1 : 0), 1, 6)
  const decay = clamp(Math.round(average(genome.D)), 2, 6)
  const longevity = clamp(Math.round(average(genome.L)), 2, 6)
  const reproductiveStart = dormancy + germination + vegetative + flowering
  const reproductiveAge = Math.max(0, flower.age - reproductiveStart)
  const disappearanceAge = reproductiveStart + 5 + decay + 2 + longevity
  let phase = 'dormant'
  let infloStage = 'none'
  if (flower.age >= dormancy && flower.age < dormancy + germination) phase = 'germination'
  else if (flower.age >= dormancy + germination && flower.age < dormancy + germination + vegetative) phase = 'vegetative'
  else if (flower.age >= dormancy + germination + vegetative && flower.age < reproductiveStart) phase = 'waiting'
  else if (flower.age >= reproductiveStart) {
    phase = 'reproductive'
    if (reproductiveAge === 0) infloStage = 'initiated'
    else if (reproductiveAge === 1) infloStage = 'developing'
    else if (reproductiveAge === 2) infloStage = 'early-bud'
    else if (reproductiveAge === 3) infloStage = 'late-bud'
    else if (reproductiveAge <= 3 + decay) infloStage = 'bloom'
    else infloStage = 'fading'
  }
  const ageAfterGermination = Math.max(0, flower.age - dormancy - germination)
  const growthIteration = ['dormant', 'germination'].includes(phase) ? 0 : clamp(Math.min(ageAfterGermination + 1, vegetative), 1, 4)
  return {
    phase, infloStage, dormancyCycles: dormancy, germinationCycles: germination, vegetativeCycles: vegetative,
    waitingCycles: flowering, floweringDecay: decay, growthIteration, reproductiveAge, disappearanceAge,
    remainingCycles: Math.max(0, disappearanceAge - flower.age),
  }
}

export function phenotypeFor(flower, env, context = {}) {
  const development = developmentFor(flower, env)
  const genome = flower.genome
  const form = expressedForm(genome.F)
  const color = expressedColor(genome.C)
  const inflorescence = expressedChoice(genome.I, 'inflorescence')
  const placement = expressedChoice(genome.X, 'placement')
  const baseHeight = average(genome.H)
  const shadeResponse = average(genome.R)
  const moistureResponse = average(genome.W)
  const baseBranching = average(genome.B)
  const angle = average(genome.A)
  const developmentalNoise = average(genome.N)
  const shadeDeficit = Math.max(0, 60 - env.light) / 50
  const moistureDelta = (env.moisture - 55) / 45
  const crowding = context.neighbors || 0
  const fullHeight = baseHeight * (1 + (shadeResponse / 100) * shadeDeficit) * (1 + (moistureResponse / 100) * moistureDelta * 0.12) * (1 - Math.min(0.15, crowding * 0.028))
  const branching = clamp(Math.round(baseBranching * (1 + (moistureResponse / 100) * moistureDelta * 0.55) - crowding * 2), 5, 95)
  const effectiveLight = clamp(Math.round(env.light - crowding * 2 + (fullHeight - baseHeight) * 0.18), 0, 100)
  const moistureSuitability = clamp(Math.round(100 - Math.abs(env.moisture - 58) * 1.5), 0, 100)
  const inflorescenceCount = inflorescence === 'solitary' ? 1 : clamp(1 + (effectiveLight >= 50 ? 1 : 0) + (env.moisture >= 58 ? 1 : 0) - ((effectiveLight < 28 || env.moisture < 26) ? 1 : 0), 1, 3)
  const bias = (effectiveLight >= 70 ? 1 : 0) + (env.moisture >= 68 ? 1 : 0) - ((effectiveLight < 34 || env.moisture < 32) ? 1 : 0)
  const flowerCounts = {
    solitary: 1, 'simple dichasium': clamp(3 + bias, 2, 3), spike: clamp(6 + bias * 2, 3, 9),
    raceme: clamp(4 + bias, 3, 6), 'racemose corymb': clamp(4 + bias, 3, 6), anthela: clamp(3 + bias, 2, 5),
    'umbelliform cyme': clamp(6 + bias, 4, 9),
  }
  const flowersPerInflorescence = flowerCounts[inflorescence] || 1
  const fertilityBase = average(genome.S)
  const fertility = clamp(Math.round(fertilityBase * (0.65 + 0.35 * moistureSuitability / 100) * (0.65 + 0.35 * effectiveLight / 100) - (flower.inbreeding || 0) * 0.35), 0, 100)
  const seedSet = development.infloStage === 'bloom' ? Math.max(0, Math.round((fertility / 100) * inflorescenceCount * flowersPerInflorescence * 0.45)) : 0
  const growthFraction = development.growthIteration ? development.growthIteration / 4 : 0
  const height = development.growthIteration ? Math.round(fullHeight * (0.25 + growthFraction * 0.75)) : 0
  return {
    ...development, form, color, inflorescence, placement, height, fullHeight: Math.round(fullHeight), branching,
    angle: Math.round(angle), shadeResponse: Math.round(shadeResponse), moistureResponse: Math.round(moistureResponse),
    developmentalNoise: Math.round(developmentalNoise), effectiveLight, moistureSuitability,
    inflorescenceCount, flowersPerInflorescence, fertility, seedSet, viability: Math.round(average(genome.V)),
    homozygosity: homozygosity(genome),
  }
}

function branchPattern(phenotype, generation) {
  const cutoff = Math.max(0, phenotype.growthIteration - 2)
  if (generation >= cutoff || phenotype.branching < 35) return ''
  if (phenotype.branching < 65) return generation % 2 === 0 ? '[+FG]' : '[-FG]'
  return phenotype.branching < 82 ? '[+FG][-FG]' : '[+FFG][-FFG]'
}

function structureSentence(phenotype) {
  let sentence = 'A'
  for (let generation = 0; generation < phenotype.growthIteration; generation += 1) {
    const final = generation === phenotype.growthIteration - 1
    sentence = sentence.replace('A', final ? 'F' : `F${branchPattern(phenotype, generation)}A`)
  }
  return sentence
}

function structureGeometry(flower, phenotype) {
  if (!phenotype.growthIteration) return { segments: [], leaves: [], growthNodes: [], terminals: [], mainTip: null }
  const sentence = structureSentence(phenotype)
  const segments = []
  const leaves = []
  const growthNodes = []
  const stack = []
  let x = 0
  let y = 0
  let angle = -90
  let depth = 0
  let mainTip = null
  const mainHeight = clamp(phenotype.height * 1.5, 66, 150)
  const step = clamp(mainHeight / Math.max(4, phenotype.growthIteration * 3.2), 16, 29)
  const angleStep = clamp(phenotype.angle, 26, 52)
  for (let index = 0; index < sentence.length; index += 1) {
    const token = sentence[index]
    if (token === 'F') {
      const jitter = ((seededValue(flower.individualKey || flower.seed, `angle-${index}`, 100) / 99) - 0.5) * phenotype.developmentalNoise * 0.45
      const nextAngle = angle + jitter
      const length = (depth ? step * 0.88 : step) * (1 + (((seededValue(flower.individualKey || flower.seed, `step-${index}`, 100) / 99) - 0.5) * phenotype.developmentalNoise / 100 * 0.25))
      const radians = nextAngle * Math.PI / 180
      const nx = x + Math.cos(radians) * length
      const ny = y + Math.sin(radians) * length
      segments.push({ x1: x, y1: y, x2: nx, y2: ny, angle: nextAngle, depth })
      x = nx; y = ny; angle = nextAngle
      if (depth === 0) mainTip = { x, y, angle, depth }
    } else if (token === '+') angle += angleStep
    else if (token === '-') angle -= angleStep
    else if (token === '[') { stack.push({ x, y, angle, depth }); depth += 1 }
    else if (token === ']') { const previous = stack.pop(); if (previous) ({ x, y, angle, depth } = previous) }
    else if (token === 'A' || token === 'G') growthNodes.push({ x, y, angle })
  }
  segments.forEach((segment, index) => {
    if (index > 0 && index % 4 === 0 && segment.depth === 0 && phenotype.growthIteration >= 3) {
      const direction = index % 2 ? -1 : 1
      leaves.push({ x1: segment.x2, y1: segment.y2, x2: segment.x2 + direction * 10, y2: segment.y2 - 4 })
    }
  })
  const starts = new Set(segments.map((segment) => `${segment.x1.toFixed(2)}|${segment.y1.toFixed(2)}`))
  const terminals = segments.filter((segment) => !starts.has(`${segment.x2.toFixed(2)}|${segment.y2.toFixed(2)}`)).map((segment) => ({ x: segment.x2, y: segment.y2, angle: segment.angle, depth: segment.depth }))
  return { segments, leaves, growthNodes, terminals, mainTip: mainTip || terminals[0] || null }
}

function inflorescenceAt(host, phenotype, progress = 1) {
  const segments = []
  const sites = []
  const addSegment = (x1, y1, x2, y2, angle = -90) => segments.push({ x1, y1, x2, y2, angle })
  const addSite = (x, y, angle = -90) => sites.push({ x, y, angle })
  const hx = host.x
  const hy = host.y
  const total = phenotype.flowersPerInflorescence
  if (phenotype.inflorescence === 'solitary') { addSite(hx, hy, host.angle); return { segments, sites } }
  if (phenotype.inflorescence === 'simple dichasium') {
    const rise = 20 * progress; addSegment(hx, hy, hx, hy - rise); const top = hy - rise; const spread = 26 * progress
    addSegment(hx, top, hx - spread, top - 18 * progress, -140); addSegment(hx, top, hx + spread, top - 18 * progress, -40)
    addSite(hx, top - 4); addSite(hx - spread, top - 22 * progress, -140); addSite(hx + spread, top - 22 * progress, -40)
    return { segments, sites: sites.slice(0, Math.min(3, total)) }
  }
  if (phenotype.inflorescence === 'spike') {
    const axis = (50 + total * 7) * progress; addSegment(hx, hy, hx, hy - axis)
    for (let index = 0; index < total; index += 1) { const yy = hy - axis * ((index + 1) / (total + 1)); const direction = index % 2 ? 1 : -1; const length = (12 + index % 3 * 2) * progress; addSegment(hx, yy, hx + direction * length, yy - 4 * progress); addSite(hx + direction * length, yy - 4 * progress) }
    return { segments, sites }
  }
  if (phenotype.inflorescence === 'raceme') {
    const axis = (44 + total * 5) * progress; addSegment(hx, hy, hx, hy - axis)
    for (let index = 0; index < total; index += 1) { const yy = hy - axis * (0.18 + index * (0.68 / Math.max(1, total - 1))); const direction = index % 2 ? 1 : -1; const length = (18 + index * 2) * progress; addSegment(hx, yy, hx + direction * length, yy - 8 * progress); addSite(hx + direction * length, yy - 8 * progress) }
    return { segments, sites: sites.slice(0, total) }
  }
  if (phenotype.inflorescence === 'racemose corymb') {
    const axis = 24 * progress; addSegment(hx, hy, hx, hy - axis); const crownY = hy - (38 + total * 2) * progress
    for (let index = 0; index < total; index += 1) { const fraction = total === 1 ? 0 : index / (total - 1) - 0.5; const xOffset = fraction * 92 * progress; const shoulderY = hy - 10 - Math.abs(fraction) * 13; const lift = 11 * progress; addSegment(hx, shoulderY, hx + xOffset, crownY); addSegment(hx + xOffset, crownY, hx + xOffset, crownY - lift); addSite(hx + xOffset, crownY - lift - 2) }
    return { segments, sites }
  }
  if (phenotype.inflorescence === 'umbelliform cyme') {
    const stem = 18 * progress; addSegment(hx, hy, hx, hy - stem); const hubY = hy - stem; const spread = 52 * progress
    for (let index = 0; index < total; index += 1) { const fraction = total === 1 ? 0.5 : index / (total - 1); const angle = (-160 + fraction * 140) * Math.PI / 180; const length = spread - Math.abs(0.5 - fraction) * 8; const bx = hx + Math.cos(angle) * length; const by = hubY + Math.sin(angle) * length; addSegment(hx, hubY, bx, by, angle * 180 / Math.PI); addSite(bx, by - 3, angle * 180 / Math.PI) }
    return { segments, sites }
  }
  if (phenotype.inflorescence === 'anthela') {
    const branches = [{ dx: -36, dy: -52 }, { dx: 28, dy: -62 }, { dx: -14, dy: -70 }, { dx: 42, dy: -46 }, { dx: -48, dy: -40 }]
    addSegment(hx, hy, hx, hy - 30 * progress)
    for (let index = 0; index < Math.min(total, branches.length); index += 1) { const branch = branches[index]; const bx = hx + branch.dx * progress; const by = hy + branch.dy * progress; addSegment(hx, hy - 8 * progress, bx, by); addSite(bx, by - 3) }
    return { segments, sites }
  }
  const hubY = hy - 18 * progress; addSegment(hx, hy, hx, hubY)
  for (let index = 0; index < total; index += 1) { const fraction = total === 1 ? 0.5 : index / (total - 1); const xOffset = (-36 + fraction * 72) * progress; const by = hubY - (22 + Math.abs(fraction - 0.5) * 8) * progress; addSegment(hx, hubY, hx + xOffset, by); addSite(hx + xOffset, by - 2) }
  return { segments, sites }
}

function preferredHosts(phenotype, structure, single = false) {
  if (!structure.terminals.length) return []
  const main = structure.mainTip || structure.terminals.reduce((current, terminal) => terminal.y < current.y ? terminal : current, structure.terminals[0])
  if (single || phenotype.inflorescence === 'solitary') return [main]
  let lateral = structure.terminals.filter((terminal) => Math.hypot(terminal.x - main.x, terminal.y - main.y) > 0.1).sort((left, right) => left.y - right.y || Math.abs(left.x) - Math.abs(right.x))
  lateral = lateral.filter((terminal) => terminal.y <= main.y + 38)
  if (phenotype.placement === 'terminal') return [main]
  if (phenotype.placement === 'upper-lateral') return lateral.slice(0, phenotype.inflorescenceCount)
  return [main, ...lateral].slice(0, phenotype.inflorescenceCount)
}

export function plantGeometry(flower, phenotype, { mature = false, singleInflorescence = false } = {}) {
  const displayed = mature ? { ...phenotype, growthIteration: 4, phase: 'reproductive', infloStage: 'bloom', height: phenotype.fullHeight } : phenotype
  const structure = structureGeometry(flower, displayed)
  const hosts = displayed.phase === 'reproductive' ? preferredHosts(displayed, structure, singleInflorescence) : []
  const progress = displayed.infloStage === 'initiated' ? 0.35 : displayed.infloStage === 'developing' ? 0.68 : 1
  const infloSegments = []
  const sites = []
  hosts.forEach((host) => { const geometry = inflorescenceAt(host, displayed, progress); infloSegments.push(...geometry.segments); sites.push(...geometry.sites) })
  let siteGlyph = '+'
  let siteKind = 'growth'
  let siteColor = '#111'
  if (displayed.infloStage === 'early-bud') { siteGlyph = displayed.form; siteKind = 'early-bud'; siteColor = '#777' }
  else if (displayed.infloStage === 'late-bud') { siteGlyph = displayed.form; siteKind = 'late-bud'; siteColor = '#777' }
  else if (displayed.infloStage === 'bloom') { siteGlyph = displayed.form; siteKind = 'bloom'; siteColor = COLOR_HEX[displayed.color] || '#777' }
  else if (displayed.infloStage === 'fading') { siteGlyph = displayed.form; siteKind = 'fading'; siteColor = '#8c8377' }
  return { ...structure, infloSegments, sites, siteGlyph, siteKind, siteColor }
}

export function makeGamete(flower, key, label) {
  const gamete = {}
  const sourceHomolog = {}
  const crossovers = []
  CHROMOSOMES.forEach((chromosome, chromosomeIndex) => {
    let homolog = seededValue(key, `${label}-${chromosomeIndex}-start`, 2)
    const crosses = chromosome.loci.length > 1 && seededValue(key, `${label}-${chromosomeIndex}-roll`, 100) < 42
    const cut = crosses ? 1 + seededValue(key, `${label}-${chromosomeIndex}-cut`, chromosome.loci.length - 1) : chromosome.loci.length
    chromosome.loci.forEach((locus, locusIndex) => {
      if (locusIndex === cut) homolog = 1 - homolog
      gamete[locus] = flower.genome[locus][homolog]
      sourceHomolog[locus] = homolog
    })
    if (crosses) crossovers.push({ chromosome: chromosome.name, after: chromosome.loci[cut - 1], before: chromosome.loci[cut] })
  })
  return { gamete, sourceHomolog, crossovers }
}

export function linkedCross(a, b, key) {
  const left = makeGamete(a, key, 'A')
  const right = makeGamete(b, key, 'B')
  const genome = {}
  const provenance = {}
  ALL_LOCI.forEach((locus) => {
    genome[locus] = [left.gamete[locus], right.gamete[locus]]
    provenance[locus] = [
      { parent: 'A', parentSeed: a.seed, parentHomolog: left.sourceHomolog[locus] },
      { parent: 'B', parentSeed: b.seed, parentHomolog: right.sourceHomolog[locus] },
    ]
  })
  return { genome, provenance, crossovers: { A: left.crossovers, B: right.crossovers } }
}

export function mutateGenome(genome, key) {
  if (seededValue(key, 'mutation-roll', 1000) >= 22) return { genome, mutation: null }
  const locus = ALL_LOCI[seededValue(key, 'mutation-locus', ALL_LOCI.length)]
  const allele = seededValue(key, 'mutation-allele', 2)
  const copy = clone(genome)
  if (locus === 'F') copy.F[allele] = choose(key, 'mutation-form', [...COMMON_FORMS, ...RARE_FORMS, ...MOST_RARE_FORMS])
  else if (locus === 'C') copy.C[allele] = choose(key, 'mutation-color', [...COMMON_COLORS, ...RARE_COLORS])
  else if (locus === 'I') copy.I[allele] = choose(key, 'mutation-inflo', INFLORESCENCES)
  else if (locus === 'X') copy.X[allele] = choose(key, 'mutation-placement', INFLO_PLACEMENTS)
  else {
    const meta = LOCUS_META.find((item) => item.key === locus)
    if (meta?.type === 'number') {
      const magnitude = ['H', 'R', 'W', 'B', 'A', 'V', 'N', 'S'].includes(locus) ? 3 : 1
      copy[locus][allele] = clamp(Number(copy[locus][allele]) + (seededValue(key, 'mutation-direction', 2) ? magnitude : -magnitude), meta.min, meta.max)
    }
  }
  return { genome: copy, mutation: { locus, allele } }
}

export function sourceForLocus(flower, locus, allele) {
  return flower.inheritance?.provenance?.[locus]?.[allele] || null
}

export function crossoverAfter(flower, parent, chromosome, locus) {
  return Boolean(flower.inheritance?.crossovers?.[parent]?.some((item) => item.chromosome === chromosome && item.after === locus))
}

export function makeID(prefix = 'flower') {
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2)}`
}
