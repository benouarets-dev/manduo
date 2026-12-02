export function splitItemTitleAndDescription(raw: string): {
  title: string
  description: string
} {
  const trimmed = raw.trim()
  if (!trimmed) return { title: "", description: "" }
  const nlIdx = trimmed.indexOf("\n")
  if (nlIdx >= 0) {
    return {
      title: trimmed.slice(0, nlIdx).trim(),
      description: trimmed.slice(nlIdx + 1).trim(),
    }
  }
  const dashIdx = trimmed.indexOf(" – ")
  if (dashIdx > 0 && dashIdx + 3 < trimmed.length) {
    return {
      title: trimmed.slice(0, dashIdx).trim(),
      description: trimmed.slice(dashIdx + 3).trim(),
    }
  }
  return { title: trimmed, description: "" }
}
