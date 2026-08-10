export function humanBytes(value) {
  const size = Number(value) || 0
  if (!size) return ''
  if (size < 1024) return `${size} B`
  if (size < 1024 ** 2) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 ** 3) return `${(size / 1024 ** 2).toFixed(1)} MB`
  return `${(size / 1024 ** 3).toFixed(2)} GB`
}

export function changedFieldLabels(fields) {
  return fields.filter(([, left, right]) => left !== right).map(([label]) => label)
}
