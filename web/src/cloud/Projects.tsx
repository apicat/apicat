import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  ArrowUpRight,
  Blocks,
  Box,
  Braces,
  Command,
  FileCode2,
  GitBranch,
  Layers,
  LayoutGrid,
  List,
  Search,
  SlidersHorizontal,
  UserRound,
  Users,
  X,
} from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { useI18n } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import { Feedback, useResource } from './resources'
import { VisibilityLabel, type Visibility } from './ProjectVisibility'
import { ProjectOwnership } from './ProjectOwnership'
import { CreateDialog } from './CreateDialog'
import { WorkspaceArt } from './WorkspaceArt'

export type Project = {
  id: string
  name: string
  teamId?: string
  teamName?: string
  revision: number
  visibility: Visibility
  canReadHistory: boolean
  canManage: boolean
  canMove: boolean
  canPublish: boolean
  publishedAt?: string
}

const marks = [
  [Layers, 'bg-indigo-500/10 text-indigo-600 dark:text-indigo-300'],
  [Box, 'bg-sky-500/10 text-sky-700 dark:text-sky-300'],
  [Braces, 'bg-teal-500/10 text-teal-700 dark:text-teal-300'],
  [Blocks, 'bg-violet-500/10 text-violet-600 dark:text-violet-300'],
  [FileCode2, 'bg-rose-500/10 text-rose-700 dark:text-rose-300'],
  [Command, 'bg-selected text-brand-text'],
] as const

export function ProjectMark({ id, team = false }: { id: string; team?: boolean }) {
  const hash = Array.from(id).reduce((sum, c) => (sum * 31 + c.charCodeAt(0)) >>> 0, 0)
  const [Shape, color] = marks[hash % marks.length]
  const Icon = team ? Users : Shape
  return (
    <span
      aria-hidden="true"
      className={cn('grid size-10 shrink-0 place-items-center rounded-[11px]', color)}
    >
      <Icon size={21} strokeWidth={1.85} />
    </span>
  )
}

type ProjectListProps = {
  projects: Project[]
  onTransferred?: (project: string, email: string) => void
}

function ProjectList({
  projects,
  onTransferred,
  compact,
}: { compact: boolean } & ProjectListProps) {
  const { team } = useParams()
  const { t, locale } = useI18n()
  const date = new Intl.DateTimeFormat(locale, { year: 'numeric', month: 'short', day: 'numeric' })
  return (
    <ul className={compact ? 'cloud-surface divide-y' : 'grid gap-4 sm:grid-cols-2 lg:grid-cols-3'}>
      {projects.map((p) => {
        const owner =
          p.teamName && p.teamId !== team
            ? p.teamName
            : t(
                p.canManage
                  ? p.teamId
                    ? '项目负责人'
                    : '个人工作区'
                  : p.canPublish
                    ? '可发布'
                    : '只读',
              )
        const OwnerIcon = p.teamName && p.teamId !== team ? Users : UserRound
        return (
          <li
            key={p.id}
            className={cn(
              'group relative flex min-w-0 transition-colors',
              compact
                ? 'flex-wrap items-center first:rounded-t-xl last:rounded-b-xl hover:bg-hover'
                : 'cloud-surface flex-col hover:border-border-strong hover:shadow-sm',
            )}
          >
            <Link
              to={'/projects/' + p.id}
              className={cn(
                'flex min-w-0 flex-1 gap-3 rounded-xl',
                compact ? 'items-center p-4' : 'flex-col p-5',
              )}
            >
              <div
                className={cn(
                  'flex items-center',
                  compact ? 'min-w-0 flex-1 gap-3' : 'justify-between',
                )}
              >
                <ProjectMark id={p.id} />
                {!compact && <VisibilityLabel visibility={p.visibility} />}
                {compact && (
                  <div className="min-w-0">
                    <h3 className="break-words font-semibold">{p.name}</h3>
                    <span className="block truncate text-xs text-muted-foreground">
                      {owner}
                      <span className="sm:hidden">
                        {' '}
                        ·{' '}
                        {p.revision
                          ? t('第 {revision} 版', { revision: p.revision })
                          : t('尚未发布')}
                      </span>
                    </span>
                  </div>
                )}
              </div>
              {!compact && (
                <div className="mb-1 flex-1">
                  <h3 className="break-words text-[17px] font-semibold tracking-tight">{p.name}</h3>
                  <div className="mt-1 flex items-center gap-1.5 text-[13px] text-muted-foreground">
                    <OwnerIcon size={14} className="shrink-0" />
                    <span className="truncate">{owner}</span>
                  </div>
                </div>
              )}
              {compact && (
                <span className="flex sm:w-24">
                  <VisibilityLabel visibility={p.visibility} />
                </span>
              )}
              <div
                className={cn(
                  'flex items-center gap-2 text-xs text-muted-foreground',
                  compact ? 'hidden justify-end sm:flex sm:w-52' : 'border-t pt-3.5',
                )}
              >
                <span className="flex items-center gap-1.5 whitespace-nowrap">
                  <GitBranch size={14} />
                  {p.revision ? t('第 {revision} 版', { revision: p.revision }) : t('尚未发布')}
                </span>
                {!!p.revision && p.publishedAt && (
                  <time
                    className={cn(
                      "whitespace-nowrap before:mr-2 before:content-['·']",
                      compact && 'hidden sm:block',
                    )}
                    dateTime={p.publishedAt}
                  >
                    {date.format(new Date(p.publishedAt))}
                  </time>
                )}
                {!compact && (
                  <ArrowUpRight size={16} className="ml-auto group-hover:text-foreground" />
                )}
              </div>
              {compact && (
                <ArrowUpRight
                  size={16}
                  className="hidden shrink-0 text-muted-foreground md:block"
                />
              )}
            </Link>
            {onTransferred && p.teamId && (
              <div
                className={compact ? 'pr-3 max-lg:basis-full max-lg:px-4 max-lg:pb-3' : 'px-5 pb-4'}
              >
                <ProjectOwnership project={p} teamId={p.teamId} onTransferred={onTransferred} />
              </div>
            )}
          </li>
        )
      })}
    </ul>
  )
}

