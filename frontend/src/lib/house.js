const HOUSE_PATTERN = /\bhouse\b/gi
const SKIP = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'INPUT', 'OPTION', 'SELECT', 'CODE', 'PRE', 'A'])

function highlightTextNode(node) {
  const parent = node.parentElement
  if (!parent || SKIP.has(parent.tagName) || parent.closest('.house-word') || parent.closest('svg')) return
  const text = node.nodeValue || ''
  HOUSE_PATTERN.lastIndex = 0
  if (!HOUSE_PATTERN.test(text)) return
  HOUSE_PATTERN.lastIndex = 0
  const fragment = document.createDocumentFragment()
  let cursor = 0
  for (const match of text.matchAll(HOUSE_PATTERN)) {
    const index = match.index ?? 0
    if (index > cursor) fragment.append(document.createTextNode(text.slice(cursor, index)))
    const link = document.createElement('a')
    link.className = 'house-word'
    link.href = '/house'
    link.textContent = match[0]
    fragment.append(link)
    cursor = index + match[0].length
  }
  if (cursor < text.length) fragment.append(document.createTextNode(text.slice(cursor)))
  node.replaceWith(fragment)
}

export function installHouseHighlighting(root = document.body) {
  const scan = (target) => {
    if (!target) return
    if (target.nodeType === Node.TEXT_NODE) { highlightTextNode(target); return }
    if (target.nodeType !== Node.ELEMENT_NODE && target.nodeType !== Node.DOCUMENT_FRAGMENT_NODE) return
    if (target.nodeType === Node.ELEMENT_NODE && (SKIP.has(target.tagName) || target.closest('.house-word'))) return
    const walker = document.createTreeWalker(target, NodeFilter.SHOW_TEXT)
    const nodes = []
    while (walker.nextNode()) nodes.push(walker.currentNode)
    nodes.forEach(highlightTextNode)
  }
  const onClick = (event) => {
    const link = event.target.closest?.('a.house-word')
    if (!link || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
    event.preventDefault()
    if (window.location.pathname !== '/house') {
      history.pushState({}, '', '/house')
      window.dispatchEvent(new PopStateEvent('popstate'))
      window.scrollTo({ top: 0 })
    }
  }
  scan(root)
  root.addEventListener('click', onClick)
  const observer = new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === 'characterData') scan(record.target)
      for (const node of record.addedNodes) scan(node)
    }
  })
  observer.observe(root, { childList: true, subtree: true, characterData: true })
  return () => { observer.disconnect(); root.removeEventListener('click', onClick) }
}
