import { useRef, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import {
  Check,
  ChevronDown,
  Folders,
  KeyRound,
  Languages,
  LogOut,
  Monitor,
  Moon,
  Sun,
  Users,
} from 'lucide-react'
import { DropdownMenu as Menu } from 'radix-ui'
import { Brand } from '@/components/brand'
import { Button } from '@/components/ui/button'
import { useI18n } from '@/lib/i18n'
import { useThemePreference } from '@/lib/use-theme-preference'
import { cn } from '@/lib/utils'
import { Dropdown, menuItem } from './Dropdown'
import { ChangePassword } from './ChangePassword'

function Preferences() {
  const { theme, setTheme } = useThemePreference()
  const { t, language, setLanguage } = useI18n()
  const themes = [
    { id: 'light', label: t('浅色主题'), icon: Sun },
    { id: 'dark', label: t('深色主题'), icon: Moon },
    { id: 'system', label: t('跟随系统'), icon: Monitor },
  ]
  return (
    <>
      <Dropdown
        trigger={
          <Button variant="ghost" size="icon" aria-label={t('界面语言')} title={t('界面语言')}>
            <Languages className="size-[18px]" />
          </Button>
        }
      >
        <Menu.RadioGroup value={language}>
          {(['zh-CN', 'en', 'system'] as const).map((id) => (
            <Menu.RadioItem
              key={id}
              value={id}
              onSelect={() => setLanguage(id)}
              className={menuItem}
            >
              {id === 'system' ? t('跟随系统') : id === 'en' ? 'English' : '简体中文'}
              <Menu.ItemIndicator className="ml-auto">
                <Check size={15} />
              </Menu.ItemIndicator>
            </Menu.RadioItem>
          ))}
        </Menu.RadioGroup>
      </Dropdown>
      <Dropdown
        trigger={
          <Button variant="ghost" size="icon" aria-label={t('主题')} title={t('主题')}>
            <Sun className="size-[18px] dark:hidden" />
            <Moon className="hidden size-[18px] dark:block" />
          </Button>
        }
      >
        <Menu.RadioGroup value={theme} onValueChange={setTheme}>
          {themes.map(({ id, label, icon: Icon }) => (
            <Menu.RadioItem className={menuItem} key={id} value={id}>
              <Icon size={16} />
              {label}
              <Menu.ItemIndicator className="ml-auto">
                <Check size={15} />
              </Menu.ItemIndicator>
            </Menu.RadioItem>
          ))}
        </Menu.RadioGroup>
      </Dropdown>
    </>
  )
}

export function Navigation({ email, logout }: { email?: string; logout: () => void }) {
  const { t } = useI18n()
  const { pathname } = useLocation()
  const accountButton = useRef<HTMLButtonElement>(null)
  const [changingPassword, setChangingPassword] = useState(false)
  const team = pathname.startsWith('/teams')
  return (
    <header className={cn('relative z-10', email && 'border-b bg-card')}>
      <div className="cloud-width flex h-16 items-center gap-3 max-[365px]:gap-1 sm:h-[68px] sm:gap-6">
        <Link to="/" className="shrink-0" aria-label={t('apicat 首页')}>
          <span className={email ? 'hidden sm:block' : ''}>
            <Brand />
          </span>
          {email && (
            <span className="sm:hidden">
              <Brand compact />
            </span>
          )}
        </Link>
        {email && (
          <nav
            aria-label={t('工作台')}
            className="flex h-full items-stretch gap-4 max-[365px]:gap-2 sm:gap-7 sm:pl-4"
          >
            {[
              {
                path: '/',
                label: t('我的项目'),
                active: !team && pathname !== '/invite',
                icon: Folders,
              },
              { path: '/teams', label: t('我的团队'), active: team, icon: Users },
            ].map(({ path, label, active, icon: Icon }) => (
              <Link
                key={path}
                to={path}
                aria-current={active ? 'page' : undefined}
                className="relative flex items-center gap-2 text-[13px] max-[365px]:text-xs font-medium whitespace-nowrap text-muted-foreground hover:text-foreground aria-[current]:font-semibold aria-[current]:text-foreground aria-[current]:after:absolute aria-[current]:after:inset-x-0 aria-[current]:after:bottom-0 aria-[current]:after:h-[3px] aria-[current]:after:rounded-t aria-[current]:after:bg-primary sm:text-sm"
              >
                <Icon size={17} className="hidden sm:block" />
                {label}
              </Link>
            ))}
          </nav>
        )}
        <div className="ml-auto flex items-center text-secondary-text sm:gap-1">
          <Preferences />
          {email && (
            <>
              <span className="mx-3 hidden h-5 w-px bg-border sm:block" />
              <Dropdown
                onCloseAutoFocus={(event) => {
                  if (changingPassword) event.preventDefault()
                }}
                trigger={
                  <button
                    ref={accountButton}
                    aria-label={email}
                    className="ml-1 flex items-center gap-2 rounded-full sm:ml-0"
                  >
                    <span className="grid size-8 place-items-center rounded-full bg-foreground text-sm font-semibold text-card">
                      {Array.from(email)[0]?.toUpperCase()}
                    </span>
                    <ChevronDown className="hidden sm:block" size={14} />
                  </button>
                }
              >
                <Menu.Label className="max-w-64 break-all px-3 py-2 text-sm font-medium">
                  {email}
                </Menu.Label>
                <Menu.Separator className="my-1 border-t" />
                <Menu.Item className={menuItem} onSelect={() => setChangingPassword(true)}>
                  <KeyRound size={16} />
                  {t('修改密码')}
                </Menu.Item>
                <Menu.Item className={menuItem} onSelect={logout}>
                  <LogOut size={16} />
                  {t('退出登录')}
                </Menu.Item>
              </Dropdown>
              {changingPassword && (
                <ChangePassword
                  email={email}
                  onClose={() => setChangingPassword(false)}
                  restoreFocus={() => accountButton.current?.focus()}
                />
              )}
            </>
          )}
        </div>
      </div>
    </header>
  )
}
