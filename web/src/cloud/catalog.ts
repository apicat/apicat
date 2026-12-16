import type { APIDoc, Endpoint } from '@/lib/types'

export function catalog(doc: APIDoc, search: string) {
  const endpoints = new Map<string, Endpoint>()
  const shown = new Set<string>()
  const query = search.trim().toLowerCase()
  const groups = (doc.TagGroups ?? []).flatMap(({ Tag, Endpoints }) => {
    const items = (Endpoints ?? []).filter((ep) => {
      endpoints.set(ep.RouteID, ep)
      // Multiple tags may contain the same operation. Show it in the first matching group.
      if (shown.has(ep.RouteID)) return false
      if (
        query &&
        ![ep.Method, ep.Path, ep.Summary, ep.OperationID, Tag.Name]
          .join(' ')
          .toLowerCase()
          .includes(query)
      )
        return false
      shown.add(ep.RouteID)
      return true
    })
    return items.length ? [{ name: Tag.Name, items }] : []
  })
  const schemas = doc.ComponentGroups?.find((g) => g.Kind === 'schemas')?.Definitions ?? []
  const matches = schemas.filter((s) => s.Name.toLowerCase().includes(query))
  return { endpoints, groups, schemas, matches }
}
