import { lintDetail } from '@/lib/lint-messages'
import { useI18n, type MessageKey } from '@/lib/i18n'
import { createContext, useContext, Fragment, useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { ChevronDown, ChevronRight, Copy, Check, FileCode2 } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { CopyableCode } from '@/components/copyable-code'
import { cn, documentPath } from '@/lib/utils'
import type { Schema, Parameter, Media, RequestBody, Endpoint } from '@/lib/types'

export function Markdown({ children }: { children?: string }) {
  return children ? (
    <div className="markdown">
      <ReactMarkdown remarkPlugins={[remarkGfm]}>{children}</ReactMarkdown>
    </div>
  ) : null
}
export function Panel({
  title,
  subtitle,
  children,
  action,
  className,
}: {
  title?: ReactNode
  subtitle?: ReactNode
  children: ReactNode
  action?: ReactNode
  className?: string
}) {
  return (
    <section className={cn('rounded-xl border bg-card shadow-panel', className)}>
      {title && (
        <div className="flex items-center justify-between border-b px-5 py-3.5">
          <div className="min-w-0">
            <h2 className="text-base font-semibold">{title}</h2>
            {subtitle && (
              <p className="mt-1.5 text-xs leading-relaxed text-muted-foreground">{subtitle}</p>
            )}
          </div>
          {action}
        </div>
      )}
      <div className="p-5">{children}</div>
    </section>
  )
}
export function Method({ method }: { method: string }) {
  return (
    <span
      data-method={method}
      className="http-method inline-flex min-w-12 shrink-0 justify-center rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold tracking-wide"
    >
      {method}
    </span>
  )
}
export function Code({ value, label }: { value: string; label?: string }) {
  const { t } = useI18n()
  label ??= t('代码')
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      setError(false)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      setError(true)
    }
  }
  return (
    <div className="relative overflow-hidden rounded-lg border bg-muted/60">
      <div className="flex items-center justify-between border-b px-3 py-1 text-xs text-muted-foreground">
        <span>{label}</span>
        <Button
          size="sm"
          variant="ghost"
          onClick={copy}
          aria-label={t('复制 {label}', { label })}
          className="h-7"
        >
          {copied ? <Check size={13} /> : <Copy size={13} />}
          {copied ? t('已复制') : t('复制')}
        </Button>
      </div>
      <pre className="max-h-[520px] overflow-auto p-4 text-xs leading-6">
        <code>{value}</code>
      </pre>
      {error && (
        <p role="status" className="p-2 text-xs text-destructive">
          {t('无法访问剪贴板，请手动选择文本复制。')}
        </p>
      )}
    </div>
  )
}
export function Empty({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children?: ReactNode
}) {
  return (
    <div className="flex flex-col items-center justify-center rounded-xl border border-dashed px-8 py-16 text-center">
      <FileCode2 className="mb-4 text-muted-foreground" size={30} />
      <h2 className="text-base font-semibold">{title}</h2>
      <p className="mt-2 max-w-md text-sm text-muted-foreground">{description}</p>
      {children}
    </div>
  )
}
export const AvailableSchemas = createContext<ReadonlySet<string> | null>(null)
function TypeLabel({ schema }: { schema: Partial<Schema> }) {
  const { projectId, revision } = useParams()
  const available = useContext(AvailableSchemas)
  const { t } = useI18n()
  return (
    <div className="flex flex-col items-start gap-1">
      <code className="block text-xs leading-5 text-info">
        {schema.Type || (schema.Properties?.length ? 'object' : '—')}
        {schema.Format && `<${schema.Format}>`}
      </code>
      {schema.Nullable && <div className="text-[10px] text-muted-foreground">nullable</div>}
      {schema.Deprecated && <Badge variant="outline">{t('已弃用')}</Badge>}
      {schema.IsRef && (!available || available.has(schema.RefName || '')) && (
        <Link
          className="block max-w-44 truncate text-xs text-info underline"
          to={`${documentPath(projectId, revision)}/components?type=schemas&name=${encodeURIComponent(schema.RefName || '')}`}
        >
          {schema.RefName}
        </Link>
      )}
    </div>
  )
}
export function SchemaTree({ schema }: { schema: Schema | null }) {
  return schema ? <SchemaTable schemas={[schema]} /> : null
}
function SchemaTable({
  schemas,
  parameterTable = false,
}: {
  schemas: Partial<Schema>[]
  parameterTable?: boolean
}) {
  const { t } = useI18n()
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set())
  function rows(s: Partial<Schema>, name: string, key: string, depth: number): ReactNode {
    const children: { s: Schema; name: string; key: string }[] = []
    s.Properties?.forEach((p, i) => children.push({ s: p, name: p.Name, key: `${key}.p${i}` }))
    if (s.Items) children.push({ s: s.Items, name: 'items[]', key: `${key}.items` })
    for (const kind of ['AllOf', 'OneOf', 'AnyOf'] as const)
      s[kind]?.forEach((p, i) =>
        children.push({
          s: p,
          name: `${kind[0].toLowerCase()}${kind.slice(1)} · ${i + 1}`,
          key: `${key}.${kind}${i}`,
        }),
      )
    const open = !collapsed.has(key)
    const constraints = [
      ['minLength', s.MinLength],
      ['maxLength', s.MaxLength],
      ['minimum', s.Minimum],
      ['maximum', s.Maximum],
      ['minItems', s.MinItems],
      ['maxItems', s.MaxItems],
      ['pattern', s.Pattern],
    ].filter(([, value]) => value !== null && value !== undefined && value !== '')
    return (
      <Fragment key={key}>
        <tr className="border-b last:border-0">
          <td className="py-3 pr-3 align-top whitespace-nowrap">
            <div className="flex min-w-max items-start gap-1.5" style={{ paddingLeft: depth * 16 }}>
              {children.length > 0 ? (
                <button
                  aria-label={t('展开或折叠 {name}', { name })}
                  aria-expanded={open}
                  className="mt-0.5 shrink-0 rounded hover:bg-accent"
                  onClick={() =>
                    setCollapsed((prev) => {
                      const next = new Set(prev)
                      next.has(key) ? next.delete(key) : next.add(key)
                      return next
                    })
                  }
                >
                  {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                </button>
              ) : (
                <span className="w-3.5 shrink-0" />
              )}
              {s.Name && name === s.Name ? (
                <CopyableCode value={name} className="text-xs font-medium leading-5" />
              ) : (
                <code className="text-xs font-medium leading-5">{name || 'root'}</code>
              )}
            </div>
          </td>
          <td className="p-3 align-top">
            <TypeLabel schema={s} />
          </td>
          <td className="p-3 align-top text-xs leading-5 whitespace-nowrap">
            {s.Required ? <span className="text-secondary-text">{t('必填')}</span> : '—'}
          </td>
          <td className="min-w-52 p-3 align-top text-xs leading-5 [&>.markdown]:leading-5">
            <Markdown>{s.Description}</Markdown>
            {s.Name && !s.Description && (
              <span className="text-warning">
                {t(parameterTable && depth === 0 ? '缺少参数描述' : '缺少字段描述')}
              </span>
            )}
            {s.Recursive && <p className="text-muted-foreground">{t('递归引用')}</p>}
            {s.Truncated && <p className="text-muted-foreground">{t('已达到展示深度上限')}</p>}
            {s.Enum?.length ? (
              <p className="mt-1 break-all text-muted-foreground">enum: {s.Enum.join(' · ')}</p>
            ) : null}
            {constraints.map(([k, v]) => (
              <span key={String(k)} className="mr-2 text-muted-foreground">
                {k}: {v}
              </span>
            ))}
          </td>
          <td className="max-w-52 p-3 align-top">
            <pre className="whitespace-pre-wrap break-all text-xs leading-5">
              {s.Example || '—'}
            </pre>
            {s.Default != null && s.Default !== '' && (
              <p className="mt-2 text-xs text-muted-foreground">default: {s.Default}</p>
            )}
          </td>
        </tr>
        {open && children.map((c) => rows(c.s, c.name, c.key, depth + 1))}
      </Fragment>
    )
  }
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[650px] text-left">
        <thead className="border-b text-[11px] whitespace-nowrap text-muted-foreground">
          <tr>
            <th className="pb-3 font-medium">{t('字段')}</th>
            <th className="px-3 pb-3 font-medium">{t('类型')}</th>
            <th className="px-3 pb-3 font-medium">{t('必填')}</th>
            <th className="px-3 pb-3 font-medium">{t('说明 / 约束')}</th>
            <th className="px-3 pb-3 font-medium">{t('示例 / 默认值')}</th>
          </tr>
        </thead>
        <tbody>
          {schemas.map((schema, index) => rows(schema, schema.Name || 'root', `root${index}`, 0))}
        </tbody>
      </table>
    </div>
  )
}
const parameterLocations: Record<string, { title: MessageKey; hint: MessageKey; order: number }> = {
  path: { title: '路径参数', hint: '替换 URL 路径中的占位符。', order: 0 },
  query: { title: '查询参数', hint: '拼接在 URL 的 ? 后，多个参数用 & 分隔。', order: 1 },
  header: { title: '请求头', hint: '随 HTTP 请求头发送。', order: 2 },
  cookie: { title: 'Cookie 参数', hint: '通过 Cookie 请求头发送。', order: 3 },
}

