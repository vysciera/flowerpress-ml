export const HOUSE_WIDTH = 1100
export const HOUSE_HEIGHT = 680
export const HOUSE_CENTER = { x: HOUSE_WIDTH / 2, y: HOUSE_HEIGHT / 2 }
export const ARTIFACT_GLYPHS = ['ꕤ', 'ꕥ', '𖧷', '𖤓', '✴︎']
export const SATELLITE_GLYPHS = ['𖦹', '☐', '☺', '☾', '⊹']
export const ORBIT_PRESETS = {
  circular: { eccentricity: 0, orientation: 0, period_seconds: 84, path_visibility: 'trail-only' },
  'wide ellipse': { eccentricity: 0.38, orientation: 20, period_seconds: 96, path_visibility: 'trail-only' },
  'vertical ellipse': { eccentricity: 0.4, orientation: 90, period_seconds: 108, path_visibility: 'trail-only' },
  'slow outer orbit': { distance: 520, eccentricity: 0.24, period_seconds: 144 },
  'tight inner orbit': { distance: 280, eccentricity: 0.14, period_seconds: 68 },
  'counter-rotating': { direction: -1, period_seconds: 88 },
  'resonant satellite': { distance: 54, eccentricity: 0.16, period_seconds: 18, trail_length: 9 },
}

export function cloneHouseValue(value) {
  return JSON.parse(JSON.stringify(value))
}

export function hashHouseValue(value) {
  let out = 2166136261
  for (const char of String(value || '')) {
    out ^= char.codePointAt(0)
    out = Math.imul(out, 16777619)
  }
  return Math.abs(out >>> 0)
}

export function clampHouseValue(value, minimum, maximum) {
  return Math.max(minimum, Math.min(maximum, value))
}

export function defaultOrbitGlobals() {
  return {
    initialized: true,
    trail_enabled: true,
    trail_length: 18,
    trail_opacity: 22,
    satellite_trail_length: 8,
    depth_enabled: true,
    depth_occlusion: true,
    reduced_motion: false,
    paused: false,
    motion_scale: 1,
    default_satellite_depth: 0.25,
    artifact_distance: 420,
    artifact_eccentricity: 0.28,
    artifact_orientation: 0,
    artifact_period_seconds: 96,
    artifact_direction: 1,
    satellite_distance: 54,
    satellite_eccentricity: 0.16,
    satellite_orientation: 0,
    satellite_period_seconds: 18,
    satellite_direction: -1,
  }
}

export function defaultOrbitForm(satellite = false) {
  return {
    node_id: '',
    mode: 'single',
    companion_id: '',
    distance: satellite ? 54 : 420,
    eccentricity: satellite ? 0.16 : 0.28,
    orientation: 0,
    period_seconds: satellite ? 18 : 96,
    phase: 0,
    direction: satellite ? -1 : 1,
    path_visibility: 'trail-only',
    trail_enabled: true,
    trail_length: satellite ? 8 : 18,
    trail_opacity: 22,
    depth_enabled: true,
    depth_strength: 1,
    satellite_depth_influence: 0.25,
    binary_distance_a: 42,
    binary_distance_b: 42,
    binary_period_seconds: 24,
    inner_eccentricity: 0.28,
    binary_name: '',
    barycenter_x: 0,
    barycenter_y: 0,
  }
}

export function defaultBinaryForm() {
  return {
    ...defaultOrbitForm(false),
    key: '',
    mode: 'binary',
    artifact_a_id: '',
    artifact_b_id: '',
    binary_name: '',
  }
}

