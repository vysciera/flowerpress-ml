export function paragraphs(text) {
  return String(text || '').split(/\n\s*\n/).map((paragraph) => paragraph.trim()).filter(Boolean)
}

export function slugify(value) {
  return String(value || '').toLowerCase().trim().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
}

function escapeHTML(value) {
  return String(value || '').replace(/[&<>"']/g, (character) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  })[character])
}

function safeURL(value) {
  const url = String(value || '').trim()
  if (/^(https?:\/\/|mailto:|\/|#)/i.test(url)) return url
  return '#'
}

function splitCells(line) {
  const trimmed = line.trim().replace(/^\||\|$/g, '')
  return trimmed.split(/(?<!\\)\|/).map((cell) => cell.replace(/\\\|/g, '|').trim())
}

export function preprocessInternalLinks(value, references = null) {
  return String(value || '').replace(/\[\[(project|article|exhibition|artifact|application|node):([^\]|]+)(?:\|([^\]]+))?\]\]/gi, (_match, kind, target, label) => {
    const cleanTarget = String(target).trim()
    if (!/[a-z]/i.test(cleanTarget) || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/i.test(cleanTarget)) return _match
    const resolved = references?.[cleanTarget]
    const text = String(label || resolved?.title || cleanTarget).trim()
    // The membrane: a reference to something hidden keeps its words, not its link.
    if (references && (!resolved || resolved.hidden)) return text
    const fallback = kind.toLowerCase() === 'exhibition' ? '/exhibitions/' : (kind.toLowerCase() === 'article' ? '/articles/' : '/projects/')
    const href = resolved?.url || `${fallback}${encodeURIComponent(cleanTarget)}`
    return `[${text}](${href})`
  }).replace(/\[\[image:([^\]|]+)(?:\|([^\]]+))?\]\]/gi, (_match, target, label) => {
    const cleanTarget = String(target).trim()
    return `[${String(label || cleanTarget).trim()}](#image-${encodeURIComponent(cleanTarget)})`
  })
}