export function ProjectGroups({ projects, onTransferred }: ProjectListProps) {
  const { team } = useParams()
  const { t } = useI18n()
  const [query, setQuery] = useState('')
  const [visibility, setVisibility] = useState('all')
  const [compact, setCompact] = useState(() => {
    try {
      return localStorage.getItem('apicat-project-view') === 'list'
    } catch {
      return false
    }
  })
  function chooseView(list: boolean) {
    setCompact(list)
    try {
      localStorage.setItem('apicat-project-view', list ? 'list' : 'grid')
    } catch {
      /* Use the current view without storage. */
    }
  }
  const term = query.trim().toLowerCase()
  const matches = projects.filter(
    (p) =>
      (visibility === 'all' || p.visibility === visibility) &&
      [p.name, p.teamName].join(' ').toLowerCase().includes(term),
  )
  const joined = matches.filter((p) => p.canReadHistory)
  const other = matches.filter((p) => !p.canReadHistory)
  if (!projects.length)
    return (
      <section className="cloud-surface flex flex-col items-center px-4 py-16 text-center">
        <WorkspaceArt compact />
        <h2 className="mt-4 text-xl font-semibold">{t('尚无项目')}</h2>
        <p className="mt-2 mb-6 text-muted-foreground">
          {t('创建项目后，可以从本地发布第一份 API 文档。')}
        </p>
        <CreateDialog teamId={team} />
      </section>
    )
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-3">
        <div className="relative min-w-0 flex-1 max-sm:basis-full">
          <Search
            size={17}
            className="pointer-events-none absolute top-3 left-3 text-muted-foreground"
          />
          <Input
            className="px-10 shadow-panel"
            placeholder={t('搜索项目或团队')}
            aria-label={t('搜索项目或团队')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          {query && (
            <Button
              variant="ghost"
              size="icon-sm"
              className="absolute top-1 right-1"
              aria-label={t('清空搜索')}
              onClick={() => setQuery('')}
            >
              <X />
            </Button>
          )}
        </div>
        <Select value={visibility} onValueChange={setVisibility}>
          <SelectTrigger
            aria-label={t('项目可见性')}
            className="shadow-panel data-[size=default]:h-10"
          >
            <SlidersHorizontal />
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            <SelectItem value="all">{t('全部项目')}</SelectItem>
            <SelectItem value="private">{t('私有项目')}</SelectItem>
            <SelectItem value="public">{t('公开项目')}</SelectItem>
          </SelectContent>
        </Select>
        <div className="ml-auto flex rounded-md border bg-card p-[3px] text-muted-foreground shadow-panel">
          {[
            { label: t('卡片视图'), Icon: LayoutGrid, list: false },
            { label: t('列表视图'), Icon: List, list: true },
          ].map(({ label, Icon, list }) => (
            <Button
              key={label}
              size="icon-sm"
              variant="ghost"
              className="rounded-sm aria-pressed:bg-hover aria-pressed:text-foreground"
              title={label}
              aria-label={label}
              aria-pressed={compact === list}
              onClick={() => chooseView(list)}
            >
              <Icon />
            </Button>
          ))}
        </div>
      </div>
      {!matches.length && (
        <div className="py-20 text-center">
          <p className="text-muted-foreground">{t('没有匹配的项目')}</p>
          <Button
            variant="link"
            onClick={() => {
              setVisibility('all')
              setQuery('')
            }}
          >
            {t('清除筛选')}
          </Button>
        </div>
      )}
      {joined.length > 0 && (
        <section>
          {other.length > 0 && <h2 className="mb-3 font-semibold">{t('我参与的项目')}</h2>}
          <ProjectList projects={joined} compact={compact} onTransferred={onTransferred} />
        </section>
      )}
      {other.length > 0 && (
        <section>
          <h2 className="mb-3 font-semibold">{t('团队其他项目')}</h2>
          <ProjectList projects={other} compact={compact} onTransferred={onTransferred} />
        </section>
      )}
    </div>
  )
}

export function Projects() {
  const { t } = useI18n()
  const list = useResource<Project[]>('/cloud/projects')
  return (
    <section className="cloud-page">
      <div className="flex items-center justify-between gap-3">
        <h1 className="cloud-title">{t('我的项目')}</h1>
        {!!list?.data?.length && <CreateDialog />}
      </div>
      {list?.data ? <ProjectGroups projects={list.data} /> : <Feedback error={list?.error} />}
    </section>
  )
}
