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

function renderInlineMarkdown(value) {
  let text = escapeHTML(value)
  text = text.replace(/\[([^\]]+)\]\((https?:\/\/[^\s)]+|mailto:[^\s)]+)\)/gi, '<a href="$2" target="_blank" rel="noopener">$1</a>')
  text = text.replace(/`([^`]+)`/g, '<code>$1</code>')
  text = text.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  text = text.replace(/_([^_]+)_/g, '<em>$1</em>')
  return text
}

export function renderMarkdown(value) {
  return String(value || '').split(/\n\s*\n/).map((block) => {
    const lines = block.split('\n')
    if (lines.every((line) => /^\s*-\s+/.test(line))) {
      return `<ul>${lines.map((line) => `<li>${renderInlineMarkdown(line.replace(/^\s*-\s+/, ''))}</li>`).join('')}</ul>`
    }
    if (lines.every((line) => /^\s*\d+\.\s+/.test(line))) {
      return `<ol>${lines.map((line) => `<li>${renderInlineMarkdown(line.replace(/^\s*\d+\.\s+/, ''))}</li>`).join('')}</ol>`
    }
    return `<p>${lines.map(renderInlineMarkdown).join('<br>')}</p>`
  }).join('')
}
