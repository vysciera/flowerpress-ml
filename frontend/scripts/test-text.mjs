import assert from 'node:assert/strict'
import { articleImageReferences, articleSpreadBlocks, extractHeadings, renderMarkdown, splitMarkdownPages } from '../src/lib/text.js'

const source = `# Heading

A [[project:stable-link|stable link]] with **bold**, ++underlined++, and ~~gone~~.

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
assert.match(html, /href="\/projects\/stable-link"/)
assert.doesNotMatch(renderMarkdown("[[project:42|old numeric link]]"), /href=/)
assert.match(html, /<u>underlined<\/u>/)
assert.match(html, /markdown-align--center/)
assert.match(html, /<table>/)
assert.match(html, /class="footnotes"/)
assert.equal(splitMarkdownPages(source).length, 2)
assert.deepEqual(extractHeadings(source).map((item) => item.id), ['heading', 'second'])
assert.doesNotMatch(renderMarkdown('<script>alert(1)</script>'), /<script>/)

const preservedWhitespace = renderMarkdown('line one\nline two\n\n\nline three')
assert.match(preservedWhitespace, /line one<br>line two/)
assert.match(preservedWhitespace, /markdown-blank-line/)

const imageSource = `Before.

::: image image-1

After.`
const imageHTML = renderMarkdown(imageSource, { images: [{ id: 'image-1', url: '/uploads/a.jpg', title: 'A', description: 'caption', article_layout: 'wide' }] })
assert.match(imageHTML, /article-inline-image--wide/)
assert.match(imageHTML, /id="image-image-1"/)
assert.match(imageHTML, /data-article-image-id="image-1"/)
assert.doesNotMatch(imageHTML, /<strong>A<\/strong>/)
assert.deepEqual(articleImageReferences(imageSource), ['image-1'])
assert.doesNotMatch(renderMarkdown('::: image missing', { images: [] }), /<figure/)


const spreadSource = `Before.

::: start-spread
::: image image-1
::: image image-2
::: image image-3
::: end-spread

After.`
const spreadImages = [
  { id: 'image-1', url: '/uploads/a.jpg', title: 'A' },
  { id: 'image-2', url: '/uploads/b.jpg', title: 'B' },
  { id: 'image-3', url: '/uploads/c.jpg', title: 'C' },
]
const spreadHTML = renderMarkdown(spreadSource, { images: spreadImages })
assert.match(spreadHTML, /article-inline-spread count-3/)
assert.equal((spreadHTML.match(/<figure class="article-spread-image/g) || []).length, 3)
assert.equal((spreadHTML.match(/data-article-image-id=/g) || []).length, 3)
assert.doesNotMatch(spreadHTML, /<figcaption>/)
assert.deepEqual(articleSpreadBlocks(spreadSource), [['image-1', 'image-2', 'image-3']])
assert.deepEqual(articleImageReferences(spreadSource), ['image-1', 'image-2', 'image-3'])
assert.doesNotMatch(renderMarkdown('::: spread legacy-spread', { images: spreadImages, spreads: [{ id: 'legacy-spread', images: spreadImages }] }), /article-inline-spread/)
console.log('checked Markdown rendering and article page breaks')