function inlineMarkdown(value, footnotes = {}) {
  const codeTokens = []
  let text = String(value || '').replace(/`([^`]+)`/g, (_match, code) => {
    const token = `\u0000CODE${codeTokens.length}\u0000`
    codeTokens.push(`<code>${escapeHTML(code)}</code>`)
    return token
  })
  text = escapeHTML(text)
  text = text.replace(/!\[([^\]]*)\]\(([^\s)]+)(?:\s+["']([^"']*)["'])?\)/g, (_match, alt, url, title) => {
    const src = safeURL(url)
    if (src === '#') return escapeHTML(_match)
    return `<img src="${escapeHTML(src)}" alt="${escapeHTML(alt)}"${title ? ` title="${escapeHTML(title)}"` : ''} loading="lazy">`
  })
  text = text.replace(/\[([^\]]+)\]\(([^\s)]+)(?:\s+["']([^"']*)["'])?\)/g, (_match, label, url, title) => {
    const href = safeURL(url)
    const external = /^https?:\/\//i.test(href)
    return `<a href="${escapeHTML(href)}"${title ? ` title="${escapeHTML(title)}"` : ''}${external ? ' target="_blank" rel="noopener noreferrer"' : ''}>${label}</a>`
  })
  text = text.replace(/&lt;(https?:\/\/[^&\s]+)&gt;/gi, '<a href="$1" target="_blank" rel="noopener noreferrer">$1</a>')
  text = text.replace(/\[\^([A-Za-z0-9_-]+)\]/g, (_match, id) => footnotes[id] ? `<sup class="footnote-reference"><a href="#fn-${id}" id="fnref-${id}">${id}</a></sup>` : _match)
  text = text.replace(/~~([^~]+)~~/g, '<del>$1</del>')
  text = text.replace(/\+\+([^+\n]+)\+\+/g, '<u>$1</u>')
  text = text.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  text = text.replace(/__([^_]+)__/g, '<strong>$1</strong>')
  text = text.replace(/(^|[^*])\*([^*\n]+)\*/g, '$1<em>$2</em>')
  text = text.replace(/(^|[^_])_([^_\n]+)_/g, '$1<em>$2</em>')
  text = text.replace(/  \n/g, '<br>')
  codeTokens.forEach((html, index) => { text = text.replace(`\u0000CODE${index}\u0000`, html) })
  return text
}

function isBlockStart(lines, index) {
  const line = lines[index] || ''
  const next = lines[index + 1] || ''
  return /^\s*$/.test(line)
    || /^\s{0,3}(#{1,6})\s+/.test(line)
    || /^\s{0,3}(```|~~~)/.test(line)
    || /^\s{0,3}>/.test(line)
    || /^\s{0,3}([-+*]|\d+\.)\s+/.test(line)
    || /^\s{0,3}((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$/.test(line)
    || /^\s*:::/.test(line)
    || /^\s*<!--\s*pagebreak\s*-->\s*$/i.test(line)
    || (line.includes('|') && /^\s*\|?\s*:?-{3,}:?/.test(next))
}

function articleImageHTML(image, requestedID = '') {
  if (!image) return ''
  const id = String(image.id || requestedID || '').trim()
  const layout = ['left', 'right', 'wide', 'full', 'center'].includes(String(image.article_layout || '').toLowerCase())
    ? String(image.article_layout).toLowerCase()
    : 'center'
  const rawSrc = image.preview || image.poster_url || image.url || ''
  const src = /^blob:/i.test(rawSrc) ? rawSrc : safeURL(rawSrc)
  if (!src || src === '#') return ''
  const alt = image.alt_text || image.title || 'Article image'
  const captionParts = []
  if (image.description) captionParts.push(`<span>${inlineMarkdown(image.description)}</span>`)
  const focalX = Number(image.focal_x) > 0 && Number(image.focal_x) <= 100 ? Number(image.focal_x) : 50
  const focalY = Number(image.focal_y) > 0 && Number(image.focal_y) <= 100 ? Number(image.focal_y) : 50
  return `<figure${id ? ` id="image-${escapeHTML(id)}"` : ''} class="article-inline-image article-inline-image--${layout}"><button type="button" class="article-inline-image-inspect" data-article-image-id="${escapeHTML(id)}"><img src="${escapeHTML(src)}" alt="${escapeHTML(alt)}" loading="lazy" style="object-position:${focalX}% ${focalY}%"></button>${captionParts.length ? `<figcaption>${captionParts.join('')}</figcaption>` : ''}</figure>`
}

function articleSpreadHTML(spread, options = {}) {
  if (!spread) return ''
  const id = String(spread.id || spread.key || '').trim()
  const images = Array.isArray(spread.images) ? spread.images : []
  if (!images.length) return ''
  const stage = images.map((image, index) => {
    const rawSrc = image.preview || image.poster_url || image.url || ''
    const src = /^blob:/i.test(rawSrc) ? rawSrc : safeURL(rawSrc)
    if (!src || src === '#') return ''
    const alt = image.alt_text || image.title || `Spread photograph ${index + 1}`
    const focalX = Number(image.focal_x) >= 0 && Number(image.focal_x) <= 100 ? Number(image.focal_x) : 50
    const focalY = Number(image.focal_y) >= 0 && Number(image.focal_y) <= 100 ? Number(image.focal_y) : 50
    const width = ['small', 'medium', 'large', 'full'].includes(String(image.display_width || '').toLowerCase()) ? String(image.display_width).toLowerCase() : 'large'
    const imageID = String(image.id || '').trim()
    return `<figure class="article-spread-image width-${width}"><button type="button" class="article-spread-image-inspect" data-article-image-id="${escapeHTML(imageID)}"><img src="${escapeHTML(src)}" alt="${escapeHTML(alt)}" loading="lazy" style="object-position:${focalX}% ${focalY}%"></button></figure>`
  }).join('')
  if (!stage) return ''
  const note = String(spread.note || '').trim()
  const noteHTML = note ? `<div class="article-spread-prose markdown-body">${renderBlocks(note.replace(/\r\n?/g, '\n').split('\n'), {}, new Map(), options)}</div>` : ''
  return `<section${id ? ` id="spread-${escapeHTML(id)}"` : ''} class="article-inline-spread count-${Math.min(images.length, 4)}"><div class="article-inline-spread-stage">${stage}</div>${noteHTML}</section>`
}

function renderBlocks(lines, footnotes, headingCounts, options = {}) {
  const output = []
  let index = 0
  while (index < lines.length) {
    const line = lines[index]
    if (/^\s*$/.test(line)) {
      let blankCount = 0
      while (index < lines.length && /^\s*$/.test(lines[index])) { blankCount += 1; index += 1 }
      // One blank line is the normal Markdown paragraph separator. Preserve
      // additional intentional empty lines as visible vertical space.
      for (let extra = 1; extra < blankCount; extra += 1) output.push('<div class="markdown-blank-line" aria-hidden="true"></div>')
      continue
    }

    const spreadStart = line.match(/^\s*:::\s*start-spread\s*$/i)
    if (spreadStart) {
      const spreadImages = []
      const prose = []
      index += 1
      while (index < lines.length && !/^\s*:::\s*end-spread\s*$/i.test(lines[index])) {
        const member = lines[index].match(/^\s*:::\s*image\s+([A-Za-z0-9._:-]+)\s*$/i)
        if (member && spreadImages.length < 3) {
          const image = (options.images || []).find((item) => String(item.id) === member[1])
          if (image) spreadImages.push(image)
        } else if (!/^\s*$/.test(lines[index])) {
          prose.push(lines[index])
        }
        index += 1
      }
      if (index < lines.length) index += 1
      const html = articleSpreadHTML({ id: '', images: spreadImages, note: prose.join('\n') }, options)
      if (html) output.push(html)
      continue
    }

    const imageDirective = line.match(/^\s*:::\s*image\s+([A-Za-z0-9._:-]+)\s*$/i)
    if (imageDirective) {
      const id = imageDirective[1]
      const image = (options.images || []).find((item) => String(item.id) === id)
      const html = articleImageHTML(image, id)
      if (html) output.push(html)
      index += 1
      continue
    }

    const alignment = line.match(/^\s*:::\s*align-(left|center|right)\s*$/i)
    if (alignment) {
      const inner = []
      index += 1
      while (index < lines.length && !/^\s*:::\s*$/.test(lines[index])) inner.push(lines[index++])
      if (index < lines.length) index += 1
      output.push(`<div class="markdown-align markdown-align--${alignment[1].toLowerCase()}">${renderBlocks(inner, footnotes, headingCounts, options)}</div>`)
      continue
    }
    if (/^\s*:::\s*pagebreak\s*$|^\s*<!--\s*pagebreak\s*-->\s*$/i.test(line)) {
      output.push('<hr class="page-break" data-page-break="true">')
      index += 1
      continue
    }

    const fence = line.match(/^\s{0,3}(```|~~~)\s*([^\s]*)\s*$/)
    if (fence) {
      const marker = fence[1]
      const language = fence[2] ? ` class="language-${escapeHTML(fence[2])}"` : ''
      const code = []
      index += 1
      while (index < lines.length && !new RegExp(`^\\s{0,3}${marker}`).test(lines[index])) code.push(lines[index++])
      if (index < lines.length) index += 1
      output.push(`<pre><code${language}>${escapeHTML(code.join('\n'))}</code></pre>`)
      continue
    }

    const heading = line.match(/^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*$/)
    if (heading) {
      const level = heading[1].length
      const plain = heading[2].replace(/[*_`~+\[\]]/g, '')
      const base = slugify(plain) || 'section'
      const count = headingCounts.get(base) || 0
      headingCounts.set(base, count + 1)
      const id = count ? `${base}-${count + 1}` : base
      output.push(`<h${level} id="${id}">${inlineMarkdown(heading[2], footnotes)}<a class="heading-anchor" href="#${id}" aria-label="Link to ${escapeHTML(plain)}">#</a></h${level}>`)
      index += 1
      continue
    }

    if (/^\s{0,3}((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$/.test(line)) {
      output.push('<hr>')
      index += 1
      continue
    }

    if (/^\s{0,3}>/.test(line)) {
      const quoted = []
      while (index < lines.length && /^\s{0,3}>/.test(lines[index])) quoted.push(lines[index++].replace(/^\s{0,3}>\s?/, ''))
      output.push(`<blockquote>${renderBlocks(quoted, footnotes, headingCounts, options)}</blockquote>`)
      continue
    }

    if (line.includes('|') && /^\s*\|?\s*:?-{3,}:?(?:\s*\|\s*:?-{3,}:?)+\s*\|?\s*$/.test(lines[index + 1] || '')) {
      const headers = splitCells(line)
      const alignmentCells = splitCells(lines[index + 1])
      const alignments = alignmentCells.map((cell) => cell.startsWith(':') && cell.endsWith(':') ? 'center' : cell.endsWith(':') ? 'right' : 'left')
      index += 2
      const rows = []
      while (index < lines.length && lines[index].includes('|') && !/^\s*$/.test(lines[index])) rows.push(splitCells(lines[index++]))
      output.push(`<div class="markdown-table-wrap"><table><thead><tr>${headers.map((cell, i) => `<th style="text-align:${alignments[i] || 'left'}">${inlineMarkdown(cell, footnotes)}</th>`).join('')}</tr></thead><tbody>${rows.map((row) => `<tr>${headers.map((_header, i) => `<td style="text-align:${alignments[i] || 'left'}">${inlineMarkdown(row[i] || '', footnotes)}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`)
      continue
    }

    const listMatch = line.match(/^\s{0,3}([-+*]|\d+\.)\s+(.+)$/)
    if (listMatch) {
      const ordered = /\d+\./.test(listMatch[1])
      const items = []
      while (index < lines.length) {
        const item = lines[index].match(/^\s{0,3}([-+*]|\d+\.)\s+(.+)$/)
        if (!item || /\d+\./.test(item[1]) !== ordered) break
        let body = item[2]
        const task = body.match(/^\[([ xX])\]\s+(.+)$/)
        if (task) body = `<input type="checkbox" disabled${task[1].toLowerCase() === 'x' ? ' checked' : ''}> ${inlineMarkdown(task[2], footnotes)}`
        else body = inlineMarkdown(body, footnotes)
        items.push(`<li${task ? ' class="task-list-item"' : ''}>${body}</li>`)
        index += 1
      }
      output.push(`<${ordered ? 'ol' : 'ul'}${items.some((item) => item.includes('task-list-item')) ? ' class="task-list"' : ''}>${items.join('')}</${ordered ? 'ol' : 'ul'}>`)
      continue
    }

    const paragraph = []
    while (index < lines.length && !/^\s*$/.test(lines[index]) && (paragraph.length === 0 || !isBlockStart(lines, index))) paragraph.push(lines[index++])
    if (!paragraph.length) { paragraph.push(lines[index++]) }
    output.push(`<p>${paragraph.map((part) => inlineMarkdown(part, footnotes)).join('<br>')}</p>`)
  }
  return output.join('')
}

export function renderMarkdown(value, options = {}) {
  const source = preprocessInternalLinks(String(value || ''), options.references || null).replace(/\r\n?/g, '\n')
  const footnotes = {}
  const lines = []
  source.split('\n').forEach((line) => {
    const definition = line.match(/^\[\^([A-Za-z0-9_-]+)\]:\s+(.+)$/)
    if (definition) footnotes[definition[1]] = definition[2]
    else lines.push(line)
  })
  let html = renderBlocks(lines, footnotes, new Map(), options)
  const usedFootnotes = Object.entries(footnotes).filter(([id]) => source.includes(`[^${id}]`))
  if (usedFootnotes.length) {
    html += `<section class="footnotes"><hr><ol>${usedFootnotes.map(([id, text]) => `<li id="fn-${id}">${inlineMarkdown(text, footnotes)} <a href="#fnref-${id}" aria-label="Back to reference">↩</a></li>`).join('')}</ol></section>`
  }
  return html
}

export function splitMarkdownPages(value) {
  const pages = String(value || '').replace(/\r\n?/g, '\n').split(/(?:^|\n)\s*(?:[:]{3}\s*pagebreak|<!--\s*pagebreak\s*-->)\s*(?=\n|$)/i)
  return pages.map((page) => page.trim()).filter((page) => page.length > 0)
}

export function extractHeadings(value) {
  const counts = new Map()
  return String(value || '').split(/\r?\n/).flatMap((line) => {
    const match = line.match(/^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*$/)
    if (!match) return []
    const text = match[2].replace(/[*_`~+\[\]]/g, '').trim()
    const base = slugify(text) || 'section'
    const count = counts.get(base) || 0
    counts.set(base, count + 1)
    return [{ level: match[1].length, text, id: count ? `${base}-${count + 1}` : base }]
  })
}

export function markdownStats(value) {
  const plain = String(value || '').replace(/```[\s\S]*?```/g, ' ').replace(/[#>*_~`\[\]()|:-]/g, ' ')
  const words = plain.trim() ? plain.trim().split(/\s+/).length : 0
  return { words, characters: String(value || '').length, minutes: Math.max(1, Math.ceil(words / 220)) }
}

export function articleImageReferences(value) {
  return [...String(value || '').matchAll(/^\s*:::\s*image\s+([A-Za-z0-9._:-]+)\s*$/gim)].map((match) => match[1])
}

export function articleSpreadReferences(value) {
  return [...String(value || '').matchAll(/^\s*:::\s*spread\s+([A-Za-z0-9._:-]+)\s*$/gim)].map((match) => match[1])
}

export function articleSpreadBlocks(value) {
  const blocks = []
  const source = String(value || '').replace(/\r\n?/g, '\n')
  const pattern = /^\s*:::\s*start-spread\s*$([\s\S]*?)^\s*:::\s*end-spread\s*$/gim
  for (const match of source.matchAll(pattern)) {
    const ids = [...match[1].matchAll(/^\s*:::\s*image\s+([A-Za-z0-9._:-]+)\s*$/gim)].map((item) => item[1]).slice(0, 3)
    if (ids.length) blocks.push(ids)
  }
  return blocks
}
