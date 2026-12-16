import { useId, useState } from 'react'
import { Eye, EyeOff } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useI18n } from '@/lib/i18n'

type PasswordFieldProps = {
  name: string
  label: string
  autoComplete: 'current-password' | 'new-password'
  hint?: string
  minLength?: number
}

export function PasswordField({ name, label, autoComplete, hint, minLength }: PasswordFieldProps) {
  const { t } = useI18n()
  const id = useId()
  const [visible, setVisible] = useState(false)
  return (
    <div className="grid gap-2">
      <label id={id + '-label'} className="font-medium" htmlFor={id}>
        {label}
      </label>
      <div className="relative">
        <Input
          id={id}
          className="h-11 border-border-strong pr-12"
          type={visible ? 'text' : 'password'}
          name={name}
          required
          minLength={minLength}
          autoComplete={autoComplete}
          autoCapitalize="none"
          spellCheck={false}
          aria-describedby={hint ? id + '-hint' : undefined}
        />
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="absolute top-1.5 right-2 text-muted-foreground"
          onClick={() => setVisible(!visible)}
          aria-label={t(visible ? '隐藏密码' : '显示密码')}
          aria-describedby={id + '-label'}
          aria-controls={id}
        >
          {visible ? <EyeOff /> : <Eye />}
        </Button>
      </div>
      {hint && (
        <p id={id + '-hint'} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  )
}