export function normalizeOrbitGlobals(input = {}) {
  const defaults = defaultOrbitGlobals()
  return {
    ...defaults,
    ...input,
    initialized: true,
    trail_length: clampHouseValue(Number(input.trail_length ?? defaults.trail_length), 0, 100),
    satellite_trail_length: clampHouseValue(Number(input.satellite_trail_length ?? defaults.satellite_trail_length), 0, 100),
    trail_opacity: clampHouseValue(Number(input.trail_opacity ?? defaults.trail_opacity), 0, 100),
    motion_scale: clampHouseValue(Number(input.motion_scale ?? defaults.motion_scale), 0.1, 4),
    default_satellite_depth: clampHouseValue(Number(input.default_satellite_depth ?? defaults.default_satellite_depth), 0, 1),
    artifact_distance: clampHouseValue(Number(input.artifact_distance ?? defaults.artifact_distance), 150, 620),
    artifact_eccentricity: clampHouseValue(Number(input.artifact_eccentricity ?? defaults.artifact_eccentricity), 0, 0.85),
    artifact_orientation: clampHouseValue(Number(input.artifact_orientation ?? defaults.artifact_orientation), -180, 180),
    artifact_period_seconds: clampHouseValue(Number(input.artifact_period_seconds ?? defaults.artifact_period_seconds), 24, 240),
    artifact_direction: Number(input.artifact_direction) === -1 ? -1 : 1,
    satellite_distance: clampHouseValue(Number(input.satellite_distance ?? defaults.satellite_distance), 18, 180),
    satellite_eccentricity: clampHouseValue(Number(input.satellite_eccentricity ?? defaults.satellite_eccentricity), 0, 0.85),
    satellite_orientation: clampHouseValue(Number(input.satellite_orientation ?? defaults.satellite_orientation), -180, 180),
    satellite_period_seconds: clampHouseValue(Number(input.satellite_period_seconds ?? defaults.satellite_period_seconds), 4, 120),
    satellite_direction: Number(input.satellite_direction) === 1 ? 1 : -1,
  }
}

export function isHouseOrbitingNode(node) {
  return Boolean(node && (node.kind === 'artifact' || node.host_id))
}

export function defaultOrbitSettingFor(node, globalsInput) {
  const globals = normalizeOrbitGlobals(globalsInput)
  const satellite = Boolean(node?.host_id)
  return {
    ...defaultOrbitForm(satellite),
    node_id: node?.id || '',
    distance: satellite ? globals.satellite_distance : globals.artifact_distance,
    eccentricity: satellite ? globals.satellite_eccentricity : globals.artifact_eccentricity,
    orientation: satellite ? globals.satellite_orientation : globals.artifact_orientation,
    period_seconds: satellite ? globals.satellite_period_seconds : globals.artifact_period_seconds,
    phase: (hashHouseValue(node?.id) % 1000) / 1000,
    direction: satellite ? globals.satellite_direction : globals.artifact_direction,
    path_visibility: 'trail-only',
    trail_enabled: globals.trail_enabled,
    trail_length: satellite ? globals.satellite_trail_length : globals.trail_length,
    trail_opacity: globals.trail_opacity,
    depth_enabled: globals.depth_enabled,
    satellite_depth_influence: globals.default_satellite_depth,
  }
}

export function normalizeOrbitSetting(raw, node, globalsInput) {
  const base = defaultOrbitSettingFor(node, globalsInput)
  const merged = { ...base, ...(raw || {}), node_id: node?.id || raw?.node_id || '' }
  const satellite = Boolean(node?.host_id)
  merged.mode = merged.mode === 'binary' ? 'binary' : 'single'
  merged.direction = Number(merged.direction) === -1 ? -1 : 1
  merged.path_visibility = ['hidden', 'selected-only', 'always-visible', 'trail-only'].includes(merged.path_visibility) ? merged.path_visibility : 'trail-only'
  merged.distance = clampHouseValue(Number(merged.distance), satellite ? 18 : 150, satellite ? 180 : 620)
  merged.eccentricity = clampHouseValue(Number(merged.eccentricity), 0, 0.85)
  merged.orientation = clampHouseValue(Number(merged.orientation), -180, 180)
  merged.period_seconds = clampHouseValue(Number(merged.period_seconds), satellite ? 4 : 24, satellite ? 120 : 240)
  merged.phase = clampHouseValue(Number(merged.phase), 0, 1)
  merged.trail_length = clampHouseValue(Number(merged.trail_length), 0, 100)
  merged.trail_opacity = clampHouseValue(Number(merged.trail_opacity), 0, 100)
  merged.depth_strength = clampHouseValue(Number(merged.depth_strength), 0, 1)
  merged.satellite_depth_influence = clampHouseValue(Number(merged.satellite_depth_influence), 0, 1)
  merged.binary_distance_a = clampHouseValue(Number(merged.binary_distance_a || 42), 8, 250)
  merged.binary_distance_b = clampHouseValue(Number(merged.binary_distance_b || 42), 8, 250)
  merged.binary_period_seconds = clampHouseValue(Number(merged.binary_period_seconds || 24), 4, 120)
  merged.inner_eccentricity = clampHouseValue(Number(merged.inner_eccentricity ?? 0.28), 0, 0.85)
  merged.companion_id = String(merged.companion_id || '')
  merged.binary_name = String(merged.binary_name || '').trim().slice(0, 160)
  merged.barycenter_x = clampHouseValue(Number(merged.barycenter_x || 0), -240, 240)
  merged.barycenter_y = clampHouseValue(Number(merged.barycenter_y || 0), -240, 240)
  return merged
}

