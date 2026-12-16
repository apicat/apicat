import { describe, expect, it } from 'vitest'
import type { APIDoc, Endpoint } from '@/lib/types'
import { catalog } from './catalog'

const order = {
  Method: 'GET',
  Path: '/orders',
  Summary: '订单列表',
  OperationID: 'listOrders',
  RouteID: 'orders',
} as Endpoint
const doc = {
  TagGroups: ['Orders', 'Reporting'].map((Name) => ({ Tag: { Name }, Endpoints: [order] })),
  ComponentGroups: [{ Kind: 'schemas', Definitions: [{ Name: 'OrderItem' }] }],
} as APIDoc

describe('Cloud document navigation', () => {
  it('shows each route once, including when filtering by a secondary tag', () => {
    expect(catalog(doc, '').groups).toEqual([{ name: 'Orders', items: [order] }])
    expect(catalog(doc, ' reporting ').groups).toEqual([{ name: 'Reporting', items: [order] }])
  })
  it.each(['GET /ORDERS', 'listorders', '订单'])('finds endpoints by %s', (query) => {
    expect(catalog(doc, query).groups[0].items).toEqual([order])
  })
  it('keeps deep links and schema references resolvable when filtered out', () => {
    const { endpoints, groups, schemas, matches } = catalog(doc, 'orderitem')
    expect(groups).toEqual([])
    expect(endpoints.get('orders')).toBe(order)
    expect(matches).toEqual(schemas)
    expect(catalog(doc, 'nothing').schemas[0].Name).toBe('OrderItem')
  })
  it('supports specs without paths or components', () => {
    const { groups, matches } = catalog({ ...doc, TagGroups: null, ComponentGroups: null }, '')
    expect(groups).toEqual([])
    expect(matches).toEqual([])
  })
})