function LocationBadge({ location }: { location: string }) {
  return (
    <Badge
      variant="outline"
      className="rounded-md bg-muted font-mono text-xs tracking-wide text-secondary-text"
    >
      {location.toUpperCase()}
    </Badge>
  )
}

export function Parameters({
  parameters,
  path,
}: {
  parameters: Parameter[] | null
  path?: string
}) {
  const { t } = useI18n()
  if (!parameters?.length) return null
  const groups = new Map<string, Partial<Schema>[]>()
  for (const parameter of parameters) {
    const schemas = groups.get(parameter.In) ?? []
    schemas.push({
      ...parameter.Schema,
      Name: parameter.Name,
      Description: parameter.Description || parameter.Schema?.Description,
      Required: parameter.Required,
      Deprecated: parameter.Deprecated || parameter.Schema?.Deprecated,
      Example: parameter.Example || parameter.Schema?.Example,
    })
    groups.set(parameter.In, schemas)
  }
  return (
    <div className="space-y-5">
      {Array.from(groups)
        .sort(
          ([a], [b]) => (parameterLocations[a]?.order ?? 4) - (parameterLocations[b]?.order ?? 4),
        )
        .map(([location, schemas]) => (
          <Panel
            key={location}
            title={
              <span className="inline-flex flex-wrap items-center gap-2">
                <LocationBadge location={location} />
                {t(parameterLocations[location]?.title ?? '请求参数')}
              </span>
            }
            subtitle={
              parameterLocations[location] && (
                <>
                  {t(parameterLocations[location].hint)}
                  {location === 'path' && path && <code className="ml-2 break-all">{path}</code>}
                </>
              )
            }
          >
            <SchemaTable schemas={schemas} parameterTable />
          </Panel>
        ))}
    </div>
  )
}
function MediaContent({
  content,
  showMediaType,
}: {
  content: Media[] | null
  showMediaType: boolean
}) {
  const { t } = useI18n()
  return (
    <div className="space-y-4">
      {content?.map((mt) => (
        <div key={mt.MediaType}>
          {showMediaType && (
            <Badge variant="secondary" className="mb-3 font-mono">
              {mt.MediaType}
            </Badge>
          )}
          <SchemaTree schema={mt.Schema} />
          {mt.Example && (
            <div className="mt-3">
              <Code value={formatJSON(mt.Example)} label={t('示例')} />
            </div>
          )}
        </div>
      ))}
    </div>
  )
}
function ResponseStatus({ status }: { status: string }) {
  const colors: Record<string, string> = {
    '2': 'border-success/20 bg-success/10 text-success',
    '3': 'border-info/20 bg-info/10 text-info',
    '4': 'border-warning/20 bg-warning/10 text-warning',
    '5': 'border-danger/20 bg-danger/10 text-danger',
  }
  const color = /^[1-5](?:\d{2}|XX)$/i.test(status) ? colors[status[0]] : undefined
  return (
    <Badge variant="secondary" className={cn('font-mono tabular-nums', color)}>
      {status}
    </Badge>
  )
}
export function MediaDoc({
  title,
  subtitle,
  statusCode,
  description,
  content,
  required = false,
}: {
  title: ReactNode
  subtitle?: ReactNode
  statusCode?: string
  description: string
  content: Media[] | null
  required?: boolean
}) {
  const { t } = useI18n()
  const singleMedia = content?.length === 1 ? content[0] : null
  return (
    <Panel
      subtitle={subtitle}
      title={
        <span className="inline-flex flex-wrap items-center gap-2">
          {title}
          {statusCode && <ResponseStatus status={statusCode} />}
          {required && <Badge variant="outline">{t('必填')}</Badge>}
          {singleMedia && (
            <Badge variant="secondary" className="font-mono">
              {singleMedia.MediaType}
            </Badge>
          )}
        </span>
      }
    >
      {description && (
        <div className={cn('text-sm text-muted-foreground', content?.length && 'mb-4')}>
          <Markdown>{description}</Markdown>
        </div>
      )}
      <MediaContent content={content} showMediaType={!singleMedia} />
    </Panel>
  )
}
export function BodyDoc({ body }: { body: RequestBody | null }) {
  const { t } = useI18n()
  return body ? (
    <MediaDoc
      title={
        <>
          <LocationBadge location="body" />
          {t('请求体')}
        </>
      }
      subtitle={t('在 HTTP 请求正文中发送，格式由 Content-Type 指定。')}
      description={body.Description}
      content={body.Content}
      required={body.Required}
    />
  ) : null
}
export function EndpointDoc({ endpoint }: { endpoint: Endpoint }) {
  const { t, locale } = useI18n()
  return (
    <div className="space-y-5">
      {endpoint.LintHints?.length ? (
        <div className="rounded-lg border border-warning/25 bg-warning/5 px-4 py-3 text-xs text-warning">
          <strong>{t('文档质量提示')}</strong>
          <ul className="mt-2 list-inside list-disc space-y-1">
            {endpoint.LintDetails?.map((h, i) => (
              <li key={i}>{lintDetail(locale, h)}</li>
            ))}
          </ul>
        </div>
      ) : null}
      <Markdown>{endpoint.Description}</Markdown>
      <Parameters parameters={endpoint.Parameters} path={endpoint.Path} />
      <BodyDoc body={endpoint.RequestBody} />
      {endpoint.Responses?.map((r) => (
        <MediaDoc
          key={r.StatusCode}
          title={t('响应')}
          statusCode={r.StatusCode}
          description={r.Description}
          content={r.Content}
        />
      ))}
    </div>
  )
}
export function formatJSON(value: string) {
  try {
    return JSON.stringify(JSON.parse(value), null, 2)
  } catch {
    return value
  }
}
