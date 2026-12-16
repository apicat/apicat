import { useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  Ellipsis,
  ExternalLink,
  FolderInput,
  Globe2,
  History,
  Link2,
  LockKeyhole,
  Users,
} from 'lucide-react'
import { DropdownMenu as Menu } from 'radix-ui'
import { Button } from '@/components/ui/button'
import { Code } from '@/components/docs'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from '@/components/ui/dialog'
import { cn, documentPath } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'
import type { Project } from './Projects'
import { Dropdown, menuItem } from './Dropdown'
import { MoveProject } from './MoveProject'
import { ProjectVisibility, VisibilityLabel } from './ProjectVisibility'

function Connection({ project, signedIn }: { project: Project; signedIn: boolean }) {
  const { t } = useI18n()
  const { operationId } = useParams()
  const base = window.location.origin + documentPath(project.id)
  const target = base + (operationId ? '/endpoints/' + encodeURIComponent(operationId) : '')
  const raw = window.location.origin + '/api/cloud/projects/' + project.id + '/raw/openapi'
  const publicSpec = project.visibility === 'public' && project.revision > 0
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('连接与分享')}</DialogTitle>
        <DialogDescription>
          {t(
            project.visibility === 'public' ? '任何持有链接的人都能查看最新版' : '仅授权用户可访问',
          )}
        </DialogDescription>
      </DialogHeader>
      <Code label={t(operationId ? '接口链接' : '项目链接')} value={target} />
      {project.canReadHistory && (
        <Code label={t('绑定本地项目')} value={'apicat-cli bind ' + base} />
      )}
      {signedIn && project.revision > 0 && (
        <Code label={t('给 Agent 的读取命令')} value={'apicat-cli read ' + target} />
      )}
      {publicSpec && (
        <div className="grid min-w-0 gap-2">
          <Code label={t('原始 OpenAPI 文档')} value={raw} />
          <a
            href={raw}
            className="inline-flex w-fit items-center gap-1 text-xs font-medium text-brand-text hover:underline"
            target="_blank"
            rel="noreferrer"
          >
            {t('打开源文件')}
            <ExternalLink size={13} />
          </a>
        </div>
      )}
    </>
  )
}

type ProjectActionsProps = {
  project: Project
  signedIn: boolean
  onVisibilityChange: () => void
  onMoved: (team: { id: string; label: string }) => void
}

export function ProjectActions({
  project,
  signedIn,
  onVisibilityChange,
  onMoved,
}: ProjectActionsProps) {
  const { t } = useI18n()
  const { revision } = useParams()
  const trigger = useRef<HTMLButtonElement>(null)
  const [dialog, setDialog] = useState<'share' | 'visibility' | 'move' | null>(null)
  const [busy, setBusy] = useState(false)
  const path = documentPath(project.id)
  const canManage = project.canManage && !revision
  const canMove = project.canMove && !revision
  const VisibilityIcon = project.visibility === 'private' ? LockKeyhole : Globe2

  if (revision && !project.canReadHistory) return null
  return (
    <>
      <Dropdown
        trigger={
          <Button
            ref={trigger}
            variant="outline"
            size="icon"
            aria-label={t('项目操作')}
            title={t('项目操作')}
          >
            <Ellipsis className="size-5" />
          </Button>
        }
        className="min-w-52 [&_[role=menuitem]]:min-h-10 [&_svg]:shrink-0 [&_svg]:text-secondary-text"
        onCloseAutoFocus={(event) => {
          if (dialog) event.preventDefault()
        }}
      >
        {!revision && (
          <Menu.Item className={menuItem} onSelect={() => setDialog('share')}>
            <Link2 size={16} />
            {t('连接与分享')}
          </Menu.Item>
        )}
        {project.canReadHistory && (
          <Menu.Item asChild className={menuItem}>
            <Link to={path + '/history'}>
              <History size={16} />
              {t('版本历史')}
            </Link>
          </Menu.Item>
        )}
        <Menu.Separator className="my-1 border-t" />
        {canManage ? (
          <>
            <Menu.Item asChild className={menuItem}>
              <Link to={path + '/members'}>
                <Users size={16} />
                {t('管理成员')}
              </Link>
            </Menu.Item>
            <Menu.Item className={menuItem} onSelect={() => setDialog('visibility')}>
              <VisibilityIcon size={16} />
              {t('项目可见性')}
              <span className="ml-auto rounded bg-muted px-1.5 py-0.5 text-xs text-secondary-text">
                {t(project.visibility === 'private' ? '私有' : '公开')}
              </span>
            </Menu.Item>
          </>
        ) : (
          <Menu.Label className="flex px-3 py-2">
            <VisibilityLabel visibility={project.visibility} />
          </Menu.Label>
        )}
        {canMove && (
          <Menu.Item className={menuItem} onSelect={() => setDialog('move')}>
            <FolderInput size={16} />
            {t('转移项目')}
          </Menu.Item>
        )}
      </Dropdown>
      <Dialog
        open={!!dialog}
        onOpenChange={(open) => {
          if (!open && !busy) setDialog(null)
        }}
      >
        <DialogContent
          showCloseButton={!busy}
          className={cn(
            'max-h-[90dvh] overflow-y-auto',
            dialog === 'share' && 'sm:max-w-xl [&_pre]:whitespace-pre-wrap [&_pre]:break-all',
          )}
          onCloseAutoFocus={(event) => {
            event.preventDefault()
            trigger.current?.focus()
          }}
        >
          {dialog === 'share' && <Connection project={project} signedIn={signedIn} />}
          {dialog === 'visibility' && (
            <ProjectVisibility
              id={project.id}
              visibility={project.visibility}
              busy={busy}
              setBusy={setBusy}
              onChange={onVisibilityChange}
            />
          )}
          {dialog === 'move' && (
            <MoveProject project={project} busy={busy} setBusy={setBusy} onMoved={onMoved} />
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
