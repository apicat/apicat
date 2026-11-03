import { useEffect, useRef, useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { useI18n } from '@/lib/i18n'
import { cn } from '@/lib/utils'

export function CopyableCode({ value, className }: { value: string; className?: string }) {
  const { t } = useI18n()
  const [status, setStatus] = useState<'idle' | 'copied' | 'error'>('idle')
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])

  async function copy() {
    clearTimeout(timer.current)
    try {
      await navigator.clipboard.writeText(value)
      setStatus('copied')
      timer.current = setTimeout(() => setStatus('idle'), 2000)
    } catch {
      setStatus('error')
    }
  }

  return (
    <span className={cn('inline-flex min-w-0 max-w-full flex-col items-start', className)}>
      <button
        type="button"
        onClick={copy}
        aria-label={t('复制 {label}', { label: value })}
        title={t('复制 {label}', { label: value })}
        className="group inline-flex max-w-full items-start gap-1.5 rounded px-1 text-left hover:bg-hover hover:text-foreground"
      >
        <code className="min-w-0 break-all">{value}</code>
        {status === 'copied' ? (
          <Check aria-hidden="true" size={13} className="mt-1 shrink-0 text-success" />
        ) : (
          <Copy
            aria-hidden="true"
            size={13}
            className="mt-1 shrink-0 text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100"
          />
        )}
      </button>
      <span
        role="status"
        className={status === 'error' ? 'mt-1 text-xs font-normal text-destructive' : 'sr-only'}
      >
        {status === 'copied' && t('已复制')}
        {status === 'error' && t('无法访问剪贴板，请手动选择文本复制。')}
      </span>
    </span>
  )
}