function radiusFor(node) {
  if (node.kind === 'flowerpress') return 29
  if (node.kind === 'article' || node.kind === 'document' || node.kind === 'collection' || node.kind === 'application') return 13
  if (node.kind === 'exhibition') return 14
  if (node.kind === 'artifact') return 22
  if (node.host_id) return 11
  if (node.kind === 'group') return 10
  return 7
}

export function layoutHouseTopology(inputNodes, inputEdges) {
  const main = inputNodes.filter((node) => node.kind !== 'artifact' && !node.host_id)
  const map = new Map(main.map((node) => [node.id, node]))
  const adjacency = new Map(main.map((node) => [node.id, []]))
  for (const edge of inputEdges.filter((item) => item.visible !== false)) {
    if (!map.has(edge.source) || !map.has(edge.target)) continue
    adjacency.get(edge.source).push(edge.target)
    adjacency.get(edge.target).push(edge.source)
  }
  const levels = new Map([['flowerpress', 0]])
  const queue = ['flowerpress']
  while (queue.length) {
    const current = queue.shift()
    for (const target of adjacency.get(current) || []) {
      if (levels.has(target)) continue
      levels.set(target, levels.get(current) + 1)
      queue.push(target)
    }
  }
  const byLevel = new Map()
  for (const node of main) {
    const level = node.id === 'flowerpress' ? 0 : (levels.get(node.id) || 3)
    if (!byLevel.has(level)) byLevel.set(level, [])
    byLevel.get(level).push(node)
  }
  const positions = new Map([['flowerpress', { x: HOUSE_CENTER.x, y: HOUSE_CENTER.y }]])
  for (const [level, group] of [...byLevel.entries()].sort((a, b) => a[0] - b[0])) {
    if (!level) continue
    group.sort((a, b) => hashHouseValue(a.id) - hashHouseValue(b.id))
    const rx = Math.min(390, 135 + level * 96)
    const ry = Math.min(245, 86 + level * 58)
    group.forEach((node, index) => {
      const phase = (hashHouseValue(node.id) % 1000) / 1000 * Math.PI * 2
      const angle = (index / Math.max(1, group.length)) * Math.PI * 2 + phase * .22
      positions.set(node.id, { x: HOUSE_CENTER.x + Math.cos(angle) * rx, y: HOUSE_CENTER.y + Math.sin(angle) * ry })
    })
  }
  for (let pass = 0; pass < 180; pass += 1) {
    for (let i = 0; i < main.length; i += 1) {
      const a = main[i]
      if (a.id === 'flowerpress') continue
      const pa = positions.get(a.id)
      for (let j = i + 1; j < main.length; j += 1) {
        const b = main[j]
        const pb = positions.get(b.id)
        let dx = pb.x - pa.x
        let dy = pb.y - pa.y
        let distance = Math.hypot(dx, dy)
        const minimum = radiusFor(a) + radiusFor(b) + 31
        if (distance >= minimum) continue
        if (!distance) { dx = 1; dy = .5; distance = Math.hypot(dx, dy) }
        const push = (minimum - distance) * .28
        const ux = dx / distance
        const uy = dy / distance
        if (b.id !== 'flowerpress') { pb.x += ux * push; pb.y += uy * push }
        pa.x -= ux * push
        pa.y -= uy * push
      }
      pa.x = Math.max(70, Math.min(HOUSE_WIDTH - 70, pa.x))
      pa.y = Math.max(65, Math.min(HOUSE_HEIGHT - 65, pa.y))
    }
  }
  return inputNodes.map((node) => ({ ...node, base: positions.get(node.id) || { x: HOUSE_CENTER.x, y: HOUSE_CENTER.y } }))
}

