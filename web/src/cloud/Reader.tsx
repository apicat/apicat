import { useLayoutEffect, useRef, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import {
  BookOpen,
  Boxes,
  ChevronDown,
  ChevronRight,
  Clock3,
  ListTree,
  Search,
  X,
} from 'lucide-react'
import { AvailableSchemas, EndpointDoc, Markdown, Method, SchemaTree } from '@/components/docs'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { CopyableCode } from '@/components/copyable-code'
import { documentPath } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'
import type { APIDoc, Endpoint } from '@/lib/types'
import { catalog } from './catalog'
import type { Project } from './Projects'
import { Feedback, useResource } from './resources'

type SearchProps = { query: string; onSearch: (value: string) => void }
type DirectoryProps = SearchProps & {
  base: string
  index: ReturnType<typeof catalog>
  onNavigate?: () => void
}

function Directory({ base, query, onSearch, index, onNavigate }: DirectoryProps) {
  const { t } = useI18n()
  const { operationId } = useParams()
  const [params] = useSearchParams()
  const schemaName = !operationId && params.get('name')
  const list = useRef<HTMLElement>(null)
  useLayoutEffect(() => {
    const nav = list.current
    const selected = nav?.querySelector('[aria-current="page"]')
    if (!nav || !selected) return
    const y = selected.getBoundingClientRect().top - nav.getBoundingClientRect().top
    if (y > nav.clientHeight - 44) nav.scrollTop = y - nav.clientHeight / 2
  }, [])
  const { matches, groups } = index
  return (
    <div className="flex min-h-0 min-w-0 flex-col gap-4">
      <div className="relative">
        <Search
          size={16}
          className="pointer-events-none absolute top-3 left-3 text-muted-foreground"
        />
        <Input
          aria-label={t('搜索接口和组件')}
          placeholder={t('搜索接口和组件')}
          className="px-9"
          value={query}
          onChange={(e) => {
            onSearch(e.target.value)
            if (list.current) list.current.scrollTop = 0
          }}
        />
        {query && (
          <Button
            variant="ghost"
            size="icon-sm"
            className="absolute top-1 right-1"
            aria-label={t('清空搜索')}
            onClick={() => onSearch('')}
          >
            <X />
          </Button>
        )}
      </div>
      <nav
        ref={list}
        aria-label={t('文档目录')}
        className="min-h-0 space-y-3 overflow-y-auto overscroll-contain pb-4 text-[13px]"
      >
        <Link
          to={base}
          onClick={onNavigate}
          aria-current={!operationId && !schemaName ? 'page' : undefined}
          className="nav-item flex items-center gap-2 rounded-md px-3 py-2.5 font-medium hover:bg-hover"
        >
          <BookOpen size={16} />
          {t('项目概览')}
        </Link>
        {!groups.length && !matches.length && query && (
          <p className="p-3 text-muted-foreground">{t('未找到匹配的接口或组件')}</p>
        )}
        {groups.map(({ name, items }) => (
          <details key={name + Boolean(query.trim())} open>
            <summary className="cloud-summary" title={name}>
              <ChevronDown size={14} />
              <span className="min-w-0 flex-1 truncate">{name}</span>
              <span className="text-xs font-normal text-muted-foreground">{items.length}</span>
            </summary>
            {items.map((ep) => {
              const label = ep.Summary?.trim() || ep.Path
              return (
                <Link
                  key={ep.RouteID}
                  className="nav-item flex items-center gap-2.5 rounded-md px-2 py-2 hover:bg-hover"
                  title={label}
                  aria-current={operationId === ep.RouteID ? 'page' : undefined}
                  to={base + '/endpoints/' + ep.RouteID}
                  onClick={onNavigate}
                >
                  <Method method={ep.Method} />
                  <span className="min-w-0 truncate">{label}</span>
                </Link>
              )
            })}
          </details>
        ))}
        {matches.length > 0 && (
          <details className="group border-t pt-2" open={!!(query || schemaName)}>
            <summary className="cloud-summary">
              <ChevronDown size={14} />
              <span className="flex-1">{t('公共组件')}</span>
              <span className="text-xs font-normal text-muted-foreground">{matches.length}</span>
            </summary>
            {matches.map((s) => (
              <Link
                key={s.Name}
                onClick={onNavigate}
                className="nav-item flex items-center gap-2 rounded-md px-3 py-2 hover:bg-hover"
                title={s.Name}
                aria-current={schemaName === s.Name ? 'page' : undefined}
                to={base + '/components?type=schemas&name=' + encodeURIComponent(s.Name)}
              >
                <Boxes size={15} className="shrink-0" />
                <span className="min-w-0 truncate">{s.Name}</span>
              </Link>
            ))}
          </details>
        )}
      </nav>
    </div>
  )
}

function Overview({
  doc,
  published,
  base,
  endpoints,
}: {
  doc: APIDoc
  published: Project
  base: string
  endpoints: Map<string, Endpoint>
}) {
  const { t, locale } = useI18n()
  return (
    <>
      <header className="space-y-3">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="cloud-title">{doc.Title}</h2>
          {doc.Version && (
            <Badge
              variant="outline"
              className="max-w-full rounded-md bg-card font-mono whitespace-normal break-all"
            >
              {doc.Version}
            </Badge>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 text-[13px] text-muted-foreground">
          <Clock3 size={14} />
          {t('第 {revision} 版', { revision: published.revision })}
          {published.publishedAt && (
            <time dateTime={published.publishedAt}>
              · {new Date(published.publishedAt).toLocaleString(locale)}
            </time>
          )}
        </div>
        <Markdown>{doc.Description}</Markdown>
      </header>
      {!!doc.Servers?.length && (
        <section className="space-y-3">
          <h3 className="font-semibold">{t('文档服务器')}</h3>
          <div className="cloud-surface divide-y">
            {doc.Servers.map((server, i) => (
              <div key={i} className="flex flex-wrap items-center gap-2 p-4 text-[13px]">
                <CopyableCode value={server.URL} />
                <span className="break-words text-muted-foreground">{server.Description}</span>
              </div>
            ))}
          </div>
        </section>
      )}
      <section className="space-y-3">
        <h3 className="flex items-center gap-2 font-semibold">
          {t('接口文档')} <span className="text-xs text-muted-foreground">{endpoints.size}</span>
        </h3>
        {!endpoints.size ? (
          <p className="text-muted-foreground">{t('文档中没有接口')}</p>
        ) : (
          <ul className="cloud-surface divide-y">
            {Array.from(endpoints.values(), (ep) => (
              <li key={ep.RouteID}>
                <Link
                  to={base + '/endpoints/' + ep.RouteID}
                  className="grid grid-cols-[3.5rem_minmax(0,1fr)_1rem] items-center gap-x-3 gap-y-1 px-4 py-3 text-[13px] hover:bg-hover lg:grid-cols-[3.5rem_minmax(0,1fr)_minmax(0,0.8fr)_1rem]"
                >
                  <Method method={ep.Method} />
                  <code className="break-all">{ep.Path}</code>
                  {ep.Summary && (
                    <span className="col-start-2 break-words text-muted-foreground lg:col-start-3">
                      {ep.Summary}
                    </span>
                  )}
                  <ChevronRight
                    size={15}
                    className="col-start-3 row-start-1 text-muted-foreground lg:col-start-4"
                  />
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  )
}

export function Reader({ project, query, onSearch }: { project: Project } & SearchProps) {
  const { t } = useI18n()
  const { operationId, revision } = useParams()
  const [params] = useSearchParams()
  const [open, setOpen] = useState(false)
  const base = documentPath(project.id, revision)
  const response = useResource<{ document: APIDoc; project: Project }>(
    '/cloud/projects/' +
      project.id +
      '/document' +
      (revision ? '?revision=' + encodeURIComponent(revision) : ''),
  )
  if (!response?.data) return <Feedback error={response?.error} />
  const { document: doc, project: published } = response.data
  const index = catalog(doc, query)
  const selected = operationId ? index.endpoints.get(operationId) : undefined
  const schemaName = params.get('name')
  const schema = index.schemas.find((s) => s.Name === schemaName)
  const directory = { base, index, query, onSearch }
  return (
    <div className="grid gap-5 pt-5 md:grid-cols-[minmax(14rem,25%)_minmax(0,1fr)] md:gap-8 md:pt-7 lg:gap-10">
      <aside className="sticky top-5 hidden max-h-[calc(100dvh-2.5rem)] self-start border-r pr-5 md:flex md:flex-col">
        <Directory {...directory} />
      </aside>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger asChild>
          <Button variant="outline" className="justify-start md:hidden">
            <ListTree />
            {t('文档目录')}
            <Search className="ml-auto" />
          </Button>
        </DialogTrigger>
        <DialogContent aria-describedby={undefined} className="grid-rows-[auto_minmax(0,1fr)]">
          <DialogTitle>{t('文档目录')}</DialogTitle>
          <Directory {...directory} onNavigate={() => setOpen(false)} />
        </DialogContent>
      </Dialog>
      <AvailableSchemas.Provider value={new Set(index.schemas.map((s) => s.Name))}>
        <article className="min-w-0 space-y-7 break-words md:pr-2">
          {schemaName && !operationId ? (
            <>
              <h2 className="cloud-title">{schemaName}</h2>
              {schema ? (
                <div className="cloud-surface p-5">
                  <SchemaTree schema={schema.Schema} />
                </div>
              ) : (
                t('公共组件不存在')
              )}
            </>
          ) : operationId ? (
            selected ? (
              <>
                <header className="space-y-4">
                  <h2 className="cloud-title">
                    {selected.Summary || selected.OperationID || selected.Path}
                  </h2>
                  <div className="cloud-surface flex items-center gap-2 p-3">
                    <Method method={selected.Method} />
                    <CopyableCode value={selected.Path} />
                  </div>
                </header>
                <EndpointDoc endpoint={selected} />
              </>
            ) : (
              <p>{t('接口不存在')}</p>
            )
          ) : (
            <Overview doc={doc} published={published} base={base} endpoints={index.endpoints} />
          )}
        </article>
      </AvailableSchemas.Provider>
    </div>
  )
}
