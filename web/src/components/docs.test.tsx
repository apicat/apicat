import { describe, it, expect } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { BodyDoc, Markdown, Parameters, SchemaTree } from './docs'
import type { Parameter, Schema } from '@/lib/types'
const schema = (data: Partial<Schema>) =>
  ({ Name: '', Type: 'string', Default: '', Example: '', ...data }) as Schema
describe('document rendering', () => {
  it('groups request parameters by location in reading order and preserves spec content', () => {
    const parameters = ['cookie', 'query', 'header', 'path'].map(
      (location) =>
        ({
          In: location,
          Name: `${location}Field`,
          Description: `Original ${location} description`,
          Schema: schema({}),
        }) as Parameter,
    )
    const html = renderToStaticMarkup(
      <Parameters parameters={parameters} path="/focuses/{focusId}" />,
    )
    const locations = ['PATH', 'QUERY', 'HEADER', 'COOKIE']
    locations.forEach((location, index) => {
      expect(html).toContain(`>${location}</span>`)
      if (index > 0)
        expect(html.indexOf(`>${location}</span>`)).toBeGreaterThan(
          html.indexOf(`>${locations[index - 1]}</span>`),
        )
      expect(html).toContain(`Original ${location.toLowerCase()} description`)
    })
    expect(html).toContain('/focuses/{focusId}')
    expect(html).toContain('路径参数')
    expect(html).toContain('查询参数')
    expect(html).not.toContain('>BODY</span>')
    expect(renderToStaticMarkup(<Parameters parameters={null} />)).toBe('')
  })
  it('keeps schema references within the selected Cloud revision', () => {
    const html = renderToStaticMarkup(
      <MemoryRouter initialEntries={['/projects/orders/revisions/5/endpoints/list']}>
        <Routes>
          <Route
            path="/projects/:projectId/revisions/:revision/endpoints/:operationId"
            element={<SchemaTree schema={schema({ IsRef: true, RefName: 'Line Item' })} />}
          />
        </Routes>
      </MemoryRouter>,
    )
    expect(html).toContain(
      '/projects/orders/revisions/5/components?type=schemas&amp;name=Line%20Item',
    )
  })
  it('identifies the request body while preserving its format, required flag and schema', () => {
    const html = renderToStaticMarkup(
      <BodyDoc
        body={{
          Required: true,
          Description: 'Body description',
          Content: [
            { MediaType: 'application/json', Schema: schema({ Type: 'object' }), Example: '' },
          ],
        }}
      />,
    )
    for (const text of [
      'BODY',
      '请求体',
      '必填',
      'application/json',
      'Body description',
      'object',
    ]) {
      expect(html).toContain(text)
    }
    expect(renderToStaticMarkup(<BodyDoc body={null} />)).toBe('')
  })
  it('preserves union, nullable, constraints, examples and recursion markers', () => {
    const root = schema({
      Type: 'object',
      Properties: [
        schema({
          Name: 'value',
          Type: 'string | integer',
          Nullable: true,
          Minimum: 0,
          Example: '0',
          Required: true,
        }),
        schema({ Name: 'child', Recursive: true, IsRef: true, RefName: 'Node' }),
        schema({ Name: 'deep', Truncated: true }),
      ],
    })
    const html = renderToStaticMarkup(
      <MemoryRouter>
        <SchemaTree schema={root} />
      </MemoryRouter>,
    )
    for (const text of [
      'string | integer',
      'nullable',
      'minimum',
      '递归引用',
      '展示深度上限',
      '必填',
      '缺少字段描述',
    ])
      expect(html).toContain(text)
  })
  it('does not execute HTML or javascript links from spec descriptions', () => {
    const html = renderToStaticMarkup(
      <Markdown>{'<script>alert(1)</script>\n\n[bad](javascript:alert(1))'}</Markdown>,
    )
    expect(html).not.toContain('<script>')
    expect(html).not.toContain('href="javascript:')
  })
})