export function createHouseOrbitModel(nodes, orbitSettings, globalsInput) {
  const globals = normalizeOrbitGlobals(globalsInput)
  const nodeMap = new Map(nodes.map((node) => [node.id, node]))
  const artifactNodes = nodes.filter((node) => node.kind === 'artifact')
  const satelliteNodes = nodes.filter((node) => node.host_id)
  const explicitMap = new Map((orbitSettings || []).map((setting) => [setting.node_id, setting]))
  const orbitMap = new Map()
  for (const node of nodes) {
    if (!isHouseOrbitingNode(node)) continue
    orbitMap.set(node.id, normalizeOrbitSetting(explicitMap.get(node.id), node, globals))
  }
  const binarySystems = []
  const seen = new Set()
  for (const artifact of artifactNodes) {
    const setting = orbitMap.get(artifact.id)
    if (!setting || setting.mode !== 'binary' || !setting.companion_id) continue
    const companion = nodeMap.get(setting.companion_id)
    const companionSetting = companion ? orbitMap.get(companion.id) : null
    if (!companion || companion.kind !== 'artifact' || !companionSetting || companionSetting.mode !== 'binary' || companionSetting.companion_id !== artifact.id) continue
    const memberIDs = [artifact.id, companion.id].sort()
    const key = memberIDs.join('|')
    if (seen.has(key)) continue
    seen.add(key)
    const leader = orbitMap.get(memberIDs[0]) || setting
    const memberA = nodeMap.get(memberIDs[0])
    const memberB = nodeMap.get(memberIDs[1])
    binarySystems.push({
      key,
      id: `binary:${key}`,
      memberIDs,
      memberA,
      memberB,
      label: leader.binary_name || `${memberA?.label || 'artifact A'} + ${memberB?.label || 'artifact B'}`,
      config: leader,
    })
  }
  const binaryMembership = new Map()
  for (const system of binarySystems) {
    for (const id of system.memberIDs) binaryMembership.set(id, system)
  }
  return {
    globals,
    nodeMap,
    artifactNodes,
    satelliteNodes,
    orbitMap,
    binarySystems,
    binaryMembership,
    singleArtifactNodes: artifactNodes.filter((node) => !binaryMembership.has(node.id)),
  }
}

export function ellipseHousePoint(center, distance, eccentricity, orientationDeg, theta, direction = 1) {
  const rx = distance
  const ry = distance * (1 - eccentricity)
  const localX = Math.cos(theta) * rx
  const localY = Math.sin(theta) * ry
  const orientation = (orientationDeg * Math.PI) / 180
  return {
    x: center.x + localX * Math.cos(orientation) - localY * Math.sin(orientation),
    y: center.y + localX * Math.sin(orientation) + localY * Math.cos(orientation),
    z: Math.sin(theta) * direction,
  }
}

