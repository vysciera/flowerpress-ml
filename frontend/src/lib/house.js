const HOUSE_PATTERN = /\bhouse\b/gi
const SKIP = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'INPUT', 'OPTION', 'SELECT', 'CODE', 'PRE'])

function highlightTextNode(node) {
  const parent = node.parentElement
  if (!parent || SKIP.has(parent.tagName) || parent.closest('.house-word')) return
  const text = node.nodeValue || ''
  HOUSE_PATTERN.lastIndex = 0
  if (!HOUSE_PATTERN.test(text)) return
  HOUSE_PATTERN.lastIndex = 0
  const fragment = document.createDocumentFragment()
  let cursor = 0
  for (const match of text.matchAll(HOUSE_PATTERN)) {
    const index = match.index ?? 0
    if (index > cursor) fragment.append(document.createTextNode(text.slice(cursor, index)))
    const span = document.createElement('span')
    span.className = 'house-word'
    span.textContent = match[0]
    fragment.append(span)
    cursor = index + match[0].length
  }
  if (cursor < text.length) fragment.append(document.createTextNode(text.slice(cursor)))
  node.replaceWith(fragment)
}

export function installHouseHighlighting(root = document.body) {
  const scan = (target) => {
    if (!target) return
    if (target.nodeType === Node.TEXT_NODE) {
      highlightTextNode(target)
      return
    }
    if (target.nodeType !== Node.ELEMENT_NODE && target.nodeType !== Node.DOCUMENT_FRAGMENT_NODE) return
    if (target.nodeType === Node.ELEMENT_NODE && (SKIP.has(target.tagName) || target.closest('.house-word'))) return
    const walker = document.createTreeWalker(target, NodeFilter.SHOW_TEXT)
    const nodes = []
    while (walker.nextNode()) nodes.push(walker.currentNode)
    nodes.forEach(highlightTextNode)
  }
  scan(root)
  const observer = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === 'characterData') scan(record.target)
      for (const node of record.addedNodes) scan(node)
    }
  })
  observer.observe(root, { childList: true, subtree: true, characterData: true })
  return () => observer.disconnect()
}
