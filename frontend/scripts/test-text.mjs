import assert from 'node:assert/strict'
import { articleImageReferences, extractHeadings, renderMarkdown, splitMarkdownPages } from '../src/lib/text.js'

const source = `# Heading

A [[project:42|stable link]] with **bold**, ++underlined++, and ~~gone~~.

::: align-center
Centered.
:::

| a | b |
| :--- | ---: |
| 1 | 2 |

[^n]: note
Reference[^n].

::: pagebreak

## Second`
const html = renderMarkdown(source)
assert.match(html, /id="heading"/)
assert.match(html, /href="\/project-id\/42"/)
assert.match(html, /<u>underlined<\/u>/)
assert.match(html, /markdown-align--center/)
assert.match(html, /<table>/)
assert.match(html, /class="footnotes"/)
assert.equal(splitMarkdownPages(source).length, 2)
assert.deepEqual(extractHeadings(source).map((item) => item.id), ['heading', 'second'])
assert.doesNotMatch(renderMarkdown('<script>alert(1)</script>'), /<script>/)

const imageSource = `Before.

::: image image-1

After.`
const imageHTML = renderMarkdown(imageSource, { images: [{ id: 'image-1', url: '/uploads/a.jpg', title: 'A', description: 'caption', article_layout: 'wide' }] })
assert.match(imageHTML, /article-inline-image--wide/)
assert.match(imageHTML, /id="image-image-1"/)
assert.deepEqual(articleImageReferences(imageSource), ['image-1'])
assert.doesNotMatch(renderMarkdown('::: image missing', { images: [] }), /<figure/)
console.log('checked Markdown rendering and article page breaks')