export function buildHouseOrbitFrame(nodes, model, timeValue) {
  const points = new Map()
  const binaryPoints = new Map()
  const { globals, artifactNodes, satelliteNodes, orbitMap, binarySystems, binaryMembership } = model
  for (const node of nodes) {
    if (isHouseOrbitingNode(node)) continue
    const base = node.base || HOUSE_CENTER
    if (node.kind === 'flowerpress') {
      points.set(node.id, { x: base.x, y: base.y, z: 0, center: base })
    } else {
      const phase = (hashHouseValue(node.id) % 628) / 100
      points.set(node.id, {
        x: base.x + Math.sin(timeValue * .00028 + phase) * 3.5,
        y: base.y + Math.cos(timeValue * .00023 + phase * 1.3) * 2.7,
        z: 0,
        center: base,
      })
    }
  }
  const processed = new Set()
  for (const system of binarySystems) {
    const config = system.config
    const outerCenter = {
      x: HOUSE_CENTER.x + config.barycenter_x,
      y: HOUSE_CENTER.y + config.barycenter_y,
    }
    const theta = Math.PI * 2 * (config.phase + (timeValue / 1000) / config.period_seconds * config.direction)
    const barycenter = ellipseHousePoint(outerCenter, config.distance, config.eccentricity, config.orientation, theta, config.direction)
    const baryZ = globals.depth_occlusion && config.depth_enabled ? barycenter.z * config.depth_strength : 1
    const binaryTheta = Math.PI * 2 * (config.phase + (timeValue / 1000) / config.binary_period_seconds * config.direction)
    const firstID = system.memberIDs[0]
    const secondID = system.memberIDs[1]
    const firstLocal = ellipseHousePoint(barycenter, config.binary_distance_a, config.inner_eccentricity, config.orientation, binaryTheta + Math.PI, config.direction)
    const secondLocal = ellipseHousePoint(barycenter, config.binary_distance_b, config.inner_eccentricity, config.orientation, binaryTheta, config.direction)
    points.set(firstID, {
      x: firstLocal.x,
      y: firstLocal.y,
      z: globals.depth_occlusion && config.depth_enabled ? baryZ + firstLocal.z * .35 : 1,
      center: barycenter,
      systemCenter: barycenter,
      binaryKey: system.key,
    })
    points.set(secondID, {
      x: secondLocal.x,
      y: secondLocal.y,
      z: globals.depth_occlusion && config.depth_enabled ? baryZ + secondLocal.z * .35 : 1,
      center: barycenter,
      systemCenter: barycenter,
      binaryKey: system.key,
    })
    binaryPoints.set(system.key, { x: barycenter.x, y: barycenter.y, z: baryZ, center: outerCenter })
    processed.add(firstID)
    processed.add(secondID)
  }
  for (const artifact of artifactNodes) {
    if (processed.has(artifact.id)) continue
    const config = orbitMap.get(artifact.id) || defaultOrbitSettingFor(artifact, globals)
    const center = {
      x: HOUSE_CENTER.x + config.barycenter_x,
      y: HOUSE_CENTER.y + config.barycenter_y,
    }
    const theta = Math.PI * 2 * (config.phase + (timeValue / 1000) / config.period_seconds * config.direction)
    const point = ellipseHousePoint(center, config.distance, config.eccentricity, config.orientation, theta, config.direction)
    points.set(artifact.id, {
      ...point,
      z: globals.depth_occlusion && config.depth_enabled ? point.z * config.depth_strength : 1,
      center,
      systemCenter: center,
    })
  }
  for (const satellite of satelliteNodes) {
    const config = orbitMap.get(satellite.id) || defaultOrbitSettingFor(satellite, globals)
    const hostSystem = binaryMembership.get(satellite.host_id)
    const hostPoint = hostSystem ? binaryPoints.get(hostSystem.key) : points.get(satellite.host_id)
    const baseCenter = hostPoint || HOUSE_CENTER
    const center = {
      x: baseCenter.x + config.barycenter_x,
      y: baseCenter.y + config.barycenter_y,
      z: baseCenter.z || 0,
    }
    const theta = Math.PI * 2 * (config.phase + (timeValue / 1000) / config.period_seconds * config.direction)
    const point = ellipseHousePoint(center, config.distance, config.eccentricity, config.orientation, theta, config.direction)
    const localZ = Math.sin(theta) * config.satellite_depth_influence
    points.set(satellite.id, {
      ...point,
      z: globals.depth_occlusion && config.depth_enabled ? center.z + localZ : 1,
      center,
      systemCenter: center,
      binaryKey: hostSystem?.key || '',
    })
  }
  return { points, binaryPoints }
}
