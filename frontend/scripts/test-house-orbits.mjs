import assert from 'node:assert/strict'
import {
  buildHouseOrbitFrame,
  createHouseOrbitModel,
  defaultOrbitGlobals,
  normalizeOrbitSetting,
} from '../src/lib/house-orbits.js'

const globals = defaultOrbitGlobals()
assert.equal('path_visibility' in globals, false)

const nodes = [
  { id: 'flowerpress', kind: 'flowerpress', label: 'flowerpress', base: { x: 550, y: 340 } },
  { id: 'project:1', kind: 'artifact', label: 'one' },
  { id: 'project:2', kind: 'artifact', label: 'two' },
  { id: 'project:3', kind: 'artifact', label: 'three' },
  { id: 'asset:1:a', kind: 'media', label: 'satellite', host_id: 'project:1' },
]
const binaryBase = {
  mode: 'binary',
  binary_name: 'named pair',
  distance: 320,
  eccentricity: .2,
  orientation: 0,
  period_seconds: 90,
  phase: .25,
  direction: 1,
  path_visibility: 'trail-only',
  trail_enabled: true,
  trail_length: 18,
  trail_opacity: 22,
  depth_enabled: true,
  depth_strength: 1,
  satellite_depth_influence: .25,
  binary_distance_a: 30,
  binary_distance_b: 50,
  binary_period_seconds: 20,
  inner_eccentricity: .5,
  barycenter_x: 40,
  barycenter_y: -20,
}
const settings = [
  normalizeOrbitSetting({ ...binaryBase, node_id: 'project:1', companion_id: 'project:2' }, nodes[1], globals),
  normalizeOrbitSetting({ ...binaryBase, node_id: 'project:2', companion_id: 'project:1' }, nodes[2], globals),
  normalizeOrbitSetting({
    node_id: 'project:3',
    mode: 'single',
    distance: 200,
    eccentricity: 0,
    orientation: 0,
    period_seconds: 90,
    phase: 0,
    direction: 1,
    path_visibility: 'trail-only',
    trail_enabled: true,
    trail_length: 18,
    trail_opacity: 22,
    depth_enabled: true,
    depth_strength: 1,
    satellite_depth_influence: .25,
    binary_distance_a: 42,
    binary_distance_b: 42,
    binary_period_seconds: 24,
    inner_eccentricity: .28,
    barycenter_x: 60,
    barycenter_y: 30,
  }, nodes[3], globals),
  normalizeOrbitSetting({
    node_id: 'asset:1:a',
    mode: 'single',
    distance: 40,
    eccentricity: 0,
    orientation: 0,
    period_seconds: 10,
    phase: 0,
    direction: 1,
    path_visibility: 'trail-only',
    trail_enabled: true,
    trail_length: 8,
    trail_opacity: 22,
    depth_enabled: true,
    depth_strength: 1,
    satellite_depth_influence: .25,
    binary_distance_a: 42,
    binary_distance_b: 42,
    binary_period_seconds: 24,
    barycenter_x: 25,
    barycenter_y: -12,
  }, nodes[4], globals),
]
const model = createHouseOrbitModel(nodes, settings, globals)
assert.equal(model.binarySystems.length, 1)
assert.equal(model.binarySystems[0].label, 'named pair')
const frame = buildHouseOrbitFrame(nodes, model, 0)
const binaryCenter = frame.binaryPoints.get(model.binarySystems[0].key)
const satellite = frame.points.get('asset:1:a')
const singleArtifact = frame.points.get('project:3')
assert.equal(Math.round(binaryCenter.center.x - 550), 40)
assert.equal(Math.round(binaryCenter.center.y - 340), -20)
assert.equal(model.binarySystems[0].config.inner_eccentricity, .5)
assert.equal(Math.round(singleArtifact.x), 810)
assert.equal(Math.round(singleArtifact.y), 370)
assert.equal(Math.round(satellite.center.x - binaryCenter.x), 25)
assert.equal(Math.round(satellite.center.y - binaryCenter.y), -12)
console.log('checked House orbital model')
