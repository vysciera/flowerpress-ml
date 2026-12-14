// Contact sheet layout and the PDF writer (the drawing needs a browser).
import assert from 'node:assert/strict'
import { buildPDF, effectiveOptions, labelLines, layoutSheet, pageSize, pickSource, sheetImages } from '../src/lib/contactsheet.js'

// Presets set their look unless changed; values are clamped.
const dark = effectiveOptions({ preset: 'darkroom' })
assert.equal(dark.columns, 6)
assert.equal(dark.background, 'black')
assert.deepEqual(dark.labels, ['number'])
assert.equal(effectiveOptions({ preset: 'darkroom', columns: 5 }).columns, 5)
assert.equal(effectiveOptions({ preset: 'review' }).annotationLines, 2)
assert.equal(effectiveOptions({ columns: 40, page: 'tabloid', labels: ['nope'] }).columns, 4)
assert.equal(effectiveOptions({ page: 'tabloid' }).page, 'letter')
assert.deepEqual(effectiveOptions({ labels: ['nope'] }).labels, ['number', 'title', 'date'])
const study = effectiveOptions({ preset: 'study', columns: 6 })
assert.equal(study.columns, 3)
assert.equal(sheetImages(Array.from({ length: 9 }, (_v, i) => ({ id: i })), study).length, 3)

// Page sizes at 200 dpi.
assert.deepEqual(pageSize('letter', 'portrait'), { width: 1700, height: 2200, inches: [8.5, 11] })
assert.equal(pageSize('a4', 'landscape').width, Math.round((297 / 25.4) * 200))

// Layout: cells stay on the page, pages follow the count.
for (const preset of ['sequence', 'darkroom', 'archive', 'review', 'study']) {
  for (const page of ['letter', 'a4', 'a3']) {
    for (const orientation of ['landscape', 'portrait']) {
      const o = effectiveOptions({ preset, page, orientation })
      const L = layoutSheet(o, 50)
      assert.ok(L.rows >= 1 && L.perPage === L.rows * L.columns, `${preset} ${page} ${orientation}`)
      assert.equal(L.pages, Math.ceil(50 / L.perPage))
      for (let i = 0; i < 50; i += 1) {
        const c = L.cell(i)
        assert.ok(c.x >= L.margin && c.x + L.cellWidth <= L.width - L.margin + 1, `x of ${i}`)
        if (L.rows > 1 || i % L.perPage < L.columns) {
          assert.ok(c.y + L.rowHeight <= L.height - L.margin - L.footerHeight + 1, `${preset} ${page} ${orientation}: row of ${i} overflows`)
        }
      }
    }
  }
}
const one = layoutSheet(effectiveOptions({}), 1)
assert.equal(one.pages, 1)

// Labels.
const image = { title: '', date: '2024', filename: 'a.jpg', width: 3000, height: 2000 }
assert.deepEqual(labelLines(image, 4, effectiveOptions({ preset: 'archive' })), ['05', 'untitled', '2024', 'a.jpg', '3000 × 2000'])

// The smallest rendition wide enough for the tile.
const sources = [{ width: 640, url: '/a' }, { width: 1920, url: '/c' }, { width: 1280, url: '/b' }]
assert.equal(pickSource({ sources, url: '/x' }, 700), '/b')
assert.equal(pickSource({ sources, url: '/x' }, 4000), '/c')
assert.equal(pickSource({ sources: [], url: '/x' }, 100), '/x')

// PDF: objects where the xref says, one page per JPEG, sizes in points.
const jpeg = new Uint8Array([0xff, 0xd8, 0xff, 0xd9])
const pdf = buildPDF([{ jpeg, width: 2200, height: 1700 }, { jpeg, width: 2200, height: 1700 }], [11, 8.5])
const text = Buffer.from(pdf).toString('latin1')
assert.ok(text.startsWith('%PDF-1.4'))
assert.ok(text.trimEnd().endsWith('%%EOF'))
assert.equal((text.match(/\/Type \/Page /g) || []).length, 2)
assert.match(text, /\/MediaBox \[0 0 792 612\]/)
const xrefAt = Number(text.match(/startxref\n(\d+)/)[1])
assert.ok(text.slice(xrefAt).startsWith('xref'))
const entries = text.slice(xrefAt).split('\n').slice(3).filter((line) => / n $/.test(line))
entries.forEach((line, i) => assert.ok(text.slice(Number(line.slice(0, 10))).startsWith(`${i + 1} 0 obj`), `object ${i + 1} offset`))
assert.equal(entries.length, 1 + 1 + 2 * 3)
console.log('contact sheets ok')
