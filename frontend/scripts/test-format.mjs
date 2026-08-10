import assert from 'node:assert/strict'
import { changedFieldLabels, humanBytes } from '../src/lib/format.js'

assert.equal(humanBytes(0), '')
assert.equal(humanBytes(512), '512 B')
assert.equal(humanBytes(1536), '1.5 KB')
assert.equal(humanBytes(1024 ** 2), '1.0 MB')
assert.deepEqual(changedFieldLabels([
  ['title', 'before', 'after'],
  ['status', 'Draft', 'Draft'],
  ['text', 'a', 'b'],
]), ['title', 'text'])

console.log('checked shared formatting helpers')
