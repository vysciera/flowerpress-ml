// The adapters that turn Witness views into the shapes the components
// render, and the membrane promises the frontend must keep.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { adaptExhibition, adaptImages, adaptNode, adaptSummary, buildHouse, edgeKey, kindForType, typeOf } from '../src/lib/flowerpress.js'
import { preprocessInternalLinks } from '../src/lib/text.js'

const read = (p) => fs.readFileSync(new URL(`../${p}`, import.meta.url), 'utf8')

assert.equal(typeOf('project', 'photographic'), 'Photographic')
assert.equal(typeOf('project', 'document'), 'Document')
assert.deepEqual(kindForType('Article'), { kind: 'article', form: 'paged' })

// Spreads: "joined" chains into one spread; a lone image stays single.
const images = adaptImages([{ id: 'a', url: '/a' }, { id: 'b', url: '/b', joined: true }, { id: 'c', url: '/c' }])
assert.equal(images[0].spread_id, images[1].spread_id)
assert.ok(images[0].spread_id)
assert.equal(images[2].spread_id, undefined)

// A hidden node reveals nothing.
assert.deepEqual(adaptSummary({ hidden: true, title: 'secret', key: 'x' }), { hidden: true, title: '', link_url: '' })

// Previous/next and related come from relations.
const page = adaptNode({
  key: 'p', kind: 'project', form: 'photographic', title: 'P', attributes: { views: { default: 'contact-sheet' } },
  relations: [
    { kind: 'precedes', direction: 'in', node: { key: 'before', kind: 'project', form: 'document', title: 'Before', url: '/projects/before' } },
    { kind: 'precedes', direction: 'out', node: { hidden: true } },
    { kind: 'relates', direction: 'out', label: 'sibling', node: { key: 'r', kind: 'article', form: 'paged', title: 'R', url: '/articles/r' } },
  ],
})
assert.equal(page.presentation_profile, 'contact_sheet')
assert.equal(page.previous.title, 'Before')
assert.equal(page.next.hidden, true)
assert.equal(page.related[0]._label, 'sibling')

// Exhibitions keep their mixed order; hidden items stay placeholders.
const ex = adaptExhibition({
  key: 'e', kind: 'exhibition', title: 'E', images: [{ id: 'i1', url: '/i1', caption: 'one' }],
  items: [{ node: { hidden: true } }, { node: { key: 'a', kind: 'article', form: 'paged', title: 'A', url: '/articles/a' }, caption: 'c' }],
  sequence: [{ item: 1 }, { image: 0 }, { item: 0 }],
})
assert.deepEqual(ex.items.map((e) => (e.hidden ? 'hidden' : e.image ? 'image' : 'item')), ['item', 'image', 'hidden'])
assert.equal(ex.items[2].project.title, '◌')

// House: the Flowerpress node is drawn, not stored; unlinked nodes hang off it; hidden edges stay hidden.
const edge = { source: 'n1', target: 'n2', kind: 'relates', label: '' }
const house = buildHouse({ nodes: [{ id: 'n1', kind: 'project', form: 'document', title: 'One' }, { id: 'n2', kind: 'article', form: 'paged', title: 'Two' }, { id: 'n3', kind: 'artifact', form: 'image', title: 'Three' }], edges: [edge] }, { hidden_edges: [edgeKey(edge)] })
assert.equal(house.nodes[0].id, 'flowerpress')
assert.equal(house.edges.find((e) => e.id === edgeKey(edge)).visible, false)
assert.ok(house.edges.some((e) => e.source === 'flowerpress' && e.target === 'n2'), 'a node whose only incoming edge is hidden hangs off Flowerpress')
assert.equal(house.nodes.find((n) => n.id === 'n3').host_id, 'flowerpress')
assert.ok(!house.edges.some((e) => e.target === 'n3'), 'artifacts orbit, they are not rooted')

// Internal links: visible references link, hidden ones are plain text.
const out = preprocessInternalLinks('see [[article:beta]] and [[project:gone]]', { beta: { url: '/articles/beta', title: 'Beta' }, gone: { hidden: true } })
assert.match(out, /\/articles\/beta/)
assert.doesNotMatch(out, /\(\/projects\/gone\)/)

// The old upload tree is gone from the client: media come through /m/.
for (const file of ['src/lib/flowerpress.js', 'src/views/ProjectView.vue', 'src/views/AccountMedia.vue', 'vite.config.js']) {
  assert.doesNotMatch(read(file), /['"`]\/uploads\//, `${file} must not reach /uploads/`)
}
assert.match(read('src/lib/api.js'), /flowerpress_csrf/)
console.log('flowerpress adapters ok')
