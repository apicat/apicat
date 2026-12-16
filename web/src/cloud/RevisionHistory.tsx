import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { ArrowLeft, GitCommitHorizontal, RotateCcw } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { api } from '@/lib/api'
import { asError, useI18n } from '@/lib/i18n'
import { Feedback, useResource } from './resources'

type Revision = {
  revision: number
  author: string
  publishedAt: string
  restoredFrom?: number
}

type HistoryPage = {
  project: { name: string; revision: number; canPublish: boolean }
  revisions: Revision[]
  nextBefore?: number
}

export function RevisionHistory() {
  const { projectId } = useParams()
  return <HistoryPageView key={projectId} projectId={projectId!} />
}

function HistoryPageView({ projectId }: { projectId: string }) {
  const { t, locale } = useI18n()
  const [params, setParams] = useSearchParams()
  const before = params.get('before')
  const path = '/projects/' + projectId
  const [refresh, setRefresh] = useState(0)
  const page = useResource<HistoryPage>(
    '/cloud' + path + '/revisions' + (before ? '?before=' + encodeURIComponent(before) : ''),
    refresh,
  )
  const [error, setError] = useState<Error>()
  const [restored, setRestored] = useState<number>()
  const data = page?.data
  return (
    <section className="mx-auto max-w-4xl space-y-7 py-8 sm:py-12">
      <Link className="cloud-back" to={path}>
        <ArrowLeft size={16} className="shrink-0" />{' '}
        <span>{data?.project.name ?? t('返回项目')}</span>
      </Link>
      <h1 className="cloud-title">{t('版本历史')}</h1>
      {error && <Feedback error={error} />}
      {restored !== undefined && (
        <p role="status" className="text-sm text-success">
          {t('已恢复并生成第 {revision} 版', { revision: restored })}
        </p>
      )}
      {!data ? (
        <Feedback error={page?.error} />
      ) : (
        <>
          {data.revisions.length === 0 ? (
            <p className="text-muted-foreground">
              {t(data.project.revision ? '没有更早的版本' : '项目尚未发布文档')}
            </p>
          ) : (
            <ol className="cloud-surface divide-y">
              {data.revisions.map((r) => (
                <li
                  key={r.revision}
                  className="group relative flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-5 first:rounded-t-xl last:rounded-b-xl hover:bg-hover sm:px-6"
                >
                  <span className="hidden size-9 shrink-0 place-items-center rounded-full border bg-card text-muted-foreground sm:grid">
                    <GitCommitHorizontal size={20} />
                  </span>
                  <div className="min-w-0 flex-1 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        className="font-semibold after:absolute after:inset-0 group-hover:text-brand-text"
                        to={path + '/revisions/' + r.revision}
                      >
                        {t('第 {revision} 版', { revision: r.revision })}
                      </Link>
                      {r.revision === data.project.revision && (
                        <Badge className="border-success/15 bg-success/10 text-success">
                          {t('最新版')}
                        </Badge>
                      )}
                      {r.restoredFrom !== undefined && (
                        <span className="text-[13px] text-muted-foreground">
                          {t('恢复自第 {revision} 版', { revision: r.restoredFrom })}
                        </span>
                      )}
                    </div>
                    <div className="flex flex-wrap gap-x-3 text-[13px] text-muted-foreground">
                      <span className="break-all">{r.author}</span>
                      <time dateTime={r.publishedAt}>
                        {new Date(r.publishedAt).toLocaleString(locale)}
                      </time>
                    </div>
                  </div>
                  {data.project.canPublish && r.revision < data.project.revision && (
                    <RestoreButton
                      path={path}
                      revision={r.revision}
                      current={data.project.revision}
                      onRestored={(n) => {
                        setError(undefined)
                        setRestored(n)
                        if (before) setParams({}, { replace: true })
                        setRefresh((v) => v + 1)
                      }}
                      onError={(e) => {
                        setRestored(undefined)
                        setError(e)
                        setRefresh((v) => v + 1)
                      }}
                    />
                  )}
                </li>
              ))}
            </ol>
          )}
          <nav className="flex items-center gap-4 text-sm">
            {before && (
              <Link className="font-medium text-brand-text hover:underline" to={path + '/history'}>
                {t('最新记录')}
              </Link>
            )}
            {data.nextBefore && (
              <Link
                className="font-medium text-brand-text hover:underline"
                to={path + '/history?before=' + data.nextBefore}
              >
                {t('更早的版本')}
              </Link>
            )}
          </nav>
        </>
      )}
    </section>
  )
}

function RestoreButton({
  path,
  revision,
  current,
  onRestored,
  onError,
}: {
  path: string
  revision: number
  current: number
  onRestored: (revision: number) => void
  onError: (error: Error) => void
}) {
  const { t } = useI18n()
  const [base, setBase] = useState<number>()
  const [busy, setBusy] = useState(false)
  async function confirm() {
    if (base === undefined || busy) return
    setBusy(true)
    try {
      const result = await api<{ revision: number }>(
        '/cloud' + path + '/revisions/' + revision + '/restore',
        { method: 'POST', body: JSON.stringify({ base }) },
      )
      onRestored(result.revision)
    } catch (e) {
      onError(asError(e))
    } finally {
      setBusy(false)
      setBase(undefined)
    }
  }
  return (
    <Dialog
      open={base !== undefined}
      onOpenChange={(open) => {
        if (!busy) setBase(open ? current : undefined)
      }}
    >
      <DialogTrigger asChild>
        <Button
          variant="outline"
          className="relative"
          size="sm"
          aria-label={t('恢复第 {revision} 版', { revision })}
        >
          <RotateCcw size={15} />
          {t('恢复此版')}
        </Button>
      </DialogTrigger>
      <DialogContent showCloseButton={!busy}>
        <DialogHeader>
          <DialogTitle>{t('恢复第 {revision} 版', { revision })}</DialogTitle>
          <DialogDescription>
            {t('当前为第 {current} 版。确认后会以第 {revision} 版的内容发布第 {next} 版。', {
              current: base ?? current,
              revision,
              next: (base ?? current) + 1,
            })}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={() => setBase(undefined)}>
            {t('取消')}
          </Button>
          <Button onClick={confirm} disabled={busy}>
            {t('确认恢复')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
